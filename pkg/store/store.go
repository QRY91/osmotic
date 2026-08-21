package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/qry/osmotic/pkg/schema"
	_ "modernc.org/sqlite"
)

// Store wraps a SQLite database for osmotic's data lake.
type Store struct {
	db *sql.DB
}

// New opens (or creates) the SQLite database at dbPath, enables WAL mode,
// sets a busy timeout, and runs all migrations.
func New(dbPath string) (*Store, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("creating database directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	// Single connection for WAL mode setup
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("setting WAL mode: %w", err)
	}
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		db.Close()
		return nil, fmt.Errorf("setting busy timeout: %w", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enabling foreign keys: %w", err)
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("running migrations: %w", err)
	}

	return s, nil
}

// NewMemory creates an in-memory store for testing.
func NewMemory() (*Store, error) {
	return New(":memory:")
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	for _, stmt := range schema.Migrations {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migration failed: %w\n  SQL: %s", err, stmt)
		}
	}
	return nil
}

// --- Item CRUD ---

const upsertItemSQL = `
INSERT INTO items (id, source, source_id, source_url, author, author_meta,
	content, content_raw, content_type, title, parent_id, tags, metadata,
	collected_at, published_at, checksum)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(source, source_id) DO UPDATE SET
	content      = excluded.content,
	content_raw  = excluded.content_raw,
	title        = excluded.title,
	tags         = excluded.tags,
	metadata     = excluded.metadata,
	collected_at = excluded.collected_at,
	checksum     = excluded.checksum
`

// SaveItem inserts or updates an item (upsert on source+source_id).
func (s *Store) SaveItem(ctx context.Context, item *schema.Item) error {
	_, err := s.db.ExecContext(ctx, upsertItemSQL,
		item.ID, item.Source, item.SourceID, item.SourceURL,
		item.Author, item.AuthorMeta,
		item.Content, item.ContentRaw, item.ContentType,
		item.Title, item.ParentID, item.Tags, item.Metadata,
		item.CollectedAt, item.PublishedAt, item.Checksum,
	)
	if err != nil {
		return fmt.Errorf("saving item %s: %w", item.ID, err)
	}
	return nil
}

// SaveItems saves multiple items in a single transaction.
func (s *Store) SaveItems(ctx context.Context, items []schema.Item) (inserted int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, upsertItemSQL)
	if err != nil {
		return 0, fmt.Errorf("preparing statement: %w", err)
	}
	defer stmt.Close()

	for i := range items {
		item := &items[i]
		_, err := stmt.ExecContext(ctx, item.ID, item.Source, item.SourceID,
			item.SourceURL, item.Author, item.AuthorMeta,
			item.Content, item.ContentRaw, item.ContentType,
			item.Title, item.ParentID, item.Tags, item.Metadata,
			item.CollectedAt, item.PublishedAt, item.Checksum,
		)
		if err != nil {
			return inserted, fmt.Errorf("saving item %s: %w", item.ID, err)
		}
		inserted++
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing transaction: %w", err)
	}
	return inserted, nil
}

const getItemSQL = `SELECT id, source, source_id, source_url, author, author_meta,
	content, content_raw, content_type, title, parent_id, tags, metadata,
	collected_at, published_at, checksum
FROM items WHERE id = ?`

// GetItem retrieves a single item by ID.
func (s *Store) GetItem(ctx context.Context, id string) (*schema.Item, error) {
	item := &schema.Item{}
	err := s.db.QueryRowContext(ctx, getItemSQL, id).Scan(
		&item.ID, &item.Source, &item.SourceID, &item.SourceURL,
		&item.Author, &item.AuthorMeta,
		&item.Content, &item.ContentRaw, &item.ContentType,
		&item.Title, &item.ParentID, &item.Tags, &item.Metadata,
		&item.CollectedAt, &item.PublishedAt, &item.Checksum,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("getting item %s: %w", id, err)
	}
	return item, nil
}

// ItemFilter controls what GetItems returns.
type ItemFilter struct {
	Source  string
	Limit   int
	Since   time.Time
	OrderBy string // "collected_at", "published_at"
}

