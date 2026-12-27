package cli

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

// What every command that sends a request key shares. The README of this module
// says how to add one.

// requestKeyField is the request key in a command's Uses. Send then makes a key
// and retries a lost answer once.
const requestKeyField = zivaapi.RequestKeyHeader

// requestKeyOption belongs to every command with requestKeyField in its Uses.
var requestKeyOption = Param{
	Name: "request-key",
	Help: "Only to repeat a command that failed with outcome_unknown: the key from its details. The same key and input never save twice, for 30 days",
}

func (u Use) takesRequestKey() bool { return slices.Contains(u.Fields, requestKeyField) }

// sendOnce sends a change under the key that was given, or a new one.
func (c *Call) sendOnce(ctx context.Context, operation Operation, path string, body any) (json.RawMessage, error) {
	key := rand.Text()
	if c.Has(requestKeyOption.Name) {
		if key = c.Text(requestKeyOption.Name); key == "" {
			return nil, wrongUsage(c.command, "--request-key is empty", "Give the key from the details of outcome_unknown, or leave the option out for a new change.")
		}
	}
	result, err := c.client.RequestOnce(ctx, operation.Method, path, key, body)
	return result, keyRefused(err, key)
}

// keyRefused gives Ziva's refusals of a request key their codes, and returns
// any other error as it is.
func keyRefused(err error, key string) error {
	var response *zivaapi.ResponseError
	if !errors.As(err, &response) {
		return err
	}
	refusal := &Error{Message: response.Message, Status: response.StatusCode, Details: map[string]any{"requestKey": key}}
	switch response.Type {
	case zivaapi.KeyReusedType:
		refusal.Code = codeKeyReused
		refusal.Fix = fmt.Sprintf("To repeat the first command, send exactly its arguments and input. For a new change, leave out --%s.", requestKeyOption.Name)
	case zivaapi.ResultDeletedType:
		refusal.Code = codeResultDeleted
		refusal.Fix = fmt.Sprintf("Tell the owner. To make it again anyway, run the command without --%s.", requestKeyOption.Name)
	default:
		return err
	}
	return refusal
}
