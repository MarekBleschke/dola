// Package zivaapi sends requests to a Ziva server's existing HTTP API.
package zivaapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"time"
)

const timeout = 30 * time.Second

// Client calls the API under a Ziva server's base URL. BaseURL is the server
// root, without the /api prefix.
type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
}

// New makes a client restricted to the configured Ziva API URL.
func New(baseURL string) (*Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		// The parser's own message repeats the text, which may hold a password.
		return nil, errors.New("Ziva's address is not a valid URL")
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("Ziva's address must be an http or https URL, not %q", parsed.Redacted())
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("Ziva's address must not include credentials, a query or a fragment")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	if strings.HasSuffix(parsed.Path, "/api") {
		return nil, errors.New("Ziva's address must be given without /api")
	}
	return &Client{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Request sends an API request and returns its JSON response. A nil body omits
// the request body; any other value is JSON encoded. The path is relative to
// /api, for example /recipes or /recipes/12.
//
// A request that Ziva didn't carry out fails with *ResponseError or
// *UnreachableError. A change that Ziva may have saved, although its answer was
// lost, fails with *UnknownOutcomeError. Nothing is sent again.
func (c *Client) Request(ctx context.Context, method, apiPath string, body any) (json.RawMessage, error) {
	return c.send(ctx, method, apiPath, "", body)
}

// send sends one request, with a request key unless it is empty.
func (c *Client) send(ctx context.Context, method, apiPath, key string, body any) (json.RawMessage, error) {
	requestURL, err := c.requestURL(apiPath)
	if err != nil {
		return nil, err
	}

	var encoded []byte
	if body != nil {
		encoded, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encoding Ziva API request body: %w", err)
		}
	}
	// Once a connection is there, the request may reach Ziva.
	var connected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})
	request, err := http.NewRequestWithContext(ctx, method, requestURL.String(), bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("making Ziva API request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if key != "" {
		request.Header.Set(RequestKeyHeader, key)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	// lost is for a request without a usable answer.
	lost := func(reason string) error {
		if method == http.MethodGet || !connected.Load() {
			return &UnreachableError{Address: c.baseURL.String(), Reason: reason}
		}
		return &UnknownOutcomeError{Address: c.baseURL.String(), Reason: reason}
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, lost(reasonOf(err))
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, lost(reasonOf(err))
	}
	data = bytes.TrimSpace(data)
	succeeded := response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices
	if succeeded && (len(data) == 0 || json.Valid(data)) {
		return json.RawMessage(data), nil
	}
	failure := responseError(method, apiPath, response.StatusCode, data)
	failure.Address = c.baseURL.String()
	if failure.Problem {
		return nil, failure
	}
	// Not Ziva's own answer. A proxy in front of it gives a 5xx when it can't
	// reach Ziva or lost its answer.
	if response.StatusCode >= http.StatusInternalServerError || (succeeded && method != http.MethodGet) {
		return nil, lost(fmt.Sprintf("the address answered %d without a result", response.StatusCode))
	}
	return nil, failure
}

// reasonOf shortens a transport error to its cause, as the caller names the address.
func reasonOf(err error) string {
	var failed *url.Error
	if errors.As(err, &failed) {
		if failed.Timeout() {
			return fmt.Sprintf("no answer within %s", timeout)
		}
		err = failed.Err
	}
	if errors.Is(err, context.Canceled) {
		return "the command was interrupted"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "the connection was closed before the answer was complete"
	}
	return err.Error()
}

func (c *Client) requestURL(apiPath string) (*url.URL, error) {
	if apiPath == "" || !strings.HasPrefix(apiPath, "/") || strings.HasPrefix(apiPath, "//") {
		return nil, errors.New("Ziva API path must start with one slash")
	}
	reference, err := url.ParseRequestURI(apiPath)
	if err != nil || reference.IsAbs() || reference.Host != "" {
		return nil, errors.New("Ziva API path must be a relative API path")
	}
	for _, segment := range strings.Split(reference.Path, "/") {
		if segment == "." || segment == ".." {
			return nil, errors.New("Ziva API path must not contain dot segments")
		}
	}

	result := *c.baseURL
	result.Path = "/" + path.Join(strings.Trim(result.Path, "/"), "api", strings.TrimLeft(reference.Path, "/"))
	result.RawPath = ""
	result.RawQuery = reference.RawQuery
	return &result, nil
}

// UnreachableError is a request that Ziva didn't answer and that changed nothing.
type UnreachableError struct{ Address, Reason string }

func (e *UnreachableError) Error() string {
	return fmt.Sprintf("could not reach Ziva at %s: %s", e.Address, e.Reason)
}

// UnknownOutcomeError is a change that was sent, but whose answer was lost.
type UnknownOutcomeError struct {
	Address, Reason string
	// RequestKey is the key the change was sent under, empty for none. Sent
	// again under it, the change can't be made twice.
	RequestKey string
}

func (e *UnknownOutcomeError) Error() string {
	return fmt.Sprintf("Ziva at %s may have saved the change, but its answer was lost: %s", e.Address, e.Reason)
}

// ResponseError describes an unsuccessful response.
type ResponseError struct {
	StatusCode int
	Type       string // tells apart problems with one status; empty for most
	Message    string
	Errors     json.RawMessage // Ziva's validation problems, one per field
	Address    string
	// Problem reports that the answer is a problem document, as Ziva sends for
	// every error. Without one, the address is probably not Ziva's.
	Problem bool
}

func (e *ResponseError) Error() string { return e.Message }

func responseError(method, apiPath string, status int, body []byte) *ResponseError {
	var problem struct {
		Type   string
		Title  string
		Detail string
		Errors json.RawMessage
	}
	if json.Unmarshal(body, &problem) != nil || problem.Title == "" {
		return &ResponseError{
			StatusCode: status,
			Message:    fmt.Sprintf("%s /api%s got %d and no answer that Ziva gives", method, apiPath, status),
		}
	}
	message := problem.Detail
	if message == "" {
		message = problem.Title
	}
	return &ResponseError{StatusCode: status, Type: problem.Type, Message: message, Errors: problem.Errors, Problem: true}
}
