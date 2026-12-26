package cli

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MarekBleschke/dola/packages/database"
)

const schema = `CREATE TABLE platform_schema (id INTEGER PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL) STRICT;
CREATE TABLE jars (name TEXT NOT NULL) STRICT;`

// pantry is a made-up app's database.
var pantry = database.App{
	Name:       "pantry",
	Schema:     schema,
	Migrations: database.MustParseMigrations(fstest.MapFS{"0000-baseline.sql": {Data: []byte(schema)}}),
}

// syncBuffer is a log that one goroutine writes while the test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// patient are limits that no test reaches.
var patient = limits{headers: time.Minute, read: time.Minute, answer: time.Minute, idle: time.Minute, shutdown: time.Minute}

func service(t *testing.T, handler http.HandlerFunc) Service {
	t.Helper()
	return Service{
		App:              "pantry",
		Addr:             "127.0.0.1:0",
		DB:               filepath.Join(t.TempDir(), "pantry.db"),
		OpenDB:           pantry.Open,
		Handler:          func(*sql.DB, *slog.Logger) http.Handler { return handler },
		AllowedHostsHint: "PANTRY_ALLOWED_HOSTS",
	}
}

// running is a service that serves until stop.
type running struct {
	url  string
	log  *syncBuffer
	stop func() error
}

func (r running) address() string { return strings.TrimPrefix(r.url, "http://") }

func start(t *testing.T, s Service, within limits) running {
	t.Helper()
	log := &syncBuffer{}
	s.Stderr = log
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, s, within) }()
	stop := sync.OnceValue(func() error { cancel(); return <-done })
	t.Cleanup(func() { _ = stop() })

	announced := regexp.MustCompile(`msg="pantry is running" url=(\S+)`)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if found := announced.FindStringSubmatch(log.String()); found != nil {
			return running{found[1], log, stop}
		}
	}
	t.Fatalf("pantry did not start:\n%s", log)
	return running{}
}

func fetch(url string) (string, error) {
	response, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return string(body), err
}

func TestServeAnswersWithTheAppsHandlerOverItsDatabase(t *testing.T) {
	s := service(t, nil)
	s.Handler = func(db *sql.DB, log *slog.Logger) http.Handler {
		log.Info("shelves counted")
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var jars string
			if err := db.QueryRow(`SELECT count(*) || ' jars' FROM jars`).Scan(&jars); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_, _ = io.WriteString(w, jars)
		})
	}
	app := start(t, s, patient)

	if body, err := fetch(app.url); err != nil || body != "0 jars" {
		t.Errorf("body = %q, %v, want 0 jars", body, err)
	}
	for _, want := range []string{"created new database at " + s.DB, "tailscale serve --bg", "shelves counted"} {
		if !strings.Contains(app.log.String(), want) {
			t.Errorf("log does not contain %q:\n%s", want, app.log)
		}
	}
	if err := app.stop(); err != nil {
		t.Errorf("Serve returned %v, want a clean stop", err)
	}
	if !strings.Contains(app.log.String(), "pantry stopped") {
		t.Errorf("log does not say pantry stopped:\n%s", app.log)
	}
}

func TestAnUnusableAddressLeavesNoDatabaseBehind(t *testing.T) {
	s := service(t, nil)
	s.Addr = "not an address"
	s.Stderr = io.Discard

	if err := Serve(t.Context(), s); err == nil {
		t.Error("Serve returned nil, want an error")
	}
	if _, err := os.Stat(s.DB); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a database appeared: %v", err)
	}
}

func TestARefusedDatabaseReleasesTheAddress(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	free.Close()
	s := service(t, nil)
	s.Addr = address
	s.Stderr = io.Discard
	refused := errors.New("not a database of pantry's")
	s.OpenDB = func(string) (*sql.DB, bool, error) { return nil, false, refused }

	if err := Serve(t.Context(), s); !errors.Is(err, refused) {
		t.Errorf("Serve returned %v, want %v", err, refused)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("the address is still taken: %v", err)
	}
	listener.Close()
}