// GetItems returns items matching the filter, ordered by most recent first.
func (s *Store) GetItems(ctx context.Context, f ItemFilter) ([]schema.Item, error) {
	query := `SELECT id, source, source_id, source_url, author, author_meta,
		content, content_raw, content_type, title, parent_id, tags, metadata,
		collected_at, published_at, checksum
		FROM items WHERE 1=1`
	var args []any

	if f.Source != "" {
		query += " AND source = ?"
		args = append(args, f.Source)
	}
	if !f.Since.IsZero() {
		query += " AND collected_at >= ?"
		args = append(args, schema.TimeToISO(f.Since))
	}

	orderCol := "collected_at"
	if f.OrderBy == "published_at" {
		orderCol = "published_at"
	}
	query += fmt.Sprintf(" ORDER BY %s DESC", orderCol)

	if f.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, f.Limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying items: %w", err)
	}
	defer rows.Close()

	var items []schema.Item
	for rows.Next() {
		var item schema.Item
		if err := rows.Scan(
			&item.ID, &item.Source, &item.SourceID, &item.SourceURL,
			&item.Author, &item.AuthorMeta,
			&item.Content, &item.ContentRaw, &item.ContentType,
			&item.Title, &item.ParentID, &item.Tags, &item.Metadata,
			&item.CollectedAt, &item.PublishedAt, &item.Checksum,
		); err != nil {
			return nil, fmt.Errorf("scanning item: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// CountItems returns total item count.
func (s *Store) CountItems(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM items").Scan(&count)
	return count, err
}

// SourceCount holds a source name and its item count.
type SourceCount struct {
	Source string
	Count  int
}

// CountItemsBySource returns item counts grouped by source.
func (s *Store) CountItemsBySource(ctx context.Context) ([]SourceCount, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT source, COUNT(*) FROM items GROUP BY source ORDER BY COUNT(*) DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var counts []SourceCount
	for rows.Next() {
		var sc SourceCount
		if err := rows.Scan(&sc.Source, &sc.Count); err != nil {
			return nil, err
		}
		counts = append(counts, sc)
	}
	return counts, rows.Err()
}

// --- Source CRUD ---

// SaveSource inserts a new collection source and returns its ID.
func (s *Store) SaveSource(ctx context.Context, src *schema.Source) (int, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO sources (source_type, config, enabled, collect_interval_minutes)
		 VALUES (?, ?, ?, ?)`,
		src.SourceType, src.Config, boolToInt(src.Enabled), src.CollectIntervalMinutes,
	)
	if err != nil {
		return 0, fmt.Errorf("saving source: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	src.ID = int(id)
	return int(id), nil
}

// ListSources returns all configured sources.
func (s *Store) ListSources(ctx context.Context) ([]schema.Source, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, source_type, config, enabled, last_collected, collect_interval_minutes
		 FROM sources ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sources []schema.Source
	for rows.Next() {
		var src schema.Source
		var enabled int
		var lastCollected sql.NullString
		if err := rows.Scan(&src.ID, &src.SourceType, &src.Config, &enabled,
			&lastCollected, &src.CollectIntervalMinutes); err != nil {
			return nil, err
		}
		src.Enabled = enabled != 0
		src.LastCollected = lastCollected.String
		sources = append(sources, src)
	}
	return sources, rows.Err()
}

// GetSource returns a single source by ID.
func (s *Store) GetSource(ctx context.Context, id int) (*schema.Source, error) {
	var src schema.Source
	var enabled int
	var lastCollected sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, source_type, config, enabled, last_collected, collect_interval_minutes
		 FROM sources WHERE id = ?`, id).Scan(
		&src.ID, &src.SourceType, &src.Config, &enabled,
		&lastCollected, &src.CollectIntervalMinutes,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	src.Enabled = enabled != 0
	src.LastCollected = lastCollected.String
	return &src, nil
}

// UpdateSourceEnabled sets the enabled flag on a source.
func (s *Store) UpdateSourceEnabled(ctx context.Context, id int, enabled bool) error {
	res, err := s.db.ExecContext(ctx,
		"UPDATE sources SET enabled = ? WHERE id = ?", boolToInt(enabled), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("source %d not found", id)
	}
	return nil
}

// UpdateSourceLastCollected records when a source was last collected.
func (s *Store) UpdateSourceLastCollected(ctx context.Context, id int, t time.Time) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE sources SET last_collected = ? WHERE id = ?",
		schema.TimeToISO(t), id)
	return err
}

// DeleteSource removes a source by ID.
func (s *Store) DeleteSource(ctx context.Context, id int) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM sources WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("source %d not found", id)
	}
	return nil
}

