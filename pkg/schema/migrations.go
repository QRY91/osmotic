package schema

// Migrations contains the DDL statements executed in order on database init.
// Each statement is run independently so a failure in one doesn't block others.
var Migrations = []string{
	// Core content table
	`CREATE TABLE IF NOT EXISTS items (
		id            TEXT PRIMARY KEY,
		source        TEXT NOT NULL,
		source_id     TEXT NOT NULL,
		source_url    TEXT,
		author        TEXT,
		author_meta   TEXT,
		content       TEXT,
		content_raw   TEXT,
		content_type  TEXT NOT NULL,
		title         TEXT,
		parent_id     TEXT,
		tags          TEXT,
		metadata      TEXT,
		collected_at  TEXT NOT NULL,
		published_at  TEXT,
		checksum      TEXT NOT NULL,
		UNIQUE(source, source_id)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_items_source ON items(source)`,
	`CREATE INDEX IF NOT EXISTS idx_items_author ON items(author)`,
	`CREATE INDEX IF NOT EXISTS idx_items_published ON items(published_at)`,
	`CREATE INDEX IF NOT EXISTS idx_items_collected ON items(collected_at)`,
	`CREATE INDEX IF NOT EXISTS idx_items_content_type ON items(content_type)`,
	`CREATE INDEX IF NOT EXISTS idx_items_checksum ON items(checksum)`,

	// Analysis results
	`CREATE TABLE IF NOT EXISTS analyses (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		item_id       TEXT NOT NULL REFERENCES items(id),
		pass_name     TEXT NOT NULL,
		result        TEXT NOT NULL,
		confidence    REAL,
		model_used    TEXT,
		analyzed_at   TEXT NOT NULL,
		UNIQUE(item_id, pass_name)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_analyses_item ON analyses(item_id)`,
	`CREATE INDEX IF NOT EXISTS idx_analyses_pass ON analyses(pass_name)`,

	// Extracted entities
	`CREATE TABLE IF NOT EXISTS entities (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		name          TEXT NOT NULL,
		entity_type   TEXT NOT NULL,
		aliases       TEXT,
		first_seen    TEXT NOT NULL,
		last_seen     TEXT NOT NULL,
		mention_count INTEGER DEFAULT 1,
		UNIQUE(name, entity_type)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_entities_type ON entities(entity_type)`,
	`CREATE INDEX IF NOT EXISTS idx_entities_name ON entities(name)`,

	// Entity-item junction
	`CREATE TABLE IF NOT EXISTS entity_mentions (
		entity_id     INTEGER NOT NULL REFERENCES entities(id),
		item_id       TEXT NOT NULL REFERENCES items(id),
		context       TEXT,
		mentioned_at  TEXT NOT NULL,
		PRIMARY KEY(entity_id, item_id)
	)`,

	// Entity-entity relationships
	`CREATE TABLE IF NOT EXISTS entity_relations (
		entity_a      INTEGER NOT NULL REFERENCES entities(id),
		entity_b      INTEGER NOT NULL REFERENCES entities(id),
		relation_type TEXT NOT NULL,
		strength      INTEGER DEFAULT 1,
		first_seen    TEXT NOT NULL,
		last_seen     TEXT NOT NULL,
		source_items  TEXT,
		PRIMARY KEY(entity_a, entity_b, relation_type)
	)`,

	// Pattern accumulation
	`CREATE TABLE IF NOT EXISTS patterns (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		pattern_type  TEXT NOT NULL,
		description   TEXT NOT NULL,
		evidence      TEXT NOT NULL,
		confidence    REAL NOT NULL,
		first_seen    TEXT NOT NULL,
		last_seen     TEXT NOT NULL,
		occurrences   INTEGER DEFAULT 1,
		status        TEXT DEFAULT 'active'
	)`,

	`CREATE INDEX IF NOT EXISTS idx_patterns_type ON patterns(pattern_type)`,
	`CREATE INDEX IF NOT EXISTS idx_patterns_status ON patterns(status)`,

	// Collection sources
	`CREATE TABLE IF NOT EXISTS sources (
		id                       INTEGER PRIMARY KEY AUTOINCREMENT,
		source_type              TEXT NOT NULL,
		config                   TEXT NOT NULL,
		enabled                  INTEGER DEFAULT 1,
		last_collected           TEXT,
		collect_interval_minutes INTEGER DEFAULT 60
	)`,
}
