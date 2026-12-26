package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Service is what Serve needs to know about an app.
type Service struct {
	// App is the app's name, as its log spells it.
	App string
	// Addr is the address to listen on.
	Addr string
	// DB is the path to the database.
	DB string
	// OpenDB opens the database at path. created says it made a new one.
	OpenDB func(path string) (db *sql.DB, created bool, err error)
	// Handler answers the requests from db, which stays open until the last one
	// has finished. Handler runs once, after the log says where the app runs, so
	// it can log what else the app found at startup.
	Handler func(db *sql.DB, log *slog.Logger) http.Handler
	// AllowedHostsHint names the setting for extra host names, such as
	// --allowed-host. A warning about listening beyond this machine ends with it.
	AllowedHostsHint string
	// Stderr takes the log.
	Stderr io.Writer
}

// limits are how long a server waits for its clients and its handlers.
type limits struct {
	headers, read, answer, idle, shutdown time.Duration
}

// everyApp holds the limits of every app. A container's stop_grace_period must be
// longer than shutdown, because container:update refuses to migrate after a forced
// kill.
var everyApp = limits{
	headers:  10 * time.Second,
	read:     15 * time.Second,
	answer:   15 * time.Second,
	idle:     60 * time.Second,
	shutdown: 15 * time.Second,
}

// Serve runs an app's server until it fails, or until ctx is cancelled and the
// requests in flight have finished.
func Serve(ctx context.Context, s Service) error {
	return serve(ctx, s, everyApp)
}

func serve(ctx context.Context, s Service, within limits) error {
	// Listening first means a bad address leaves no new database behind.
	listener, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	db, created, err := s.OpenDB(s.DB)
	if err != nil {
		return errors.Join(err, listener.Close())
	}

	log := slog.New(slog.NewTextHandler(s.Stderr, nil))
	if created {
		log.Info("created new database at " + s.DB)
	}
	announce(log, s, listener.Addr().(*net.TCPAddr))

	server := &http.Server{
		Handler:           s.Handler(db, log),
		ReadHeaderTimeout: within.headers,
		ReadTimeout:       within.read,
		WriteTimeout:      within.answer,
		IdleTimeout:       within.idle,
	}
	serving := make(chan error, 1)
	go func() { serving <- server.Serve(listener) }()

	select {
	case err := <-serving:
		return errors.Join(err, db.Close())
	case <-ctx.Done():
	}

	log.Info(s.App + " is stopping, finishing requests in flight")
	// Closing the database last folds the WAL back in, once nothing can write to
	// it, which makes a copy of the file a complete backup.
	if err := errors.Join(shutdown(server, within.shutdown), db.Close()); err != nil {
		return err
	}
	log.Info(s.App + " stopped")
	return nil
}

// announce logs where the app runs and who can reach it.
func announce(log *slog.Logger, s Service, bound *net.TCPAddr) {
	log.Info(s.App+" is running", "url", localURL(bound), "db", s.DB)
	log.Info("to reach it from your phone, put tailscale in front of it",
		"command", fmt.Sprintf("tailscale serve --bg %d", bound.Port))
	if !bound.IP.IsLoopback() {
		log.Warn(s.App+" has no auth and is listening beyond this machine: never expose it publicly, "+
			"keep it behind tailscale serve or another private network, and name its hosts with "+s.AllowedHostsHint,
			"addr", bound.String())
	}
}

// localURL is where this machine can reach the app. A wildcard address has no URL
// of its own and answers on loopback like any other.
func localURL(bound *net.TCPAddr) string {
	host := bound.IP.String()
	if bound.IP.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(bound.Port))
}

// shutdown waits for requests in flight, for as long as a stuck client deserves.
func shutdown(server *http.Server, patience time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		return errors.Join(fmt.Errorf("finishing requests in flight: %w", err), server.Close())
	}
	return nil
}
