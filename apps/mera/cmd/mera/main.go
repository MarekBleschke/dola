// Command mera is the single binary: the API and the embedded PWA.
package main

import (
	"context"
	"io"

	"github.com/MarekBleschke/dola/apps/mera/internal/command"
	"github.com/MarekBleschke/dola/apps/mera/web"
	"github.com/MarekBleschke/dola/packages/backend/cli"
)

func main() {
	cli.Main("mera", func(ctx context.Context, args []string, stdout, stderr io.Writer) error {
		return command.Run(ctx, args, stdout, stderr, web.Dist())
	})
}
