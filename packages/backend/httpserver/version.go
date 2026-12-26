package httpserver

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type versionOutput struct {
	Body struct {
		Version string `json:"version" doc:"The build version of the running server" example:"v0.3.0"`
	}
}

// registerVersion adds the operation that reports the server's build version,
// so a client can tell whether the frontend it cached is older than the server.
func registerVersion(api huma.API, version string) {
	huma.Register(api, huma.Operation{
		OperationID: "get-version",
		Method:      http.MethodGet,
		Path:        "/version",
		Summary:     "Read the server's build version",
	}, func(context.Context, *struct{}) (*versionOutput, error) {
		out := &versionOutput{}
		out.Body.Version = version
		return out, nil
	})
}
