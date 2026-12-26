// Command ziva is the single binary: the API and the embedded UI.
package main

import (
	"context"
	"io"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
	"github.com/MarekBleschke/dola/apps/ziva/web"
	"github.com/MarekBleschke/dola/packages/backend/cli"
)

func main() {
	cli.Main("ziva", func(ctx context.Context, args []string, stdout, stderr io.Writer) error {
		return command.Run(ctx, args, stdout, stderr, web.Dist())
	})
}
