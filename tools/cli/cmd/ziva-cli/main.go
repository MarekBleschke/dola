package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/MarekBleschke/dola/tools/cli/internal/cli"
	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

func main() {
	err := cli.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return
	}
	var response *zivaapi.ResponseError
	if errors.As(err, &response) {
		_ = json.NewEncoder(os.Stderr).Encode(response)
	} else {
		fmt.Fprintln(os.Stderr, "ziva-cli:", err)
	}
	if errors.Is(err, cli.ErrUsage) {
		os.Exit(2)
	}
	os.Exit(1)
}
