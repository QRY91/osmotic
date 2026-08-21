package collector

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/qry/osmotic/pkg/schema"
)

func TestHNCollector_Validate(t *testing.T) {
	c := &HNCollector{}

	// Default (empty stories) is valid — defaults to topstories
	if err := c.Validate(CollectorConfig{Params: map[string]string{}}); err != nil {
		t.Errorf("empty stories should default to topstories: %v", err)
	}

	for _, valid := range []string{"topstories", "newstories", "beststories"} {
		if err := c.Validate(CollectorConfig{
			Params: map[string]string{"stories": valid},
		}); err != nil {
			t.Errorf("stories=%q should be valid: %v", valid, err)
		}
	}

	if err := c.Validate(CollectorConfig{
		Params: map[string]string{"stories": "bogus"},
	}); err == nil {
		t.Error("expected error for invalid stories type")
	}
}

func hnTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		switch {
		case strings.HasSuffix(path, "/topstories.json"):
			data, _ := os.ReadFile("../../testdata/hn_topstories.json")
			w.Write(data)
		case strings.Contains(path, "/item/"):
			// Extract item ID from path like /v0/item/12345.json
			parts := strings.Split(path, "/")
			idPart := parts[len(parts)-1]
			idPart = strings.TrimSuffix(idPart, ".json")
			filename := fmt.Sprintf("../../testdata/hn_item_%s.json", idPart)
			data, err := os.ReadFile(filename)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestHNCollector_Collect(t *testing.T) {
	srv := hnTestServer(t)
	defer srv.Close()

	c := &HNCollector{Client: srv.Client()}

	// Override the base URL by using a custom transport
	// We need to replace the base URL — use a wrapper approach
	transport := &rewriteTransport{
		base:    srv.Client().Transport,
		origURL: "https://hacker-news.firebaseio.com/v0",
		newURL:  srv.URL + "/v0",
	}
	c.Client = &http.Client{Transport: transport}

	items, err := c.Collect(context.Background(), CollectorConfig{
		MaxItems: 10,
		Params:   map[string]string{"stories": "topstories"},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}

	// Check first item
	first := items[0]
	if first.Title != "Show HN: A new approach to text editors" {
		t.Errorf("title: %q", first.Title)
	}
	if first.Source != schema.SourceHN {
		t.Errorf("source: %q", first.Source)
	}
	if first.Author != "dang" {
		t.Errorf("author: %q", first.Author)
	}
	if first.SourceID != "12345" {
		t.Errorf("source_id: %q", first.SourceID)
	}

	// Third item has text content instead of URL
	third := items[2]
	if third.Author != "tptacek" {
		t.Errorf("third author: %q", third.Author)
	}
	if !strings.Contains(third.Content, "memory safety") {
		t.Errorf("third content should contain text: %q", third.Content)
	}
}

// rewriteTransport rewrites URLs from origURL to newURL for testing.
type rewriteTransport struct {
	base    http.RoundTripper
	origURL string
	newURL  string
}

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	url := req.URL.String()
	url = strings.Replace(url, t.origURL, t.newURL, 1)
	newReq, err := http.NewRequestWithContext(req.Context(), req.Method, url, req.Body)
	if err != nil {
		return nil, err
	}
	rt := t.base
	if rt == nil {
		rt = http.DefaultTransport
	}
	return rt.RoundTrip(newReq)
}
