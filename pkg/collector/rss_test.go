package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/qry/osmotic/pkg/schema"
)

func TestRSSCollector_Validate(t *testing.T) {
	c := &RSSCollector{}

	if err := c.Validate(CollectorConfig{}); err == nil {
		t.Error("expected error for missing url")
	}

	if err := c.Validate(CollectorConfig{
		Params: map[string]string{"url": "https://example.com/feed"},
	}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRSSCollector_Collect(t *testing.T) {
	feedData, err := os.ReadFile("../../testdata/rss_feed.xml")
	if err != nil {
		t.Fatalf("reading test fixture: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.Write(feedData)
	}))
	defer srv.Close()

	c := &RSSCollector{}
	items, err := c.Collect(context.Background(), CollectorConfig{
		Params: map[string]string{"url": srv.URL},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}

	// Check first item
	first := items[0]
	if first.Title != "First Post" {
		t.Errorf("title: %q", first.Title)
	}
	if first.Source != schema.SourceRSS {
		t.Errorf("source: %q", first.Source)
	}
	if first.SourceID != "post-001" {
		t.Errorf("source_id: %q (expected GUID)", first.SourceID)
	}
	if first.SourceURL != "https://example.com/post/1" {
		t.Errorf("source_url: %q", first.SourceURL)
	}
	if first.ContentType != schema.ContentArticle {
		t.Errorf("content_type: %q", first.ContentType)
	}

	// Third item should use link as ID (no GUID)
	third := items[2]
	if third.SourceID != "https://example.com/post/3" {
		t.Errorf("third item source_id should be link, got %q", third.SourceID)
	}

	// Deterministic IDs
	expectedID := schema.GenerateID(schema.SourceRSS, "post-001")
	if first.ID != expectedID {
		t.Errorf("id: %q != %q", first.ID, expectedID)
	}
}

func TestRSSCollector_MaxItems(t *testing.T) {
	feedData, _ := os.ReadFile("../../testdata/rss_feed.xml")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.Write(feedData)
	}))
	defer srv.Close()

	c := &RSSCollector{}
	items, err := c.Collect(context.Background(), CollectorConfig{
		MaxItems: 2,
		Params:   map[string]string{"url": srv.URL},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 items with MaxItems=2, got %d", len(items))
	}
}

func TestRSSCollector_Since(t *testing.T) {
	feedData, _ := os.ReadFile("../../testdata/rss_feed.xml")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.Write(feedData)
	}))
	defer srv.Close()

	c := &RSSCollector{}
	// Only items after Feb 2, 2026
	since := time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)
	items, err := c.Collect(context.Background(), CollectorConfig{
		Since:  since,
		Params: map[string]string{"url": srv.URL},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 items after Feb 2, got %d", len(items))
	}
}
