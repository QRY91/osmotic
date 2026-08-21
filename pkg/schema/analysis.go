package schema

// Analysis stores the result of a single analysis pass on an item.
// Phase 2 — defined now for DDL completeness.
type Analysis struct {
	ID         int     `json:"id"`
	ItemID     string  `json:"item_id"`
	PassName   string  `json:"pass_name"`
	Result     string  `json:"result"` // JSON
	Confidence float64 `json:"confidence"`
	ModelUsed  string  `json:"model_used,omitempty"`
	AnalyzedAt string  `json:"analyzed_at"`
}

// Entity is an extracted named entity (person, org, location, etc.).
type Entity struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	EntityType   string `json:"entity_type"`
	Aliases      string `json:"aliases,omitempty"` // JSON array
	FirstSeen    string `json:"first_seen"`
	LastSeen     string `json:"last_seen"`
	MentionCount int    `json:"mention_count"`
}

// EntityMention links an entity to an item where it was found.
type EntityMention struct {
	EntityID    int    `json:"entity_id"`
	ItemID      string `json:"item_id"`
	Context     string `json:"context,omitempty"`
	MentionedAt string `json:"mentioned_at"`
}

// EntityRelation tracks co-occurrence or other relationships between entities.
type EntityRelation struct {
	EntityA      int    `json:"entity_a"`
	EntityB      int    `json:"entity_b"`
	RelationType string `json:"relation_type"`
	Strength     int    `json:"strength"`
	FirstSeen    string `json:"first_seen"`
	LastSeen     string `json:"last_seen"`
	SourceItems  string `json:"source_items,omitempty"` // JSON array
}

// Pattern tracks multi-day pattern accumulation — osmotic's core feature.
type Pattern struct {
	ID          int     `json:"id"`
	PatternType string  `json:"pattern_type"`
	Description string  `json:"description"`
	Evidence    string  `json:"evidence"` // JSON
	Confidence  float64 `json:"confidence"`
	FirstSeen   string  `json:"first_seen"`
	LastSeen    string  `json:"last_seen"`
	Occurrences int     `json:"occurrences"`
	Status      string  `json:"status"` // active, resolved, archived
}
