package analysis

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/qry/osmotic/pkg/ollama"
	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

// mockOllamaForEntities returns an Ollama mock that responds with entity JSON.
func mockOllamaForEntities(t *testing.T) (*httptest.Server, *ollama.Client) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"model":    "test",
			"response": `{"entities":[{"name":"Alice","type":"person","context":"Alice was mentioned"},{"name":"Acme Corp","type":"organization","context":"at Acme Corp"}]}`,
			"done":     true,
		}
		json.NewEncoder(w).Encode(resp)
	}))
	client := ollama.New(srv.URL, "test")
	client.HTTPClient = srv.Client()
	return srv, client
}

// mockOllamaForTopics returns an Ollama mock that responds with topic JSON.
func mockOllamaForTopics(t *testing.T) (*httptest.Server, *ollama.Client) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"model":    "test",
			"response": `{"topics":["technology","open_source"],"narrative_frame":"announcement","sentiment":0.5}`,
			"done":     true,
		}
		json.NewEncoder(w).Encode(resp)
	}))
	client := ollama.New(srv.URL, "test")
	client.HTTPClient = srv.Client()
	return srv, client
}

func testStoreWithItem(t *testing.T) (*store.Store, schema.Item) {
	t.Helper()
	s, err := store.NewMemory()
	if err != nil {
		t.Fatalf("creating test store: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	item := schema.Item{
		ID:          schema.GenerateID("rss", "test-1"),
		Source:      "rss",
		SourceID:    "test-1",
		Content:     "Alice met Bob at Acme Corp headquarters in Brussels to discuss the new open source project.",
		ContentType: schema.ContentArticle,
		Title:       "Meeting at Acme Corp",
		CollectedAt: schema.NowISO(),
		Checksum:    schema.ComputeChecksum("test content"),
	}
	if err := s.SaveItem(context.Background(), &item); err != nil {
		t.Fatalf("SaveItem: %v", err)
	}
	return s, item
}

func TestEntityPass(t *testing.T) {
	s, item := testStoreWithItem(t)
	srv, client := mockOllamaForEntities(t)
	defer srv.Close()

	pass := &EntityPass{Store: s}
	ctx := context.Background()

	result, err := pass.Analyze(ctx, item, client)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	if result.PassName != "entities" {
		t.Errorf("pass_name: %q", result.PassName)
	}
	if result.ItemID != item.ID {
		t.Errorf("item_id: %q", result.ItemID)
	}
	if result.Confidence < 0.5 {
		t.Errorf("confidence too low: %f", result.Confidence)
	}

	// Check entities were saved to store
	entities, err := s.ListEntities(ctx, store.EntityFilter{})
	if err != nil {
		t.Fatalf("ListEntities: %v", err)
	}
	if len(entities) != 2 {
		t.Errorf("expected 2 entities, got %d", len(entities))
	}

	// Check entity names
	names := make(map[string]bool)
	for _, e := range entities {
		names[e.Name] = true
	}
	if !names["Alice"] {
		t.Error("expected entity 'Alice'")
	}
	if !names["Acme Corp"] {
		t.Error("expected entity 'Acme Corp'")
	}

	// Check entity count
	count, _ := s.CountEntities(ctx)
	if count != 2 {
		t.Errorf("expected 2 entities, got %d", count)
	}
}

func TestTopicsPass(t *testing.T) {
	_, item := testStoreWithItem(t)
	srv, client := mockOllamaForTopics(t)
	defer srv.Close()

	pass := &TopicsPass{}
	ctx := context.Background()

	result, err := pass.Analyze(ctx, item, client)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	if result.PassName != "topics" {
		t.Errorf("pass_name: %q", result.PassName)
	}

	var topics topicsResult
	if err := json.Unmarshal([]byte(result.Result), &topics); err != nil {
		t.Fatalf("parsing result: %v", err)
	}
	if len(topics.Topics) != 2 {
		t.Errorf("expected 2 topics, got %d", len(topics.Topics))
	}
	if topics.NarrativeFrame != "announcement" {
		t.Errorf("narrative_frame: %q", topics.NarrativeFrame)
	}
}

func TestPipeline_RunItem(t *testing.T) {
	s, item := testStoreWithItem(t)

	// Use entity mock for both (topics pass will get entity-shaped JSON but
	// that's fine for pipeline orchestration testing)
	srv, client := mockOllamaForEntities(t)
	defer srv.Close()

	pipeline := NewPipeline(s, client,
		&EntityPass{Store: s},
		&TopicsPass{},
	)

	ctx := context.Background()
	if err := pipeline.RunItem(ctx, item); err != nil {
		t.Fatalf("RunItem: %v", err)
	}

	// Both passes should have saved results
	a1, _ := s.GetAnalysis(ctx, item.ID, "entities")
	if a1 == nil {
		t.Error("entities analysis not saved")
	}

	// Topics pass will save (even if JSON shape doesn't match perfectly, the
	// mock just returns whatever, and we're testing pipeline orchestration)
	a2, _ := s.GetAnalysis(ctx, item.ID, "topics")
	if a2 == nil {
		t.Error("topics analysis not saved")
	}
}

func TestPipeline_RunPass(t *testing.T) {
	s, _ := testStoreWithItem(t)
	srv, client := mockOllamaForEntities(t)
	defer srv.Close()

	pipeline := NewPipeline(s, client,
		&EntityPass{Store: s},
	)

	ctx := context.Background()
	n, err := pipeline.RunPass(ctx, "entities", "", 0)
	if err != nil {
		t.Fatalf("RunPass: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 processed, got %d", n)
	}

	// Running again should process 0 (already analyzed)
	n2, err := pipeline.RunPass(ctx, "entities", "", 0)
	if err != nil {
		t.Fatalf("RunPass second time: %v", err)
	}
	if n2 != 0 {
		t.Errorf("expected 0 processed on second run, got %d", n2)
	}
}
