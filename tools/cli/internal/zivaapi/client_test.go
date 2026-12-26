package zivaapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestSendsAnOptionalJSONBodyAndReturnsJSON(t *testing.T) {
	type observedRequest struct {
		method      string
		path        string
		contentType string
		body        string
	}
	observedRequests := make(chan observedRequest, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading request body: %v", err)
		}
		observedRequests <- observedRequest{
			method: r.Method, path: r.URL.Path, contentType: r.Header.Get("Content-Type"), body: string(body),
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":7}`))
	}))
	defer server.Close()

	client, err := New(server.URL)
	if err != nil {
		t.Fatalf("New(): %v", err)
	}
	created, err := client.Request(context.Background(), http.MethodPost, "/recipes", map[string]any{"name": "Soup"})
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	read, err := client.Request(context.Background(), http.MethodGet, "/recipes/7", nil)
	if err != nil {
		t.Fatalf("GET request: %v", err)
	}

	var response struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(created, &response); err != nil || response.ID != 7 {
		t.Fatalf("POST response = %s, error %v; want id 7", created, err)
	}
	if err := json.Unmarshal(read, &response); err != nil || response.ID != 7 {
		t.Fatalf("GET response = %s, error %v; want id 7", read, err)
	}
	observed := []observedRequest{<-observedRequests, <-observedRequests}
	want := []observedRequest{
		{method: http.MethodPost, path: "/api/recipes", contentType: "application/json", body: `{"name":"Soup"}`},
		{method: http.MethodGet, path: "/api/recipes/7", body: ""},
	}
	if len(observed) != len(want) {
		t.Fatalf("observed %d requests, want %d: %+v", len(observed), len(want), observed)
	}
	for i := range want {
		if observed[i] != want[i] {
			t.Errorf("request %d = %+v, want %+v", i, observed[i], want[i])
		}
	}
}
