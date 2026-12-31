package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// health is as small as an answer can be while still having a body: a device
// reads this through the service worker, whose cache keeps answers with a body
// and a 200 status only. Its content is never read as truth — an answer served
// from the cache is itself the signal that the server is unreachable.
type health struct {
	Status string `json:"status" enum:"ok"`
}

type healthOutput struct{ Body health }

// registerHealth has no use case behind it: reaching the handler at all is the
// whole answer, so it reads and stores nothing.
func registerHealth(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/health",
		Summary:     "Answer that the server is reachable",
		Tags:        []string{tag},
	}, func(_ context.Context, _ *struct{}) (*healthOutput, error) {
		return &healthOutput{Body: health{Status: "ok"}}, nil
	})
}
