package zivaapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// RequestKeyHeader carries a request key. Ziva makes a change once per key.
const RequestKeyHeader = "Request-Key"

// The types of the problems that Ziva answers to a request key it refuses.
const (
	KeyReusedType     = "urn:ziva:request-key-reused"
	ResultDeletedType = "urn:ziva:request-key-result-deleted"
)

// retryDelay gives a dropped connection or a restarting proxy a moment.
const retryDelay = 500 * time.Millisecond

// RequestOnce is Request for a change that Ziva accepts a request key for. When
// the answer is lost, it sends the change once more under the same key. If the
// outcome is still unknown, the *UnknownOutcomeError has the key.
func (c *Client) RequestOnce(ctx context.Context, method, apiPath, key string, body any) (json.RawMessage, error) {
	return c.retryOnce(ctx, method, apiPath, key, key, body)
}

// RetryOnce is RequestOnce for a change with a key of its own, which apiPath or
// body already holds, so no header is sent.
func (c *Client) RetryOnce(ctx context.Context, method, apiPath, key string, body any) (json.RawMessage, error) {
	return c.retryOnce(ctx, method, apiPath, "", key, body)
}

func (c *Client) retryOnce(ctx context.Context, method, apiPath, header, key string, body any) (json.RawMessage, error) {
	result, err := c.send(ctx, method, apiPath, header, body)
	var unknown *UnknownOutcomeError
	if !errors.As(err, &unknown) {
		return result, err
	}
	select {
	case <-ctx.Done():
	case <-time.After(retryDelay):
		result, err = c.send(ctx, method, apiPath, header, body)
		// Only Ziva's own answer settles it. Failing to reach Ziva now doesn't
		// mean that the first request changed nothing.
		var response *ResponseError
		if err == nil || (errors.As(err, &response) && response.Problem && response.StatusCode < http.StatusInternalServerError) {
			return result, err
		}
	}
	unknown.RequestKey = key
	return nil, unknown
}