func TestOnlyAnAddressBeyondThisMachineWarnsAboutAuth(t *testing.T) {
	for address, want := range map[string]bool{"127.0.0.1:0": false, "[::1]:0": false, "0.0.0.0:0": true} {
		t.Run(address, func(t *testing.T) {
			s := service(t, func(http.ResponseWriter, *http.Request) {})
			s.Addr = address
			app := start(t, s, patient)

			warned := strings.Contains(app.log.String(), "no auth") && strings.Contains(app.log.String(), "PANTRY_ALLOWED_HOSTS")
			if warned != want {
				t.Errorf("warned = %v, want %v:\n%s", warned, want, app.log)
			}
			if _, err := fetch(app.url); err != nil {
				t.Errorf("the announced URL doesn't answer: %v", err)
			}
		})
	}
}

// held is a handler whose requests stay in flight until release is closed.
func held() (handler http.HandlerFunc, entered, release chan struct{}) {
	entered, release = make(chan struct{}, 1), make(chan struct{})
	return func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		_, _ = io.WriteString(w, "done")
	}, entered, release
}

func TestStoppingFinishesRequestsInFlightThenClosesTheDatabase(t *testing.T) {
	s := service(t, nil)
	handler, entered, release := held()
	lateWrite := make(chan error, 1)
	s.Handler = func(db *sql.DB, _ *slog.Logger) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler(w, r)
			_, err := db.Exec(`INSERT INTO jars VALUES ('honey')`)
			lateWrite <- err
		})
	}
	app := start(t, s, patient)
	answered := make(chan string, 1)
	go func() {
		body, _ := fetch(app.url)
		answered <- body
	}()
	<-entered
	stopped := make(chan error, 1)
	go func() { stopped <- app.stop() }()

	select {
	case err := <-stopped:
		t.Fatalf("Serve returned %v with a request in flight", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	if err := <-lateWrite; err != nil {
		t.Errorf("the request in flight couldn't write: %v", err)
	}
	if body := <-answered; body != "done" {
		t.Errorf("body = %q, want done", body)
	}
	if err := <-stopped; err != nil {
		t.Errorf("Serve returned %v, want nil", err)
	}
	// The closed database is one file, which is what makes a copy of it complete.
	if _, err := os.Stat(s.DB + "-wal"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("WAL after stopping: %v, want it gone", err)
	}
}

func TestStoppingGivesUpOnAStuckRequest(t *testing.T) {
	handler, entered, release := held()
	defer close(release)
	within := patient
	within.shutdown = 50 * time.Millisecond
	app := start(t, service(t, handler), within)
	go func() { _, _ = fetch(app.url) }()
	<-entered

	if err := app.stop(); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "finishing requests in flight") {
		t.Errorf("Serve returned %v, want it to say the requests didn't finish", err)
	}
}

func TestASlowAnswerIsCutOff(t *testing.T) {
	within := patient
	within.answer = 50 * time.Millisecond
	app := start(t, service(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(4 * within.answer)
		_, _ = io.WriteString(w, "late")
	}), within)

	if body, err := fetch(app.url); err == nil {
		t.Errorf("body = %q, want no answer", body)
	}
}

// Each client sends what it has and then waits, until the server hangs up.
func TestASilentClientIsCutOff(t *testing.T) {
	const short = 50 * time.Millisecond
	for name, tt := range map[string]struct {
		set  func(*limits)
		send string
	}{
		"in the headers": {func(l *limits) { l.headers = short }, "GET / HTTP/1.1\r\nHost: localhost\r\n"},
		"in the body":    {func(l *limits) { l.read = short }, "POST / HTTP/1.1\r\nHost: localhost\r\nContent-Length: 9\r\n\r\nhalf"},
		"when idle":      {func(l *limits) { l.idle = short }, "GET / HTTP/1.1\r\nHost: localhost\r\n\r\n"},
	} {
		t.Run(name, func(t *testing.T) {
			within := patient
			tt.set(&within)
			app := start(t, service(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
			}), within)
			client, err := net.Dial("tcp", app.address())
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if _, err := io.WriteString(client, tt.send); err != nil {
				t.Fatal(err)
			}

			_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.Copy(io.Discard, client); errors.Is(err, os.ErrDeadlineExceeded) {
				t.Error("the connection is still open")
			}
		})
	}
}
