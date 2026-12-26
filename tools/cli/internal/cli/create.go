package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

func createRecipe(ctx context.Context, client *zivaapi.Client, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	const usage = "usage: ziva-cli [--base-url URL] recipes create < draft.json"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stderr, usage)
		return flag.ErrHelp
	}
	if len(args) != 0 {
		return fmt.Errorf("%w: %s", ErrUsage, usage)
	}

	// Let Ziva validate RecipeDraft so the CLI accepts the API's writable
	// fields as-is, including the explicit uncounted ingredient choice.
	decoder := json.NewDecoder(stdin)
	var draft json.RawMessage
	if err := decoder.Decode(&draft); err != nil {
		return fmt.Errorf("%w: reading recipe draft from stdin: %v", ErrUsage, err)
	}
	if draft[0] != '{' {
		return fmt.Errorf("%w: recipe draft must be a JSON object", ErrUsage)
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: stdin must contain exactly one JSON object", ErrUsage)
	}

	recipe, err := client.Request(ctx, http.MethodPost, "/recipes", draft)
	if err != nil {
		return err
	}
	var saved struct {
		ID int64
	}
	if err := json.Unmarshal(recipe, &saved); err != nil || saved.ID <= 0 {
		return errors.New("Ziva's create response did not contain a valid recipe ID; check the library before retrying")
	}
	return writeJSON(stdout, recipe)
}
