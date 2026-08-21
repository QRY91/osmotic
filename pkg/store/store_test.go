package store

import (
	"context"
	"testing"
	"time"

	"github.com/qry/osmotic/pkg/schema"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewMemory()
	if err != nil {
		t.Fatalf("creating test store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestMigrationIdempotency(t *testing.T) {
	s := testStore(t)
	// Running migrate again should not fail
	if err := s.migrate(); err != nil {
		t.Fatalf("second migration failed: %v", err)
	}
}

func TestSaveAndGetItem(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	item := &schema.Item{
		ID:          schema.GenerateID("rss", "post-1"),
		Source:      "rss",
		SourceID:    "post-1",
		SourceURL:   "https://example.com/post/1",
		Author:      "alice",
		Content:     "Hello world",
		ContentType: schema.ContentArticle,
		Title:       "Test Post",
		CollectedAt: schema.NowISO(),
		PublishedAt: schema.NowISO(),
		Checksum:    schema.ComputeChecksum("Hello world"),
	}

	if err := s.SaveItem(ctx, item); err != nil {
		t.Fatalf("SaveItem: %v", err)
	}

	got, err := s.GetItem(ctx, item.ID)
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if got == nil {
		t.Fatal("GetItem returned nil")
	}
	if got.Title != "Test Post" {
		t.Errorf("expected title 'Test Post', got %q", got.Title)
	}
	if got.Author != "alice" {
		t.Errorf("expected author 'alice', got %q", got.Author)
	}
	if got.Checksum != item.Checksum {
		t.Errorf("checksum mismatch")
	}
}

func TestUpsertBehavior(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	item := &schema.Item{
		ID:          schema.GenerateID("rss", "post-1"),
		Source:      "rss",
		SourceID:    "post-1",
		Content:     "version 1",
		ContentType: schema.ContentArticle,
		Title:       "Original Title",
		CollectedAt: schema.NowISO(),
		Checksum:    schema.ComputeChecksum("version 1"),
	}

	if err := s.SaveItem(ctx, item); err != nil {
		t.Fatalf("first SaveItem: %v", err)
	}

	// Update content and title
	item.Content = "version 2"
	item.Title = "Updated Title"
	item.Checksum = schema.ComputeChecksum("version 2")

	if err := s.SaveItem(ctx, item); err != nil {
		t.Fatalf("second SaveItem: %v", err)
	}

	got, err := s.GetItem(ctx, item.ID)
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if got.Content != "version 2" {
		t.Errorf("content not updated: %q", got.Content)
	}
	if got.Title != "Updated Title" {
		t.Errorf("title not updated: %q", got.Title)
	}

	// Should still be 1 item total
	count, err := s.CountItems(ctx)
	if err != nil {
		t.Fatalf("CountItems: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 item after upsert, got %d", count)
	}
}

func TestCountItemsBySource(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	sources := []struct{ source, id string }{
		{"rss", "r1"}, {"rss", "r2"}, {"rss", "r3"},
		{"hn", "h1"}, {"hn", "h2"},
	}
	for _, src := range sources {
		item := &schema.Item{
			ID:          schema.GenerateID(src.source, src.id),
			Source:      src.source,
			SourceID:    src.id,
			ContentType: schema.ContentArticle,
			CollectedAt: schema.NowISO(),
			Checksum:    schema.ComputeChecksum(src.id),
		}
		if err := s.SaveItem(ctx, item); err != nil {
			t.Fatalf("SaveItem: %v", err)
		}
	}

	counts, err := s.CountItemsBySource(ctx)
	if err != nil {
		t.Fatalf("CountItemsBySource: %v", err)
	}
	if len(counts) != 2 {
		t.Fatalf("expected 2 sources, got %d", len(counts))
	}
	// First should be rss (3 items)
	if counts[0].Source != "rss" || counts[0].Count != 3 {
		t.Errorf("expected rss:3, got %s:%d", counts[0].Source, counts[0].Count)
	}
	if counts[1].Source != "hn" || counts[1].Count != 2 {
		t.Errorf("expected hn:2, got %s:%d", counts[1].Source, counts[1].Count)
	}
}

func TestGetItemsWithFilter(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	now := time.Now().UTC()
	for i, src := range []string{"rss", "rss", "hn"} {
		item := &schema.Item{
			ID:          schema.GenerateID(src, string(rune('a'+i))),
			Source:      src,
			SourceID:    string(rune('a' + i)),
			ContentType: schema.ContentArticle,
			Title:       src + " item",
			CollectedAt: schema.TimeToISO(now.Add(time.Duration(-i) * time.Hour)),
			Checksum:    schema.ComputeChecksum(string(rune('a' + i))),
		}
		if err := s.SaveItem(ctx, item); err != nil {
			t.Fatalf("SaveItem: %v", err)
		}
	}

	// Filter by source
	items, err := s.GetItems(ctx, ItemFilter{Source: "rss"})
	if err != nil {
		t.Fatalf("GetItems: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 rss items, got %d", len(items))
	}

	// Limit
	items, err = s.GetItems(ctx, ItemFilter{Limit: 1})
	if err != nil {
		t.Fatalf("GetItems: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("expected 1 item with limit, got %d", len(items))
	}
}

func TestSourceCRUD(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	src := &schema.Source{
		SourceType:             "rss",
		Config:                 `{"url":"https://example.com/feed.xml"}`,
		Enabled:                true,
		CollectIntervalMinutes: 60,
	}

	id, err := s.SaveSource(ctx, src)
	if err != nil {
		t.Fatalf("SaveSource: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	// List
	sources, err := s.ListSources(ctx)
	if err != nil {
		t.Fatalf("ListSources: %v", err)
	}
	if len(sources) != 1 {
		t.Fatalf("expected 1 source, got %d", len(sources))
	}
	if sources[0].SourceType != "rss" {
		t.Errorf("expected source_type 'rss', got %q", sources[0].SourceType)
	}
	if !sources[0].Enabled {
		t.Error("source should be enabled")
	}

	// Get
	got, err := s.GetSource(ctx, id)
	if err != nil {
		t.Fatalf("GetSource: %v", err)
	}
	if got == nil {
		t.Fatal("GetSource returned nil")
	}

	// Disable
	if err := s.UpdateSourceEnabled(ctx, id, false); err != nil {
		t.Fatalf("UpdateSourceEnabled: %v", err)
	}
	got, _ = s.GetSource(ctx, id)
	if got.Enabled {
		t.Error("source should be disabled after update")
	}

	// Enable again
	if err := s.UpdateSourceEnabled(ctx, id, true); err != nil {
		t.Fatalf("UpdateSourceEnabled: %v", err)
	}

	// Delete
	if err := s.DeleteSource(ctx, id); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	got, _ = s.GetSource(ctx, id)
	if got != nil {
		t.Error("source should be nil after delete")
	}
}

func TestAnalysisCRUD(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	// Create an item first
	item := &schema.Item{
		ID:          schema.GenerateID("rss", "a1"),
		Source:      "rss",
		SourceID:    "a1",
		Content:     "Alice met Bob at Acme Corp in Brussels.",
		ContentType: schema.ContentArticle,
		CollectedAt: schema.NowISO(),
		Checksum:    schema.ComputeChecksum("Alice met Bob at Acme Corp in Brussels."),
	}
	if err := s.SaveItem(ctx, item); err != nil {
		t.Fatalf("SaveItem: %v", err)
	}

	// Save analysis
	analysis := &schema.Analysis{
		ItemID:     item.ID,
		PassName:   "entities",
		Result:     `{"entities":[{"name":"Alice","type":"person"}]}`,
		Confidence: 0.85,
		ModelUsed:  "mistral:7b",
		AnalyzedAt: schema.NowISO(),
	}
	if err := s.SaveAnalysis(ctx, analysis); err != nil {
		t.Fatalf("SaveAnalysis: %v", err)
	}

	// Get analysis
	got, err := s.GetAnalysis(ctx, item.ID, "entities")
	if err != nil {
		t.Fatalf("GetAnalysis: %v", err)
	}
	if got == nil {
		t.Fatal("GetAnalysis returned nil")
	}
	if got.Confidence != 0.85 {
		t.Errorf("confidence: %f", got.Confidence)
	}

	// Non-existent pass
	got2, err := s.GetAnalysis(ctx, item.ID, "topics")
	if err != nil {
		t.Fatalf("GetAnalysis: %v", err)
	}
	if got2 != nil {
		t.Error("expected nil for non-existent pass")
	}

	// Unanalyzed items
	unanalyzed, err := s.UnanalyzedItems(ctx, "topics", "", 0)
	if err != nil {
		t.Fatalf("UnanalyzedItems: %v", err)
	}
	if len(unanalyzed) != 1 {
		t.Errorf("expected 1 unanalyzed for topics, got %d", len(unanalyzed))
	}

	// After entities pass, item should NOT show as unanalyzed for entities
	unanalyzed2, err := s.UnanalyzedItems(ctx, "entities", "", 0)
	if err != nil {
		t.Fatalf("UnanalyzedItems: %v", err)
	}
	if len(unanalyzed2) != 0 {
		t.Errorf("expected 0 unanalyzed for entities, got %d", len(unanalyzed2))
	}

	// Count analyses
	counts, err := s.CountAnalyses(ctx)
	if err != nil {
		t.Fatalf("CountAnalyses: %v", err)
	}
	if counts["entities"] != 1 {
		t.Errorf("entities count: %d", counts["entities"])
	}
}

func TestEntityCRUD(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	// Create item for mention
	item := &schema.Item{
		ID:          schema.GenerateID("rss", "e1"),
		Source:      "rss",
		SourceID:    "e1",
		Content:     "test",
		ContentType: schema.ContentArticle,
		CollectedAt: schema.NowISO(),
		Checksum:    schema.ComputeChecksum("test"),
	}
	s.SaveItem(ctx, item)

	now := schema.NowISO()

	// Save entity
	entity := &schema.Entity{
		Name:         "Alice Smith",
		EntityType:   "person",
		FirstSeen:    now,
		LastSeen:     now,
		MentionCount: 1,
	}
	id, err := s.SaveEntity(ctx, entity)
	if err != nil {
		t.Fatalf("SaveEntity: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	// Save again (upsert should increment mention_count)
	entity2 := &schema.Entity{
		Name:         "Alice Smith",
		EntityType:   "person",
		FirstSeen:    now,
		LastSeen:     now,
		MentionCount: 1,
	}
	id2, err := s.SaveEntity(ctx, entity2)
	if err != nil {
		t.Fatalf("SaveEntity upsert: %v", err)
	}
	if id2 != id {
		t.Errorf("upsert should return same ID: %d != %d", id2, id)
	}

	// Check mention count increased
	got, err := s.GetEntityByName(ctx, "Alice Smith", "person")
	if err != nil {
		t.Fatalf("GetEntityByName: %v", err)
	}
	if got.MentionCount != 2 {
		t.Errorf("mention_count should be 2 after upsert, got %d", got.MentionCount)
	}

	// Save mention
	mention := &schema.EntityMention{
		EntityID:    id,
		ItemID:      item.ID,
		Context:     "Alice Smith was mentioned",
		MentionedAt: now,
	}
	if err := s.SaveEntityMention(ctx, mention); err != nil {
		t.Fatalf("SaveEntityMention: %v", err)
	}

	// List entities
	entities, err := s.ListEntities(ctx, EntityFilter{})
	if err != nil {
		t.Fatalf("ListEntities: %v", err)
	}
	if len(entities) != 1 {
		t.Fatalf("expected 1 entity, got %d", len(entities))
	}

	// List with type filter
	entities2, err := s.ListEntities(ctx, EntityFilter{EntityType: "organization"})
	if err != nil {
		t.Fatalf("ListEntities: %v", err)
	}
	if len(entities2) != 0 {
		t.Errorf("expected 0 orgs, got %d", len(entities2))
	}

	// Count
	count, err := s.CountEntities(ctx)
	if err != nil {
		t.Fatalf("CountEntities: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 entity, got %d", count)
	}

	// Get mentions
	mentions, err := s.GetEntityMentions(ctx, id, 0)
	if err != nil {
		t.Fatalf("GetEntityMentions: %v", err)
	}
	if len(mentions) != 1 {
		t.Errorf("expected 1 mention, got %d", len(mentions))
	}
}

func TestSaveItems(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	items := make([]schema.Item, 5)
	for i := range items {
		id := string(rune('a' + i))
		items[i] = schema.Item{
			ID:          schema.GenerateID("rss", id),
			Source:      "rss",
			SourceID:    id,
			ContentType: schema.ContentArticle,
			CollectedAt: schema.NowISO(),
			Checksum:    schema.ComputeChecksum(id),
		}
	}

	n, err := s.SaveItems(ctx, items)
	if err != nil {
		t.Fatalf("SaveItems: %v", err)
	}
	if n != 5 {
		t.Errorf("expected 5 inserted, got %d", n)
	}

	count, _ := s.CountItems(ctx)
	if count != 5 {
		t.Errorf("expected 5 items, got %d", count)
	}
}
