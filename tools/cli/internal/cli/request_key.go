package cli

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

// What every command that sends a request key shares. The README of this module
// says how to add one.
//
// Most operations take the key in the Request-Key header. The grocery lists'
// operations have older keys of their own, in the body or the query (ADR 0006).
// ownKey declares those, and the CLI treats both alike.

// requestKeyField is the request key in a command's Uses. Send then makes a key
// and retries a lost answer once.
const requestKeyField = zivaapi.RequestKeyHeader

// requestKeyOption belongs to every command with requestKeyField in its Uses.
var requestKeyOption = Param{
	Name: "request-key",
	Help: "Only to repeat a command that failed with outcome_unknown: the key from its details. The same key and input never save twice, for 30 days",
}

// ownKeyField is where an operation declared with ownKey takes its key, and how
// Uses names it.
const ownKeyField = "key"

type keyPlace int

const (
	keyInBody keyPlace = iota + 1
	keyInQuery
)

// ownKeys are the operations with a key of their own, and where each takes it.
var ownKeys = map[Operation]keyPlace{}

// ownKey declares that an operation takes its key in the body or the query, under
// the name "key". A command that lists "key" in its Uses then sends one, as with
// requestKeyField.
func ownKey(place keyPlace, operation Operation) Operation {
	ownKeys[operation] = place
	return operation
}

func (u Use) takesRequestKey() bool {
	if ownKeys[u.Operation] != 0 {
		return slices.Contains(u.Fields, ownKeyField)
	}
	return slices.Contains(u.Fields, requestKeyField)
}

// sendOnce sends a change under the key that was given, or a new one.
func (c *Call) sendOnce(ctx context.Context, operation Operation, path string, body any) (json.RawMessage, error) {
	key := rand.Text()
	if c.Has(requestKeyOption.Name) {
		if key = c.Text(requestKeyOption.Name); key == "" {
			return nil, wrongUsage(c.command, "--request-key is empty", "Give the key from the details of outcome_unknown, or leave the option out for a new change.")
		}
	}
	var result json.RawMessage
	var err error
	switch ownKeys[operation] {
	case keyInBody:
		fields, ok := body.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("the body of %s can't take a key: %T", operation.ID, body)
		}
		keyed := maps.Clone(fields)
		keyed[ownKeyField] = key
		result, err = c.client.RetryOnce(ctx, operation.Method, path, key, keyed)
	case keyInQuery:
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		path += separator + url.Values{ownKeyField: {key}}.Encode()
		result, err = c.client.RetryOnce(ctx, operation.Method, path, key, body)
	default:
		result, err = c.client.RequestOnce(ctx, operation.Method, path, key, body)
	}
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
