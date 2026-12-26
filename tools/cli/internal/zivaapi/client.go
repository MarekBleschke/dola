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
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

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
		return nil, fmt.Errorf("parsing Ziva base URL: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("Ziva base URL must be an absolute http or https URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("Ziva base URL must not include credentials, a query, or a fragment")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	return &Client{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// ListRecipes reads every recipe summary. Name matching stays with the CLI so
// it can return every candidate without changing Ziva's API.
func (c *Client) ListRecipes(ctx context.Context) ([]json.RawMessage, error) {
	data, err := c.Request(ctx, http.MethodGet, "/recipes", nil)
	if err != nil {
		return nil, err
	}
	var recipes []json.RawMessage
	if err := json.Unmarshal(data, &recipes); err != nil {
		return nil, fmt.Errorf("decoding Ziva recipe list: %w", err)
	}
	if recipes == nil {
		recipes = []json.RawMessage{}
	}
	return recipes, nil
}

// GetRecipe reads a recipe document by its ID.
func (c *Client) GetRecipe(ctx context.Context, id int64) (json.RawMessage, error) {
	if id <= 0 {
		return nil, errors.New("recipe ID must be a positive integer")
	}
	return c.Request(ctx, http.MethodGet, "/recipes/"+strconv.FormatInt(id, 10), nil)
}

// SearchFoods returns Ziva's food-library and Catalog search response as JSON.
func (c *Client) SearchFoods(ctx context.Context, query string) (json.RawMessage, error) {
	values := url.Values{}
	values.Set("q", query)
	return c.Request(ctx, http.MethodGet, "/food-search?"+values.Encode(), nil)
}

// Request sends an API request and returns its JSON response. A nil body omits
// the request body; any other value is JSON encoded. The path is relative to
// /api, for example /recipes or /recipes/12.
func (c *Client) Request(ctx context.Context, method, apiPath string, body any) (json.RawMessage, error) {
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
	request, err := http.NewRequestWithContext(ctx, method, requestURL.String(), bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("making Ziva API request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("requesting Ziva API %s %s: %w", method, apiPath, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("reading Ziva API response %s %s: %w", method, apiPath, err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, responseError(method, apiPath, response.StatusCode, data)
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, nil
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("Ziva API %s %s returned invalid JSON", method, apiPath)
	}
	return json.RawMessage(data), nil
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

// ResponseError describes an unsuccessful response from Ziva.
type ResponseError struct {
	StatusCode int             `json:"status"`
	Message    string          `json:"message"`
	Errors     json.RawMessage `json:"errors,omitempty"`
}

func (e *ResponseError) Error() string { return e.Message }

func responseError(method, apiPath string, status int, body []byte) error {
	result := &ResponseError{StatusCode: status}
	message := http.StatusText(status)
	var problem struct {
		Title  string          `json:"title"`
		Detail string          `json:"detail"`
		Errors json.RawMessage `json:"errors"`
	}
	if json.Unmarshal(body, &problem) == nil {
		result.Errors = problem.Errors
		if problem.Title != "" {
			message = problem.Title
		}
		if problem.Detail != "" {
			message += ": " + problem.Detail
		}
	} else if trimmed := strings.TrimSpace(string(body)); trimmed != "" {
		message += ": " + trimmed
	}
	result.Message = fmt.Sprintf("Ziva API %s %s returned %d %s", method, apiPath, status, message)
	return result
}
