package publish

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

func TestGenerateSite_Empty(t *testing.T) {
	s, err := store.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	dir := t.TempDir()
	ctx := context.Background()

	err = GenerateSite(ctx, s, SiteConfig{
		OutputDir: dir,
		SiteTitle: "Test Archive",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Check files exist
	for _, name := range []string{"index.html", "entities.html", "timeline.html", "static/style.css"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}

	// Check index.html has title
	data, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if !strings.Contains(string(data), "Test Archive") {
		t.Error("index.html missing site title")
	}
}

func TestGenerateSite_WithData(t *testing.T) {
	s, err := store.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ctx := context.Background()

	// Add some items
	items := []schema.Item{
		{
			ID: "abc123", Source: "rss", SourceID: "1",
			SourceURL: "https://example.com/1", Title: "Test Article One",
			ContentType: "article", Content: "Some content",
			CollectedAt: "2025-01-15T10:00:00Z", PublishedAt: "2025-01-15T09:00:00Z",
			Checksum: "aaa",
		},
		{
			ID: "def456", Source: "hn", SourceID: "2",
			SourceURL: "https://news.ycombinator.com/item?id=2", Title: "HN Post",
			ContentType: "post", Content: "HN content here",
			CollectedAt: "2025-01-15T11:00:00Z", PublishedAt: "2025-01-15T10:30:00Z",
			Checksum: "bbb",
		},
	}
	s.SaveItems(ctx, items)

	// Add an entity
	entity := &schema.Entity{
		Name: "Test Corp", EntityType: "organization",
		FirstSeen: "2025-01-15T10:00:00Z", LastSeen: "2025-01-15T10:00:00Z",
		MentionCount: 3,
	}
	s.SaveEntity(ctx, entity)

	dir := t.TempDir()

	err = GenerateSite(ctx, s, SiteConfig{
		OutputDir: dir,
		SiteTitle: "Data Test",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Check index has items
	indexData, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	indexStr := string(indexData)
	if !strings.Contains(indexStr, "Test Article One") {
		t.Error("index.html missing item title")
	}
	if !strings.Contains(indexStr, "HN Post") {
		t.Error("index.html missing HN item")
	}

	// Check entities page
	entityData, _ := os.ReadFile(filepath.Join(dir, "entities.html"))
	entityStr := string(entityData)
	if !strings.Contains(entityStr, "Test Corp") {
		t.Error("entities.html missing entity name")
	}
	if !strings.Contains(entityStr, "organization") {
		t.Error("entities.html missing entity type")
	}

	// Check timeline page
	timelineData, _ := os.ReadFile(filepath.Join(dir, "timeline.html"))
	timelineStr := string(timelineData)
	if !strings.Contains(timelineStr, "Test Article One") {
		t.Error("timeline.html missing item")
	}
}

func TestToItemView(t *testing.T) {
	item := schema.Item{
		Source:      "rss",
		SourceURL:   "https://example.com",
		Title:       "My Title",
		PublishedAt: "2025-01-15T10:00:00Z",
	}

	v := toItemView(item)
	if v.DisplayTitle != "My Title" {
		t.Errorf("got title %q, want %q", v.DisplayTitle, "My Title")
	}
	if v.Source != "rss" {
		t.Errorf("got source %q, want %q", v.Source, "rss")
	}
	if v.PublishedFmt == "" {
		t.Error("expected non-empty published format")
	}
}

func TestToItemView_NoTitle(t *testing.T) {
	item := schema.Item{
		Source:  "hn",
		Content: "Short content as title",
	}

	v := toItemView(item)
	if v.DisplayTitle != "Short content as title" {
		t.Errorf("expected content to be used as title, got %q", v.DisplayTitle)
	}
}

func TestToItemView_LongContent(t *testing.T) {
	item := schema.Item{
		Source:  "hn",
		Content: strings.Repeat("a", 200),
	}

	v := toItemView(item)
	if len(v.DisplayTitle) > 80 {
		t.Errorf("expected truncated title, got length %d", len(v.DisplayTitle))
	}
}
