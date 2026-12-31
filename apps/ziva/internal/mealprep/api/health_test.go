package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The health check answers whether the server is reachable, so it must succeed
// without any plan, recipe or meal type behind it.
func TestHealthAnswersSuccess(t *testing.T) {
	response := planAPI(t, nil).Get("/health")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", response.Body.String(), err)
	}
	if body["status"] != "ok" {
		t.Errorf(`status field = %v, want "ok"`, body["status"])
	}
}
