// Package requestkeyapi is how every module's HTTP API takes a request key and
// answers a repeat that it refuses.
package requestkeyapi

import (
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// The problem types tell a refused key from an operation's other conflicts.
// Clients decide on them.
const (
	ReusedType        = "urn:ziva:request-key-reused"
	ResultDeletedType = "urn:ziva:request-key-result-deleted"
)

// Input is embedded in the input of an operation that accepts a request key.
type Input struct {
	RequestKey string `header:"Request-Key" maxLength:"200" doc:"A unique text the client makes up for this one change, such as a UUID. Repeating the request with the same key and content within 30 days changes nothing and returns what it made as it is now, so a request whose answer was lost can be sent again. Without a key, every request makes the change"`
}

// Key returns the key the request carried, empty for none.
func (i Input) Key() requestkeys.Key { return requestkeys.Key(i.RequestKey) }

// Problem returns the API's answer to an error of requestkeys, or nil for any
// other. The statuses are 409 and 410, which the operation lists in its Errors.
func Problem(err error) error {
	switch {
	case errors.Is(err, requestkeys.ErrReused):
		return problem(http.StatusConflict, ReusedType, "This request key was already used for a different change. Nothing was changed.")
	case errors.Is(err, requestkeys.ErrResultDeleted):
		return problem(http.StatusGone, ResultDeletedType, "This was already saved, and has been deleted since. Nothing was changed.")
	default:
		return nil
	}
}

func problem(status int, kind, detail string) error {
	return &huma.ErrorModel{Type: kind, Title: http.StatusText(status), Status: status, Detail: detail}
}
