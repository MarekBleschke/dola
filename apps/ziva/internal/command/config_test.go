package command_test

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
)

// logBuffer is the stderr of a running ziva, read while Run still writes to it.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type instance struct {
	url  string
	log  *logBuffer
	stop func() error
}

var startupURL = regexp.MustCompile(`url=(\S+)`)

// start runs ziva and returns once it has announced its URL. It stops at the
// end of the test unless the test stopped it first.
func start(t *testing.T, frontend fs.FS, args ...string) *instance {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	log := &logBuffer{}
	done := make(chan error, 1)
	go func() { done <- command.Run(ctx, args, io.Discard, log, frontend) }()

	stop := sync.OnceValue(func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			t.Error("Run did not stop after cancellation")
			return nil
		}
	})
	t.Cleanup(func() { _ = stop() })

	deadline := time.Now().Add(5 * time.Second)
	for ; time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if match := startupURL.FindStringSubmatch(log.String()); match != nil {
			running := &instance{url: match[1], log: log, stop: stop}
			running.awaitServing(t, deadline)
			return running
		}
	}
	t.Fatalf("ziva did not announce a URL:\n%s", log)
	return nil
}

// awaitServing returns once ziva answers a request. Run logs its startup
// warnings after the URL but before it serves, so an answer means the log is
// complete and a test can check it for a warning, or for the lack of one. It
// asks an API route so that a test holding the frontend never blocks it.
func (i *instance) awaitServing(t *testing.T, deadline time.Time) {
	t.Helper()
	client := &http.Client{Timeout: time.Until(deadline)}
	response, err := client.Get(i.url + "/api/version")
	if err != nil {
		t.Fatalf("ziva did not serve its announced URL: %v\n%s", err, i.log)
	}
	_ = response.Body.Close()
}

func (i *instance) status(t *testing.T, host string) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, i.url+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = host
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.StatusCode
}

// clearConfigEnv also moves the home directory, so that a test relying on the
// default database never opens the real one.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"ZIVA_ADDR", "ZIVA_DB", "ZIVA_ALLOWED_HOSTS", "XDG_DATA_HOME"} {
		t.Setenv(name, "")
	}
	t.Setenv("HOME", t.TempDir())
}

func TestFlagBeatsEnvForAddr(t *testing.T) {
	clearConfigEnv(t)
	flag, env := freeAddr(t), freeAddr(t)
	t.Setenv("ZIVA_ADDR", env)

	running := start(t, fstest.MapFS{}, "--addr", flag)

	if want := "http://" + flag; running.url != want {
		t.Errorf("url = %q, want %q", running.url, want)
	}
}

func TestEnvSetsAddr(t *testing.T) {
	clearConfigEnv(t)
	env := freeAddr(t)
	t.Setenv("ZIVA_ADDR", env)

	running := start(t, fstest.MapFS{})

	if want := "http://" + env; running.url != want {
		t.Errorf("url = %q, want %q", running.url, want)
	}
}

func TestAddrDefaultsToTheLoopbackPort8580(t *testing.T) {
	clearConfigEnv(t)
	listener, err := net.Listen("tcp", "127.0.0.1:8580")
	if err != nil {
		t.Skipf("port 8580 is taken: %v", err)
	}
	listener.Close()

	running := start(t, fstest.MapFS{})

	if want := "http://127.0.0.1:8580"; running.url != want {
		t.Errorf("url = %q, want %q", running.url, want)
	}
	if want := "tailscale serve --bg 8580"; !strings.Contains(running.log.String(), want) {
		t.Errorf("log does not contain %q:\n%s", want, running.log)
	}
}

func TestStartupHintNamesThePortInUse(t *testing.T) {
	clearConfigEnv(t)
	addr := freeAddr(t)
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}

	running := start(t, fstest.MapFS{}, "--addr", addr)

	if want := "tailscale serve --bg " + port; !strings.Contains(running.log.String(), want) {
		t.Errorf("log does not contain %q:\n%s", want, running.log)
	}
}

func TestLogsAreSlogText(t *testing.T) {
	clearConfigEnv(t)

	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0")

	if want := "level=INFO msg="; !strings.Contains(running.log.String(), want) {
		t.Errorf("log does not contain %q:\n%s", want, running.log)
	}
}

func TestDatabasePathPrecedence(t *testing.T) {
	home := t.TempDir()
	flagDB, envDB, xdg := filepath.Join(home, "flag.db"), filepath.Join(home, "env.db"), filepath.Join(home, "xdg")
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{
			name: "flag beats env",
			args: []string{"--db", flagDB},
			env:  map[string]string{"ZIVA_DB": envDB, "XDG_DATA_HOME": xdg},
			want: flagDB,
		},
		{
			name: "env beats default",
			env:  map[string]string{"ZIVA_DB": envDB, "XDG_DATA_HOME": xdg},
			want: envDB,
		},
		{
			name: "default uses the XDG data directory",
			env:  map[string]string{"XDG_DATA_HOME": xdg},
			want: filepath.Join(xdg, "ziva/ziva.db"),
		},
		{
			name: "default falls back to the home directory",
			want: filepath.Join(home, ".local/share/ziva/ziva.db"),
		},
		{
			name: "a relative XDG data directory is ignored",
			env:  map[string]string{"XDG_DATA_HOME": "relative/data"},
			want: filepath.Join(home, ".local/share/ziva/ziva.db"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("HOME", home)
			t.Setenv("XDG_DATA_HOME", "")
			for name, value := range tt.env {
				t.Setenv(name, value)
			}

			running := start(t, fstest.MapFS{}, append(tt.args, "--addr", "127.0.0.1:0")...)

			if want := "db=" + tt.want; !strings.Contains(running.log.String(), want) {
				t.Errorf("log does not contain %q:\n%s", want, running.log)
			}
		})
	}
}

func TestAnExplicitDatabaseNeedsNoHomeDirectory(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("HOME", "")
	t.Setenv("XDG_DATA_HOME", "")

	path := filepath.Join(t.TempDir(), "flag.db")

	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--db", path)

	if want := "db=" + path; !strings.Contains(running.log.String(), want) {
		t.Errorf("log does not contain %q:\n%s", want, running.log)
	}
}

func TestEnvAllowsACommaSeparatedListOfHosts(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("ZIVA_ALLOWED_HOSTS", "pantry.lan, kitchen.lan,")

	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0")

	for host, want := range map[string]int{
		"pantry.lan":  http.StatusServiceUnavailable,
		"kitchen.lan": http.StatusServiceUnavailable,
		"cellar.lan":  http.StatusForbidden,
	} {
		if got := running.status(t, host); got != want {
			t.Errorf("host %s: status = %d, want %d", host, got, want)
		}
	}
}

func TestAllowedHostFlagsReplaceTheEnvList(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("ZIVA_ALLOWED_HOSTS", "pantry.lan")

	running := start(t, fstest.MapFS{}, "--addr", "127.0.0.1:0", "--allowed-host", "kitchen.lan", "--allowed-host", "cellar.lan")

	for host, want := range map[string]int{
		"kitchen.lan": http.StatusServiceUnavailable,
		"cellar.lan":  http.StatusServiceUnavailable,
		"pantry.lan":  http.StatusForbidden,
	} {
		if got := running.status(t, host); got != want {
			t.Errorf("host %s: status = %d, want %d", host, got, want)
		}
	}
}
