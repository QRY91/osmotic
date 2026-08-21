package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func mockOllamaServer(t *testing.T, response string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			http.NotFound(w, r)
			return
		}

		var req generateRequest
		json.NewDecoder(r.Body).Decode(&req)

		resp := generateResponse{
			Model:    req.Model,
			Response: response,
			Done:     true,
		}
		json.NewEncoder(w).Encode(resp)
	}))
}

func TestGenerate(t *testing.T) {
	srv := mockOllamaServer(t, "Hello, world!")
	defer srv.Close()

	c := New(srv.URL, "test-model")
	c.HTTPClient = srv.Client()

	got, err := c.Generate(context.Background(), "Say hello")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if got != "Hello, world!" {
		t.Errorf("got %q", got)
	}
}

func TestGenerateJSON(t *testing.T) {
	srv := mockOllamaServer(t, `{"name": "Alice", "age": 30}`)
	defer srv.Close()

	c := New(srv.URL, "test-model")
	c.HTTPClient = srv.Client()

	var result struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	if err := c.GenerateJSON(context.Background(), "Give me JSON", &result); err != nil {
		t.Fatalf("GenerateJSON: %v", err)
	}
	if result.Name != "Alice" || result.Age != 30 {
		t.Errorf("got %+v", result)
	}
}

func TestGenerateJSON_WithFences(t *testing.T) {
	srv := mockOllamaServer(t, "```json\n{\"name\": \"Bob\"}\n```")
	defer srv.Close()

	c := New(srv.URL, "test-model")
	c.HTTPClient = srv.Client()

	var result struct {
		Name string `json:"name"`
	}
	if err := c.GenerateJSON(context.Background(), "Give me JSON", &result); err != nil {
		t.Fatalf("GenerateJSON with fences: %v", err)
	}
	if result.Name != "Bob" {
		t.Errorf("got %q", result.Name)
	}
}

func TestStripJSONFences(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{`{"a":1}`, `{"a":1}`},
		{"```json\n{\"a\":1}\n```", `{"a":1}`},
		{"```\n{\"a\":1}\n```", `{"a":1}`},
		{"  \n```json\n{\"a\":1}\n```\n  ", `{"a":1}`},
	}

	for _, tt := range tests {
		got := stripJSONFences(tt.input)
		if got != tt.want {
			t.Errorf("stripJSONFences(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestGenerateError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("model not loaded"))
	}))
	defer srv.Close()

	c := New(srv.URL, "test-model")
	c.HTTPClient = srv.Client()

	_, err := c.Generate(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error for 503")
	}
}
