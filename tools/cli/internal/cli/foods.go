package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

func runFoods(ctx context.Context, client *zivaapi.Client, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		writeFoodsUsage(stderr)
		return fmt.Errorf("%w: expected foods search", ErrUsage)
	}
	if args[0] != "search" {
		writeFoodsUsage(stderr)
		return fmt.Errorf("%w: unknown foods command %q", ErrUsage, args[0])
	}
	if len(args) != 2 {
		writeFoodsUsage(stderr)
		return fmt.Errorf("%w: search needs one query argument", ErrUsage)
	}
	result, err := client.SearchFoods(ctx, args[1])
	if err != nil {
		return err
	}
	return writeJSON(stdout, result)
}

func writeFoodsUsage(writer io.Writer) {
	fmt.Fprintln(writer, "usage: ziva-cli [--base-url URL] foods search QUERY")
}
