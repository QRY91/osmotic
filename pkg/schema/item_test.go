package schema

import "testing"

func TestGenerateID(t *testing.T) {
	// Deterministic: same input → same output
	id1 := GenerateID("rss", "https://example.com/post/1")
	id2 := GenerateID("rss", "https://example.com/post/1")
	if id1 != id2 {
		t.Errorf("GenerateID not deterministic: %s != %s", id1, id2)
	}

	// 16 hex chars
	if len(id1) != 16 {
		t.Errorf("expected 16 hex chars, got %d: %s", len(id1), id1)
	}

	// Different inputs → different IDs
	id3 := GenerateID("hn", "https://example.com/post/1")
	if id1 == id3 {
		t.Error("different sources should produce different IDs")
	}

	id4 := GenerateID("rss", "https://example.com/post/2")
	if id1 == id4 {
		t.Error("different source_ids should produce different IDs")
	}
}

func TestComputeChecksum(t *testing.T) {
	c1 := ComputeChecksum("hello world")
	c2 := ComputeChecksum("hello world")
	if c1 != c2 {
		t.Errorf("checksum not deterministic: %s != %s", c1, c2)
	}

	c3 := ComputeChecksum("hello world!")
	if c1 == c3 {
		t.Error("different content should produce different checksums")
	}

	// SHA-256 hex is 64 chars
	if len(c1) != 64 {
		t.Errorf("expected 64 hex chars, got %d: %s", len(c1), c1)
	}
}
