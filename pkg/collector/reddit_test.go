package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/qry/osmotic/pkg/schema"
)

func TestRedditCollector_Validate(t *testing.T) {
	c := &RedditCollector{}

	if err := c.Validate(CollectorConfig{}); err == nil {
		t.Error("expected error for missing subreddit")
	}

	if err := c.Validate(CollectorConfig{
		Params: map[string]string{"subreddit": "technology"},
	}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if err := c.Validate(CollectorConfig{
		Params: map[string]string{"subreddit": "technology", "sort": "bogus"},
	}); err == nil {
		t.Error("expected error for invalid sort")
	}

	for _, sort := range []string{"hot", "new", "rising", "top"} {
		if err := c.Validate(CollectorConfig{
			Params: map[string]string{"subreddit": "tech", "sort": sort},
		}); err != nil {
			t.Errorf("sort=%q should be valid: %v", sort, err)
		}
	}
}

func TestRedditCollector_Collect(t *testing.T) {
	data, err := os.ReadFile("../../testdata/reddit_subreddit.json")
	if err != nil {
		t.Fatalf("reading test fixture: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	}))
	defer srv.Close()

	// Use a rewrite transport to redirect reddit.com to our test server
	transport := &rewriteTransport{
		origURL: "https://www.reddit.com",
		newURL:  srv.URL,
	}

	c := &RedditCollector{
		Client: &http.Client{Transport: transport},
	}

	items, err := c.Collect(context.Background(), CollectorConfig{
		Params: map[string]string{"subreddit": "technology"},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	// Should get 2 items (stickied post is skipped)
	if len(items) != 2 {
		t.Fatalf("expected 2 items (stickied skipped), got %d", len(items))
	}

	// Check first item (self post)
	first := items[0]
	if first.Source != schema.SourceReddit {
		t.Errorf("source: %q", first.Source)
	}
	if first.Title != "New open source tool for data analysis" {
		t.Errorf("title: %q", first.Title)
	}
	if first.Author != "tech_user" {
		t.Errorf("author: %q", first.Author)
	}
	if first.SourceID != "t3_abc001" {
		t.Errorf("source_id: %q", first.SourceID)
	}
	if first.ContentType != schema.ContentPost {
		t.Errorf("content_type: %q (expected post for self post)", first.ContentType)
	}

	// Check second item (link post)
	second := items[1]
	if second.ContentType != schema.ContentArticle {
		t.Errorf("content_type: %q (expected article for link post)", second.ContentType)
	}
	if second.Content != "https://example.com/security-advisory" {
		t.Errorf("link post content should be URL: %q", second.Content)
	}

	// IDs should be deterministic
	expectedID := schema.GenerateID(schema.SourceReddit, "t3_abc001")
	if first.ID != expectedID {
		t.Errorf("id: %q != %q", first.ID, expectedID)
	}
}
