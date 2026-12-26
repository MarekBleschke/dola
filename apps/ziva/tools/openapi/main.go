// Command openapi builds the API without serving it and writes its OpenAPI
// document to the path given as its only argument.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/MarekBleschke/dola/apps/ziva/internal/command"
	"github.com/MarekBleschke/dola/apps/ziva/web"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: openapi <output.json>")
		os.Exit(2)
	}
	if err := write(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "openapi:", err)
		os.Exit(1)
	}
}

func write(path string) error {
	server := command.NewServer(web.Dist(), nil, nil, nil)
	document, err := json.MarshalIndent(server.API.OpenAPI(), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(document, '\n'), 0o644)
}
