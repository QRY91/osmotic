package collector

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/qry/osmotic/pkg/schema"
)

func TestDocumentCollector_Validate(t *testing.T) {
	c := &DocumentCollector{}

	if err := c.Validate(CollectorConfig{}); err == nil {
		t.Error("expected error for missing path")
	}

	if err := c.Validate(CollectorConfig{
		Params: map[string]string{"path": "/some/file.txt"},
	}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDocumentCollector_SingleTextFile(t *testing.T) {
	c := &DocumentCollector{}
	ctx := context.Background()

	absPath, _ := filepath.Abs("../../testdata/sample.txt")

	items, err := c.Collect(ctx, CollectorConfig{
		Params: map[string]string{"path": absPath},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}

	item := items[0]
	if item.Source != schema.SourceDocument {
		t.Errorf("source: %q", item.Source)
	}
	if item.Title != "sample.txt" {
		t.Errorf("title: %q", item.Title)
	}
	if item.ContentType != schema.ContentDocument {
		t.Errorf("content_type: %q", item.ContentType)
	}
	if item.Content == "" {
		t.Error("content is empty")
	}
	if item.Checksum == "" {
		t.Error("checksum is empty")
	}
}

func TestDocumentCollector_CSVFile(t *testing.T) {
	c := &DocumentCollector{}
	ctx := context.Background()

	absPath, _ := filepath.Abs("../../testdata/sample.csv")

	items, err := c.Collect(ctx, CollectorConfig{
		Params: map[string]string{"path": absPath},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}

	// CSV content should be pipe-delimited lines
	item := items[0]
	if item.Content == "" {
		t.Error("CSV content is empty")
	}
}

func TestDocumentCollector_JSONFile(t *testing.T) {
	c := &DocumentCollector{}
	ctx := context.Background()

	absPath, _ := filepath.Abs("../../testdata/sample.json")

	items, err := c.Collect(ctx, CollectorConfig{
		Params: map[string]string{"path": absPath},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
}

func TestDocumentCollector_Directory(t *testing.T) {
	// Create a temp directory with a few files
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("File A content"), 0644)
	os.WriteFile(filepath.Join(dir, "b.md"), []byte("# File B\n\nMarkdown content"), 0644)
	os.WriteFile(filepath.Join(dir, ".hidden.txt"), []byte("should be skipped"), 0644)
	os.WriteFile(filepath.Join(dir, "binary.exe"), []byte{0, 1, 2}, 0644) // unsupported

	c := &DocumentCollector{}
	ctx := context.Background()

	items, err := c.Collect(ctx, CollectorConfig{
		Params: map[string]string{"path": dir, "recursive": "true"},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	// Should get 2 items (a.txt and b.md — hidden and unsupported skipped)
	if len(items) != 2 {
		t.Errorf("expected 2 items, got %d", len(items))
		for _, item := range items {
			t.Logf("  %s", item.Title)
		}
	}
}

func TestDocumentCollector_MaxItems(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		name := filepath.Join(dir, string(rune('a'+i))+".txt")
		os.WriteFile(name, []byte("content"), 0644)
	}

	c := &DocumentCollector{}
	items, err := c.Collect(context.Background(), CollectorConfig{
		MaxItems: 2,
		Params:   map[string]string{"path": dir, "recursive": "true"},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 items with MaxItems=2, got %d", len(items))
	}
}

func TestDocumentCollector_DeterministicID(t *testing.T) {
	c := &DocumentCollector{}
	ctx := context.Background()
	absPath, _ := filepath.Abs("../../testdata/sample.txt")

	items1, _ := c.Collect(ctx, CollectorConfig{
		Params: map[string]string{"path": absPath},
	})
	items2, _ := c.Collect(ctx, CollectorConfig{
		Params: map[string]string{"path": absPath},
	})

	if items1[0].ID != items2[0].ID {
		t.Error("IDs should be deterministic for same file")
	}
}
