package httpserver

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type healthOutput struct {
	Body struct {
		Status string `json:"status" enum:"ok" doc:"Always ok: reaching this operation at all is the answer" example:"ok"`
	}
}

// registerHealth adds the liveness check a client makes to find out whether the
// server is reachable. There is nothing behind it to read: reaching the handler
// is the whole answer, and the body is as small as one can be while still having
// one, so a client that caches answers with a body and a 200 status can keep it.
func registerHealth(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/health",
		Summary:     "Answer that the server is reachable",
	}, func(context.Context, *struct{}) (*healthOutput, error) {
		out := &healthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})
}
