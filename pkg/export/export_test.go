package export

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

func seedStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.NewMemory()
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	items := []schema.Item{
		{
			ID: "abc123", Source: "rss", SourceID: "1",
			SourceURL: "https://example.com/1", Author: "alice",
			Title: "First Article", ContentType: "article",
			Content: "Content one", CollectedAt: "2025-01-15T10:00:00Z",
			PublishedAt: "2025-01-15T09:00:00Z", Checksum: "aaa",
		},
		{
			ID: "def456", Source: "hn", SourceID: "2",
			SourceURL: "https://news.ycombinator.com/item?id=2", Author: "bob",
			Title: "HN Post", ContentType: "post",
			Content: "Content two", CollectedAt: "2025-01-15T11:00:00Z",
			PublishedAt: "2025-01-15T10:30:00Z", Checksum: "bbb",
		},
	}
	if _, err := s.SaveItems(ctx, items); err != nil {
		t.Fatal(err)
	}

	return s
}

func TestExportCSV(t *testing.T) {
	s := seedStore(t)
	defer s.Close()

	dir := t.TempDir()
	out := filepath.Join(dir, "export.csv")

	ctx := context.Background()
	err := Run(ctx, s, Config{
		Format: FormatCSV,
		Output: out,
	})
	if err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	records, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	// Header + 2 data rows
	if len(records) != 3 {
		t.Fatalf("expected 3 rows (header + 2 items), got %d", len(records))
	}

	// Check header
	if records[0][0] != "id" {
		t.Errorf("expected first header to be 'id', got %q", records[0][0])
	}

	// Check data contains our items
	ids := map[string]bool{}
	for _, row := range records[1:] {
		ids[row[0]] = true
	}
	if !ids["abc123"] || !ids["def456"] {
		t.Error("missing expected item IDs in CSV")
	}
}

func TestExportJSON(t *testing.T) {
	s := seedStore(t)
	defer s.Close()

	dir := t.TempDir()
	out := filepath.Join(dir, "export.json")

	ctx := context.Background()
	err := Run(ctx, s, Config{
		Format: FormatJSON,
		Output: out,
	})
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	var result struct {
		ExportedAt string        `json:"exported_at"`
		ItemCount  int           `json:"item_count"`
		Items      []schema.Item `json:"items"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if result.ItemCount != 2 {
		t.Errorf("expected 2 items, got %d", result.ItemCount)
	}
	if len(result.Items) != 2 {
		t.Errorf("expected 2 items in array, got %d", len(result.Items))
	}
}

func TestExportSQLite(t *testing.T) {
	s := seedStore(t)
	defer s.Close()

	dir := t.TempDir()
	out := filepath.Join(dir, "export.sqlite")

	ctx := context.Background()
	err := Run(ctx, s, Config{
		Format: FormatSQLite,
		Output: out,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Open the exported DB and verify items
	dest, err := store.New(out)
	if err != nil {
		t.Fatal(err)
	}
	defer dest.Close()

	count, err := dest.CountItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("expected 2 items in export, got %d", count)
	}
}

func TestExportCSV_SourceFilter(t *testing.T) {
	s := seedStore(t)
	defer s.Close()

	dir := t.TempDir()
	out := filepath.Join(dir, "rss_only.csv")

	ctx := context.Background()
	err := Run(ctx, s, Config{
		Format: FormatCSV,
		Output: out,
		Source: "rss",
	})
	if err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	records, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	// Header + 1 rss item
	if len(records) != 2 {
		t.Fatalf("expected 2 rows (header + 1 rss item), got %d", len(records))
	}
}

func TestExportGEXF_NoEntities(t *testing.T) {
	s := seedStore(t)
	defer s.Close()

	dir := t.TempDir()
	out := filepath.Join(dir, "graph.gexf")

	ctx := context.Background()
	err := Run(ctx, s, Config{
		Format: FormatGEXF,
		Output: out,
	})
	if err == nil {
		t.Fatal("expected error for empty entities")
	}
}

func TestExportGEXF_WithEntities(t *testing.T) {
	s := seedStore(t)
	defer s.Close()

	ctx := context.Background()

	// Add entities and a relation
	e1 := &schema.Entity{Name: "Alice", EntityType: "person",
		FirstSeen: "2025-01-15T10:00:00Z", LastSeen: "2025-01-15T10:00:00Z", MentionCount: 5}
	e2 := &schema.Entity{Name: "Bob Corp", EntityType: "organization",
		FirstSeen: "2025-01-15T10:00:00Z", LastSeen: "2025-01-15T10:00:00Z", MentionCount: 3}

	id1, _ := s.SaveEntity(ctx, e1)
	id2, _ := s.SaveEntity(ctx, e2)

	s.SaveEntityRelation(ctx, &schema.EntityRelation{
		EntityA: id1, EntityB: id2, RelationType: "mentioned_together",
		Strength: 2, FirstSeen: "2025-01-15T10:00:00Z", LastSeen: "2025-01-15T10:00:00Z",
	})

	dir := t.TempDir()
	out := filepath.Join(dir, "graph.gexf")

	err := Run(ctx, s, Config{
		Format: FormatGEXF,
		Output: out,
	})
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	content := string(data)
	if !strings.Contains(content, "<gexf") {
		t.Error("missing gexf root element")
	}
	if !strings.Contains(content, "Alice") {
		t.Error("missing entity Alice")
	}
	if !strings.Contains(content, "Bob Corp") {
		t.Error("missing entity Bob Corp")
	}
	if !strings.Contains(content, "mentioned_together") {
		t.Error("missing relation type")
	}
}

func TestXmlEscape(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"hello", "hello"},
		{"a & b", "a &amp; b"},
		{"<tag>", "&lt;tag&gt;"},
		{`"quoted"`, "&quot;quoted&quot;"},
	}
	for _, tt := range tests {
		got := xmlEscape(tt.input)
		if got != tt.want {
			t.Errorf("xmlEscape(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestUnknownFormat(t *testing.T) {
	s := seedStore(t)
	defer s.Close()

	ctx := context.Background()
	err := Run(ctx, s, Config{
		Format: "unknown",
		Output: "/dev/null",
	})
	if err == nil {
		t.Fatal("expected error for unknown format")
	}
}
