// Command ziva-cli lets an agent work with a Ziva server through its HTTP API.
package main

import (
	"context"
	"os"

	"github.com/MarekBleschke/dola/tools/cli/internal/cli"
)

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