// EnabledSources returns only enabled sources.
func (s *Store) EnabledSources(ctx context.Context) ([]schema.Source, error) {
	all, err := s.ListSources(ctx)
	if err != nil {
		return nil, err
	}
	var enabled []schema.Source
	for _, src := range all {
		if src.Enabled {
			enabled = append(enabled, src)
		}
	}
	return enabled, nil
}

// ParseSourceConfig unmarshals a source's JSON config into the target.
func ParseSourceConfig(src *schema.Source, target any) error {
	return json.Unmarshal([]byte(src.Config), target)
}

// --- Analysis CRUD ---

const upsertAnalysisSQL = `
INSERT INTO analyses (item_id, pass_name, result, confidence, model_used, analyzed_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(item_id, pass_name) DO UPDATE SET
	result      = excluded.result,
	confidence  = excluded.confidence,
	model_used  = excluded.model_used,
	analyzed_at = excluded.analyzed_at
`

// SaveAnalysis inserts or updates an analysis result (upsert on item_id+pass_name).
func (s *Store) SaveAnalysis(ctx context.Context, a *schema.Analysis) error {
	_, err := s.db.ExecContext(ctx, upsertAnalysisSQL,
		a.ItemID, a.PassName, a.Result, a.Confidence, a.ModelUsed, a.AnalyzedAt,
	)
	if err != nil {
		return fmt.Errorf("saving analysis for item %s pass %s: %w", a.ItemID, a.PassName, err)
	}
	return nil
}

