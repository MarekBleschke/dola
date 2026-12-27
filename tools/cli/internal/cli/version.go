package cli

import (
	"context"
	"encoding/json"
)

// version is the CLI's build version. The install task sets it with -ldflags, to
// the same kind of version as the server's.
var version = "dev"

var getVersion = Operation{"get-version", "GET", "/version"}

var versionCommand = Command{
	Name:     "version",
	Summary:  "Show the versions of the CLI and of the server. Also: ziva-cli --version.",
	Examples: []string{"ziva-cli version"},
	Uses:     []Use{{Operation: getVersion}},
	Run: func(ctx context.Context, call *Call) (any, error) {
		var server struct{ Version string }
		data, err := call.Send(ctx, getVersion, nil, nil)
		if err == nil {
			err = json.Unmarshal(data, &server)
		}
		if err != nil {
			// The CLI's own version is known even without a server.
			problem := toError(err)
			if problem.Details == nil {
				problem.Details = map[string]any{}
			}
			problem.Details["cli"] = version
			return nil, problem
		}
		return map[string]string{"cli": version, "server": server.Version}, nil
	},
}
