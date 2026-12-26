// Package cli is the command line every app has: its main function, its server's
// start and graceful shutdown, and its migrate command. See the README.md of
// packages/backend.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

// ErrUsage reports arguments a command doesn't take. Usage has already gone to
// stderr. Main exits with status 2 for it.
var ErrUsage = errors.New("wrong arguments")

// Main runs an app's command line and exits with the status its error calls for: 0
// for none or flag.ErrHelp, 2 for ErrUsage, 1 for any other. The first SIGINT or
// SIGTERM cancels run's context.
func Main(app string, run func(ctx context.Context, args []string, stdout, stderr io.Writer) error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// A second signal falls through to the default action, so a shutdown stuck
	// on a slow request can still be interrupted.
	context.AfterFunc(ctx, stop)

	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, ErrUsage):
		fmt.Fprintf(os.Stderr, "%s: %v\n", app, err)
		os.Exit(2)
	default:
		fmt.Fprintf(os.Stderr, "%s: %v\n", app, err)
		os.Exit(1)
	}
}