// GetAnalysis retrieves an analysis result for a specific item and pass.
func (s *Store) GetAnalysis(ctx context.Context, itemID, passName string) (*schema.Analysis, error) {
	var a schema.Analysis
	err := s.db.QueryRowContext(ctx,
		`SELECT id, item_id, pass_name, result, confidence, model_used, analyzed_at
		 FROM analyses WHERE item_id = ? AND pass_name = ?`, itemID, passName).Scan(
		&a.ID, &a.ItemID, &a.PassName, &a.Result, &a.Confidence, &a.ModelUsed, &a.AnalyzedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// UnanalyzedItems returns items that don't have a result for the given pass.
func (s *Store) UnanalyzedItems(ctx context.Context, passName string, source string, limit int) ([]schema.Item, error) {
	query := `SELECT i.id, i.source, i.source_id, i.source_url, i.author, i.author_meta,
		i.content, i.content_raw, i.content_type, i.title, i.parent_id, i.tags, i.metadata,
		i.collected_at, i.published_at, i.checksum
		FROM items i
		LEFT JOIN analyses a ON i.id = a.item_id AND a.pass_name = ?
		WHERE a.id IS NULL`
	args := []any{passName}

	if source != "" {
		query += " AND i.source = ?"
		args = append(args, source)
	}

	// Skip items with empty content
	query += " AND i.content IS NOT NULL AND i.content != ''"

	query += " ORDER BY i.collected_at DESC"

	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying unanalyzed items: %w", err)
	}
	defer rows.Close()

	var items []schema.Item
	for rows.Next() {
		var item schema.Item
		if err := rows.Scan(
			&item.ID, &item.Source, &item.SourceID, &item.SourceURL,
			&item.Author, &item.AuthorMeta,
			&item.Content, &item.ContentRaw, &item.ContentType,
			&item.Title, &item.ParentID, &item.Tags, &item.Metadata,
			&item.CollectedAt, &item.PublishedAt, &item.Checksum,
		); err != nil {
			return nil, fmt.Errorf("scanning item: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// CountAnalyses returns the count of analyses by pass name.
func (s *Store) CountAnalyses(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT pass_name, COUNT(*) FROM analyses GROUP BY pass_name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var name string
		var count int
		if err := rows.Scan(&name, &count); err != nil {
			return nil, err
		}
		counts[name] = count
	}
	return counts, rows.Err()
}

// --- Entity CRUD ---

// SaveEntity inserts or updates an entity (upsert on name+entity_type).
// Returns the entity ID.
func (s *Store) SaveEntity(ctx context.Context, e *schema.Entity) (int, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO entities (name, entity_type, aliases, first_seen, last_seen, mention_count)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(name, entity_type) DO UPDATE SET
			last_seen     = excluded.last_seen,
			mention_count = entities.mention_count + 1`,
		e.Name, e.EntityType, e.Aliases, e.FirstSeen, e.LastSeen, e.MentionCount,
	)
	if err != nil {
		return 0, fmt.Errorf("saving entity %q: %w", e.Name, err)
	}

	// For upserts we need to get the actual ID
	id, err := res.LastInsertId()
	if err != nil || id == 0 {
		// Was an update, look up the ID
		err = s.db.QueryRowContext(ctx,
			"SELECT id FROM entities WHERE name = ? AND entity_type = ?",
			e.Name, e.EntityType).Scan(&id)
		if err != nil {
			return 0, fmt.Errorf("looking up entity ID for %q: %w", e.Name, err)
		}
	}
	e.ID = int(id)
	return int(id), nil
}

// SaveEntityMention records that an entity was mentioned in an item.
func (s *Store) SaveEntityMention(ctx context.Context, m *schema.EntityMention) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO entity_mentions (entity_id, item_id, context, mentioned_at)
		 VALUES (?, ?, ?, ?)`,
		m.EntityID, m.ItemID, m.Context, m.MentionedAt,
	)
	return err
}

// EntityFilter controls what ListEntities returns.
type EntityFilter struct {
	EntityType string
	Name       string // substring match
	Limit      int
}

// ListEntities returns entities matching the filter, ordered by mention count.
func (s *Store) ListEntities(ctx context.Context, f EntityFilter) ([]schema.Entity, error) {
	query := `SELECT id, name, entity_type, aliases, first_seen, last_seen, mention_count
		FROM entities WHERE 1=1`
	var args []any

	if f.EntityType != "" {
		query += " AND entity_type = ?"
		args = append(args, f.EntityType)
	}
	if f.Name != "" {
		query += " AND name LIKE ?"
		args = append(args, "%"+f.Name+"%")
	}

	query += " ORDER BY mention_count DESC"

	if f.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, f.Limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entities []schema.Entity
	for rows.Next() {
		var e schema.Entity
		var aliases sql.NullString
		if err := rows.Scan(&e.ID, &e.Name, &e.EntityType, &aliases,
			&e.FirstSeen, &e.LastSeen, &e.MentionCount); err != nil {
			return nil, err
		}
		e.Aliases = aliases.String
		entities = append(entities, e)
	}
	return entities, rows.Err()
}

// GetEntityByName returns an entity by exact name and type.
func (s *Store) GetEntityByName(ctx context.Context, name, entityType string) (*schema.Entity, error) {
	var e schema.Entity
	var aliases sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, entity_type, aliases, first_seen, last_seen, mention_count
		 FROM entities WHERE name = ? AND entity_type = ?`, name, entityType).Scan(
		&e.ID, &e.Name, &e.EntityType, &aliases, &e.FirstSeen, &e.LastSeen, &e.MentionCount,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.Aliases = aliases.String
	return &e, nil
}

// GetEntityMentions returns the items where an entity was mentioned.
func (s *Store) GetEntityMentions(ctx context.Context, entityID int, limit int) ([]schema.EntityMention, error) {
	query := `SELECT entity_id, item_id, context, mentioned_at
		FROM entity_mentions WHERE entity_id = ?
		ORDER BY mentioned_at DESC`
	args := []any{entityID}

	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var mentions []schema.EntityMention
	for rows.Next() {
		var m schema.EntityMention
		var ctx sql.NullString
		if err := rows.Scan(&m.EntityID, &m.ItemID, &ctx, &m.MentionedAt); err != nil {
			return nil, err
		}
		m.Context = ctx.String
		mentions = append(mentions, m)
	}
	return mentions, rows.Err()
}

// CountEntities returns total entity count.
func (s *Store) CountEntities(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM entities").Scan(&count)
	return count, err
}

// SaveEntityRelation inserts or updates a relation between two entities.
func (s *Store) SaveEntityRelation(ctx context.Context, r *schema.EntityRelation) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO entity_relations (entity_a, entity_b, relation_type, strength, first_seen, last_seen, source_items)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(entity_a, entity_b, relation_type) DO UPDATE SET
			strength     = entity_relations.strength + 1,
			last_seen    = excluded.last_seen,
			source_items = excluded.source_items`,
		r.EntityA, r.EntityB, r.RelationType, r.Strength,
		r.FirstSeen, r.LastSeen, r.SourceItems,
	)
	return err
}

// ListEntityRelations returns all entity relations.
func (s *Store) ListEntityRelations(ctx context.Context) ([]schema.EntityRelation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT entity_a, entity_b, relation_type, strength, first_seen, last_seen, source_items
		 FROM entity_relations ORDER BY strength DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var relations []schema.EntityRelation
	for rows.Next() {
		var r schema.EntityRelation
		var sourceItems sql.NullString
		if err := rows.Scan(&r.EntityA, &r.EntityB, &r.RelationType,
			&r.Strength, &r.FirstSeen, &r.LastSeen, &sourceItems); err != nil {
			return nil, err
		}
		r.SourceItems = sourceItems.String
		relations = append(relations, r)
	}
	return relations, rows.Err()
}

// GetRelatedEntities returns entities related to the given entity.
func (s *Store) GetRelatedEntities(ctx context.Context, entityID int) ([]schema.Entity, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT e.id, e.name, e.entity_type, e.aliases, e.first_seen, e.last_seen, e.mention_count
		 FROM entities e
		 INNER JOIN entity_relations r ON (r.entity_a = e.id OR r.entity_b = e.id)
		 WHERE (r.entity_a = ? OR r.entity_b = ?) AND e.id != ?
		 ORDER BY e.mention_count DESC`,
		entityID, entityID, entityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entities []schema.Entity
	for rows.Next() {
		var e schema.Entity
		var aliases sql.NullString
		if err := rows.Scan(&e.ID, &e.Name, &e.EntityType, &aliases,
			&e.FirstSeen, &e.LastSeen, &e.MentionCount); err != nil {
			return nil, err
		}
		e.Aliases = aliases.String
		entities = append(entities, e)
	}
	return entities, rows.Err()
}

// --- Pattern CRUD ---

// PatternFilter controls what ListPatterns returns.
type PatternFilter struct {
	PatternType string
	Status      string
	Limit       int
}

// SavePattern inserts a new pattern.
func (s *Store) SavePattern(ctx context.Context, p *schema.Pattern) error {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO patterns (pattern_type, description, evidence, confidence, first_seen, last_seen, occurrences, status)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.PatternType, p.Description, p.Evidence, p.Confidence,
		p.FirstSeen, p.LastSeen, p.Occurrences, p.Status,
	)
	if err != nil {
		return fmt.Errorf("saving pattern: %w", err)
	}
	id, _ := res.LastInsertId()
	p.ID = int(id)
	return nil
}

// ListPatterns returns patterns matching the filter.
func (s *Store) ListPatterns(ctx context.Context, f PatternFilter) ([]schema.Pattern, error) {
	query := `SELECT id, pattern_type, description, evidence, confidence, first_seen, last_seen, occurrences, status
		FROM patterns WHERE 1=1`
	var args []any

	if f.PatternType != "" {
		query += " AND pattern_type = ?"
		args = append(args, f.PatternType)
	}
	if f.Status != "" {
		query += " AND status = ?"
		args = append(args, f.Status)
	}

	query += " ORDER BY confidence DESC, last_seen DESC"

	if f.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, f.Limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var patterns []schema.Pattern
	for rows.Next() {
		var p schema.Pattern
		if err := rows.Scan(&p.ID, &p.PatternType, &p.Description, &p.Evidence,
			&p.Confidence, &p.FirstSeen, &p.LastSeen, &p.Occurrences, &p.Status); err != nil {
			return nil, err
		}
		patterns = append(patterns, p)
	}
	return patterns, rows.Err()
}

// GetPattern returns a single pattern by ID.
func (s *Store) GetPattern(ctx context.Context, id int) (*schema.Pattern, error) {
	var p schema.Pattern
	err := s.db.QueryRowContext(ctx,
		`SELECT id, pattern_type, description, evidence, confidence, first_seen, last_seen, occurrences, status
		 FROM patterns WHERE id = ?`, id).Scan(
		&p.ID, &p.PatternType, &p.Description, &p.Evidence,
		&p.Confidence, &p.FirstSeen, &p.LastSeen, &p.Occurrences, &p.Status,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// UpdatePatternConfidence updates a pattern's confidence score.
func (s *Store) UpdatePatternConfidence(ctx context.Context, id int, confidence float64) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE patterns SET confidence = ? WHERE id = ?", confidence, id)
	return err
}

// UpdatePatternStatus updates a pattern's status.
func (s *Store) UpdatePatternStatus(ctx context.Context, id int, status string) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE patterns SET status = ? WHERE id = ?", status, id)
	return err
}

// CountPatterns returns the count of active patterns.
func (s *Store) CountPatterns(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM patterns WHERE status = 'active'").Scan(&count)
	return count, err
}

// ItemsWithTopicMatch returns items whose topic analysis contains the given topic.
// Uses a LIKE query on the analysis result JSON.
func (s *Store) ItemsWithTopicMatch(ctx context.Context, topic string) ([]schema.Item, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id, i.source, i.source_id, i.source_url, i.author, i.author_meta,
			i.content, i.content_raw, i.content_type, i.title, i.parent_id, i.tags, i.metadata,
			i.collected_at, i.published_at, i.checksum
		 FROM items i
		 INNER JOIN analyses a ON i.id = a.item_id
		 WHERE a.pass_name = 'topics' AND a.result LIKE ?`,
		"%"+topic+"%",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []schema.Item
	for rows.Next() {
		var item schema.Item
		if err := rows.Scan(
			&item.ID, &item.Source, &item.SourceID, &item.SourceURL,
			&item.Author, &item.AuthorMeta,
			&item.Content, &item.ContentRaw, &item.ContentType,
			&item.Title, &item.ParentID, &item.Tags, &item.Metadata,
			&item.CollectedAt, &item.PublishedAt, &item.Checksum,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// --- Archive helpers ---

// UpdateItemMetadata updates only the metadata JSON field for an item.
func (s *Store) UpdateItemMetadata(ctx context.Context, itemID string, metadata string) error {
	res, err := s.db.ExecContext(ctx,
		"UPDATE items SET metadata = ? WHERE id = ?", metadata, itemID)
	if err != nil {
		return fmt.Errorf("updating metadata for item %s: %w", itemID, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("item %s not found", itemID)
	}
	return nil
}

// UnarchivedItems returns items that have a source_url but no archive_path in metadata.
func (s *Store) UnarchivedItems(ctx context.Context, source string, limit int) ([]schema.Item, error) {
	query := `SELECT id, source, source_id, source_url, author, author_meta,
		content, content_raw, content_type, title, parent_id, tags, metadata,
		collected_at, published_at, checksum
		FROM items
		WHERE source_url IS NOT NULL AND source_url != ''
		AND (metadata IS NULL OR metadata NOT LIKE '%"archive_path"%')`
	var args []any

	if source != "" {
		query += " AND source = ?"
		args = append(args, source)
	}

	query += " ORDER BY collected_at DESC"

	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying unarchived items: %w", err)
	}
	defer rows.Close()

	var items []schema.Item
	for rows.Next() {
		var item schema.Item
		if err := rows.Scan(
			&item.ID, &item.Source, &item.SourceID, &item.SourceURL,
			&item.Author, &item.AuthorMeta,
			&item.Content, &item.ContentRaw, &item.ContentType,
			&item.Title, &item.ParentID, &item.Tags, &item.Metadata,
			&item.CollectedAt, &item.PublishedAt, &item.Checksum,
		); err != nil {
			return nil, fmt.Errorf("scanning item: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ArchivedItemCount returns the number of items that have archive_path in metadata.
func (s *Store) ArchivedItemCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM items WHERE metadata LIKE '%"archive_path"%'`).Scan(&count)
	return count, err
}

// WaybackItemCount returns the number of items that have wayback_url in metadata.
func (s *Store) WaybackItemCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM items WHERE metadata LIKE '%"wayback_url"%'`).Scan(&count)
	return count, err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
