# CLAUDE.md — Osmotic OSINT Toolkit

## Project Identity

**Osmotic** is a local-first, privacy-focused OSINT (Open Source Intelligence) toolkit for independent investigative journalism. It collects, normalizes, analyzes, and publishes information from diverse sources — social platforms, RSS feeds, document dumps — using local LLM processing and SQLite storage.

This is not a surveillance tool. It is a tool for understanding public information flows, detecting coordinated inauthentic behavior, and making findings accessible. It aligns with the principles of [permacomputing](https://permacomputing.net/) and the [Critical Engineering Manifesto](https://criticalengineering.org/).

**Philosophical commitments:**
- Local-first: all processing happens on your machine. No cloud APIs, no telemetry.
- Pull-based: you decide when to look. No feeds, no notifications, no engagement hooks.
- Durable: outputs are static HTML, plain SQLite, flat files. No runtime dependencies to rot.
- Minimal: small binaries, few dependencies, runs on modest hardware.
- Transparent: open source, clear methodology, reproducible analysis.

## Architecture Overview

Three tools, clear boundaries, shared data:

```
 COLLECTION                      ANALYSIS & PUBLISHING           DETECTION
 ──────────                      ─────────────────────           ─────────

 Platform Adapters               OSMOTIC                         DOGGOWOOF
 reddit hn x yt rss              ├─ SQLite data lake             ├─ reads osmotic DB (read-only)
       │                         ├─ multi-pass LLM pipeline      ├─ temporal clustering
       ▼                         ├─ entity extraction            ├─ stylometry / fingerprinting
 Document Ingest                 ├─ pattern accumulation         ├─ coordination detection
 pdf→md  ocr  csv  json          ├─ cross-source correlation     ├─ anomaly scoring
       │                         ├─ CLI interface                └─ alerts (desktop/webhook)
       ▼                         ├─ static site publisher
 ──► QRY Item schema ──────────► │  SQLite  │ ◄──── DoggoWoof reads
                                 └─ dataset export
```

**Osmotic** owns the entire data lifecycle: intake, normalization, storage, analysis, publishing, export. It is the single source of truth.

**DoggoWoof** is a read-only consumer of osmotic's SQLite database. It runs detection heuristics (bot detection, coordination analysis, anomaly scoring) and alerts when patterns emerge. It never writes to osmotic's data — it maintains its own alert database. DoggoWoof is a separate repo (github.com/QRY91/doggowoof) and a separate binary.

**Examinator** (github.com/QRY91/examinator) is not part of this toolkit directly, but its patterns are harvested: the PDF→markdown pipeline, the Ollama prompt templates, the multi-pass refinement approach, the batch processing, and the structured export. These patterns are reimplemented in Go within osmotic.

## Tech Stack

| Component | Choice | Rationale |
|-----------|--------|-----------|
| Language | **Go** | Single static binary, zero runtime deps, excellent concurrency, cross-compiles cleanly. Permacomputing-aligned. |
| Database | **SQLite** (via `modernc.org/sqlite`) | Pure Go driver, no CGO, file-based, WAL mode for concurrent reads. The database IS the integration layer between tools. |
| LLM | **Ollama** (HTTP API) | Local inference, no cloud. Go talks to it via simple HTTP POST to `localhost:11434`. Models: Mistral 7B, Phi-3, or whatever fits the hardware. |
| PDF processing | **External tools** (`pdftotext`, `tesseract`) | Called via `os/exec`. Optional dependency — only needed for document ingestion, not for day-to-day operation. |
| Static site output | **Go `html/template`** | No JS framework. Embed Leaflet.js and minimal CSS as static assets. Output is a folder of HTML files. |
| Config | **TOML** (via `github.com/BurntSushi/toml`) | Human-readable, well-supported in Go. Single config file at `~/.config/osmotic/config.toml`. |

### Dependencies Policy

Core osmotic binary must build with `go build` and have ZERO non-Go dependencies at runtime. External tools (pdftotext, tesseract, exiftool) are optional and only invoked for specific subcommands. If a tool is missing, the relevant command fails gracefully with a message explaining what to install.

## Directory Structure

```
osmotic/
├── CLAUDE.md                  # this file
├── go.mod
├── go.sum
├── cmd/
│   └── osmotic/
│       └── main.go            # CLI entrypoint
├── pkg/
│   ├── schema/                # shared QRY Item types + SQLite migrations
│   │   ├── item.go
│   │   ├── analysis.go
│   │   └── migrations.go
│   ├── collector/             # collector interface + implementations
│   │   ├── collector.go       # interface definition
│   │   ├── rss.go
│   │   ├── reddit.go
│   │   ├── hn.go
│   │   ├── document.go        # local file ingestion (PDF, CSV, JSON, text)
│   │   └── web.go             # generic URL fetcher/archiver
│   ├── analysis/              # LLM analysis pipeline
│   │   ├── pipeline.go        # multi-pass orchestration
│   │   ├── entities.go        # entity extraction (people, orgs, places)
│   │   ├── topics.go          # topic/narrative classification
│   │   ├── correlation.go     # cross-source correlation (fusion pattern)
│   │   └── confidence.go      # scoring and accumulation
│   ├── ollama/                # Ollama HTTP client
│   │   └── client.go          # prompt → structured response
│   ├── publish/               # static site generation
│   │   ├── site.go            # HTML generation from SQLite data
│   │   └── templates/         # html/template files + static assets
│   ├── export/                # dataset export
│   │   └── export.go          # CSV, JSON, SQLite, Gephi formats
│   └── store/                 # SQLite operations
│       └── store.go           # CRUD, queries, migrations
├── internal/
│   └── cli/                   # CLI command implementations
│       ├── ingest.go
│       ├── status.go
│       ├── entities.go
│       ├── deep.go
│       ├── publish.go
│       ├── export.go
│       └── collect.go         # scheduled/one-shot collection
└── templates/                 # static site templates
    ├── index.html
    ├── entity.html
    ├── timeline.html
    └── static/
        ├── leaflet.js         # vendored, no CDN
        ├── leaflet.css
        └── style.css          # minimal custom CSS
```

## Shared Schema: The QRY Item

Everything flows through this schema. Every piece of content from any platform gets normalized into one shape. This is the contract between osmotic and doggowoof.

### SQLite DDL

```sql
-- Core content table
CREATE TABLE IF NOT EXISTS items (
    id            TEXT PRIMARY KEY,   -- deterministic: sha256(source + source_id)
    source        TEXT NOT NULL,      -- "reddit", "hn", "x", "youtube", "rss", "document", "web"
    source_id     TEXT NOT NULL,      -- platform-specific identifier
    source_url    TEXT,               -- permalink to original
    author        TEXT,               -- username/handle
    author_meta   TEXT,               -- JSON: platform-specific (account_age, karma, followers, etc.)
    content       TEXT,               -- normalized plain text body
    content_raw   TEXT,               -- original markup/format
    content_type  TEXT NOT NULL,      -- "post", "comment", "article", "video_transcript", "document", "page"
    title         TEXT,               -- if applicable
    parent_id     TEXT,               -- for threaded content (references items.id)
    tags          TEXT,               -- JSON array: subreddit, channel, hashtags, categories
    metadata      TEXT,               -- JSON: anything platform-specific that doesn't fit above
    collected_at  TEXT NOT NULL,      -- ISO 8601: when we grabbed it
    published_at  TEXT,               -- ISO 8601: when originally posted
    checksum      TEXT NOT NULL,      -- sha256 of content, for dedup and change detection

    UNIQUE(source, source_id)
);

CREATE INDEX idx_items_source ON items(source);
CREATE INDEX idx_items_author ON items(author);
CREATE INDEX idx_items_published ON items(published_at);
CREATE INDEX idx_items_collected ON items(collected_at);
CREATE INDEX idx_items_content_type ON items(content_type);
CREATE INDEX idx_items_checksum ON items(checksum);

-- Analysis results (one row per analysis pass per item)
CREATE TABLE IF NOT EXISTS analyses (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id       TEXT NOT NULL REFERENCES items(id),
    pass_name     TEXT NOT NULL,      -- "entities", "topics", "narrative", "bot_score"
    result        TEXT NOT NULL,      -- JSON: structured output from LLM
    confidence    REAL,               -- 0.0-1.0
    model_used    TEXT,               -- e.g. "mistral:7b"
    analyzed_at   TEXT NOT NULL,      -- ISO 8601

    UNIQUE(item_id, pass_name)        -- one result per pass per item (latest wins)
);

CREATE INDEX idx_analyses_item ON analyses(item_id);
CREATE INDEX idx_analyses_pass ON analyses(pass_name);

-- Extracted entities (denormalized from analysis results for fast querying)
CREATE TABLE IF NOT EXISTS entities (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT NOT NULL,      -- canonical name
    entity_type   TEXT NOT NULL,      -- "person", "organization", "location", "date", "event"
    aliases       TEXT,               -- JSON array of alternate names/spellings
    first_seen    TEXT NOT NULL,      -- ISO 8601
    last_seen     TEXT NOT NULL,      -- ISO 8601
    mention_count INTEGER DEFAULT 1,

    UNIQUE(name, entity_type)
);

CREATE INDEX idx_entities_type ON entities(entity_type);
CREATE INDEX idx_entities_name ON entities(name);

-- Entity-item junction (which entities appear in which items)
CREATE TABLE IF NOT EXISTS entity_mentions (
    entity_id     INTEGER NOT NULL REFERENCES entities(id),
    item_id       TEXT NOT NULL REFERENCES items(id),
    context       TEXT,               -- surrounding text snippet
    mentioned_at  TEXT NOT NULL,      -- ISO 8601

    PRIMARY KEY(entity_id, item_id)
);

-- Entity-entity relationships
CREATE TABLE IF NOT EXISTS entity_relations (
    entity_a      INTEGER NOT NULL REFERENCES entities(id),
    entity_b      INTEGER NOT NULL REFERENCES entities(id),
    relation_type TEXT NOT NULL,      -- "mentioned_together", "replied_to", "associated_with"
    strength      INTEGER DEFAULT 1,  -- co-occurrence count
    first_seen    TEXT NOT NULL,
    last_seen     TEXT NOT NULL,
    source_items  TEXT,               -- JSON array of item IDs where this relation was observed

    PRIMARY KEY(entity_a, entity_b, relation_type)
);

-- Pattern accumulation (osmotic's core feature: multi-day pattern tracking)
CREATE TABLE IF NOT EXISTS patterns (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    pattern_type  TEXT NOT NULL,      -- "topic_trend", "narrative_shift", "coordinated_burst", "entity_surge"
    description   TEXT NOT NULL,      -- human-readable summary
    evidence      TEXT NOT NULL,      -- JSON: array of item IDs and analysis references
    confidence    REAL NOT NULL,      -- 0.0-1.0
    first_seen    TEXT NOT NULL,
    last_seen     TEXT NOT NULL,
    occurrences   INTEGER DEFAULT 1,
    status        TEXT DEFAULT 'active'  -- "active", "resolved", "archived"
);

CREATE INDEX idx_patterns_type ON patterns(pattern_type);
CREATE INDEX idx_patterns_status ON patterns(status);

-- Collection config (what sources to monitor)
CREATE TABLE IF NOT EXISTS sources (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    source_type   TEXT NOT NULL,      -- "reddit", "hn", "rss", etc.
    config        TEXT NOT NULL,      -- JSON: source-specific config (subreddit name, RSS URL, etc.)
    enabled       INTEGER DEFAULT 1,
    last_collected TEXT,              -- ISO 8601
    collect_interval_minutes INTEGER DEFAULT 60
);
```

### JSON Structures

**author_meta** (Reddit example):
```json
{
  "account_age_days": 45,
  "karma": 1203,
  "is_verified": false,
  "created_utc": "2024-12-15T00:00:00Z"
}
```

**author_meta** (HN example):
```json
{
  "karma": 8432,
  "created": "2019-03-15T00:00:00Z",
  "about": "..."
}
```

**tags** (Reddit example):
```json
["r/politics", "discussion"]
```

**Entity extraction result** (analysis.result for pass_name="entities"):
```json
{
  "entities": [
    {"name": "Jane Smith", "type": "person", "context": "...mentioned in connection with..."},
    {"name": "Acme Corp", "type": "organization", "context": "...subsidiary of..."},
    {"name": "Brussels", "type": "location", "context": "...meeting held in..."}
  ]
}
```

**Topic classification result** (analysis.result for pass_name="topics"):
```json
{
  "topics": ["financial_regulation", "lobbying"],
  "narrative_frame": "corruption_exposure",
  "sentiment": -0.3
}
```

## Collector Interface

```go
// pkg/collector/collector.go

package collector

import "github.com/QRY91/osmotic/pkg/schema"

// CollectorConfig holds source-specific configuration.
// Each implementation interprets the fields it needs.
type CollectorConfig struct {
    // Common
    MaxItems    int
    Since       time.Time // only collect items newer than this

    // Source-specific (parsed from sources.config JSON)
    Params      map[string]string
}

// Collector defines how a platform adapter works.
type Collector interface {
    // Name returns the source identifier (e.g. "reddit", "hn", "rss")
    Name() string

    // Collect fetches items from the source and returns normalized Items.
    // It should handle its own rate limiting and pagination.
    Collect(ctx context.Context, config CollectorConfig) ([]schema.Item, error)

    // Validate checks whether the config is valid for this collector.
    Validate(config CollectorConfig) error
}
```

### Collector Implementations

**RSS** (`pkg/collector/rss.go`):
- Params: `url` (feed URL)
- Uses `gofeed` library to parse RSS/Atom
- Maps feed entries to Items with source="rss"
- This is the existing osmotic RSS functionality, refactored to the collector interface

**Reddit** (`pkg/collector/reddit.go`):
- Params: `subreddit`, `sort` (hot/new/rising), `auth` (optional OAuth token)
- Primary method: HTTP GET to `https://reddit.com/r/{subreddit}/{sort}.json`
- Falls back to RSS (`https://reddit.com/r/{subreddit}.rss`) if rate-limited
- Extracts author metadata: account age, karma, post history summary
- Rate limiting: respect Reddit's 100 requests/minute for authenticated, much less for unauthenticated
- Handles pagination via `after` parameter

**Hacker News** (`pkg/collector/hn.go`):
- Params: `type` (topstories/newstories/beststories), `include_comments` (bool)
- Uses Firebase API: `https://hacker-news.firebaseio.com/v0/`
- Free, no auth, no rate limit concerns at reasonable volumes
- If include_comments: fetches comment tree, each comment becomes a separate Item with parent_id linking

**Document** (`pkg/collector/document.go`):
- Params: `path` (file or directory), `recursive` (bool)
- Handles: .pdf (via pdftotext/tesseract), .md, .txt, .csv, .json, .html
- For PDFs: shells out to `pdftotext` first, falls back to `tesseract` for scanned docs
- For directories: walks tree, processes each file, respects .gitignore-style excludes
- Each file becomes one Item with source="document", source_id=filepath hash

**Web** (`pkg/collector/web.go`):
- Params: `url`, `selector` (optional CSS selector for content extraction)
- Fetches URL, extracts text content, stores raw HTML
- Optional: schedule periodic snapshots for change detection (diff against previous checksum)
- Useful for monitoring specific pages (government sites, corporate disclosures, etc.)

## Analysis Pipeline

Adapted from examinator's multi-pass pattern. Each pass is independent and writes to the analyses table.

```go
// pkg/analysis/pipeline.go

package analysis

// Pass defines a single analysis step.
type Pass interface {
    Name() string
    Analyze(ctx context.Context, item schema.Item, ollama *ollama.Client) (*schema.Analysis, error)
}

// Pipeline orchestrates multi-pass analysis.
type Pipeline struct {
    passes []Pass
    store  *store.Store
    ollama *ollama.Client
}

// Run executes all passes on an item sequentially.
// Each pass can access previous pass results via the store.
func (p *Pipeline) Run(ctx context.Context, item schema.Item) error {
    for _, pass := range p.passes {
        result, err := pass.Analyze(ctx, item, p.ollama)
        if err != nil {
            log.Printf("pass %s failed for item %s: %v", pass.Name(), item.ID, err)
            continue // don't block subsequent passes
        }
        p.store.SaveAnalysis(result)
    }
    return nil
}
```

### Analysis Passes

**Pass 1: Entity Extraction** (`pkg/analysis/entities.go`)
- Prompt pattern (adapted from examinator's generate.py):
  ```
  Extract all named entities from the following text.
  Return JSON only, no preamble.
  Categories: person, organization, location, date, event.
  For each entity, include: name, type, and a brief context snippet.

  Text:
  {content}
  ```
- Writes extracted entities to both `analyses` table and denormalized `entities` + `entity_mentions` tables
- Updates `entity_relations` when multiple entities co-occur in the same item

**Pass 2: Topic & Narrative Classification** (`pkg/analysis/topics.go`)
- Classifies content into topics and identifies narrative framing
- Prompt:
  ```
  Classify the following text.
  Return JSON only, no preamble.
  Fields:
  - topics: array of topic labels (use short, consistent labels)
  - narrative_frame: how the topic is framed (e.g. "security_threat", "rights_issue", "corruption_exposure")
  - sentiment: float from -1.0 (very negative) to 1.0 (very positive)

  Text:
  {content}
  ```

**Pass 3: Cross-Source Correlation** (`pkg/analysis/correlation.go`)
- This is the `fusion` pattern from examinator
- After passes 1-2 complete, looks for entities/topics that appear across multiple sources
- Updates `entity_relations` strength scores
- Creates/updates entries in `patterns` table when correlations exceed confidence threshold
- This pass queries the database rather than calling the LLM (or uses LLM only for summarization)

**Pass 4: Confidence & Accumulation** (`pkg/analysis/confidence.go`)
- Osmotic's core value-add: tracks patterns over time
- Scores patterns by: source diversity (same story from different sources = higher confidence), persistence (pattern that continues across multiple days), corroboration (entity mentioned by multiple independent authors)
- Decays confidence for patterns that stop appearing
- This is primarily SQL queries + arithmetic, minimal LLM usage

### Ollama Client

```go
// pkg/ollama/client.go

package ollama

// Client talks to a local Ollama instance.
type Client struct {
    BaseURL string // default: http://localhost:11434
    Model   string // default: mistral:7b
}

// Generate sends a prompt and returns the response text.
// Handles the /api/generate endpoint.
func (c *Client) Generate(ctx context.Context, prompt string) (string, error) { ... }

// GenerateJSON sends a prompt expecting JSON back.
// Strips markdown fences, validates JSON, returns parsed.
func (c *Client) GenerateJSON(ctx context.Context, prompt string, target interface{}) error { ... }
```

Key implementation detail: the `GenerateJSON` method should strip ```json fences before parsing (examinator handles this), retry once on invalid JSON with a "please return valid JSON only" follow-up, and return a clear error if parsing still fails.

## CLI Commands

All commands live under the `osmotic` binary. Short aliases encouraged.

### `osmotic collect`
Run collection from configured sources.
```
osmotic collect                    # collect from all enabled sources
osmotic collect --source=reddit    # collect from reddit sources only
osmotic collect --once             # one-shot (default is scheduled loop)
```

### `osmotic ingest`
Ingest local files or URLs into the data lake.
```
osmotic ingest --file=document.pdf
osmotic ingest --file=corpus/      # directory of files
osmotic ingest --url=https://example.com/page
osmotic ingest --url=https://example.com/page --watch --interval=6h
```

### `osmotic analyze`
Run analysis pipeline on items that haven't been analyzed yet.
```
osmotic analyze                    # analyze all unanalyzed items
osmotic analyze --pass=entities    # run only entity extraction
osmotic analyze --source=reddit    # analyze only reddit items
osmotic analyze --reanalyze        # re-run analysis on all items
```

### `osmotic status`
Quick briefing — osmotic's signature feature. Adapted from the peekaboo pattern.
```
osmotic status                     # 30-second world state briefing
osmotic status --source=reddit     # reddit-specific patterns
osmotic status --days=7            # patterns from last 7 days
osmotic status --secret-agent      # self-destructing briefing (terminal clears after 30s)
```

### `osmotic entities`
Query the knowledge graph.
```
osmotic entities                           # list top entities by mention count
osmotic entities --name="Person X"         # everything known about Person X
osmotic entities --type=organization       # all organizations
osmotic entities --related="Person X"      # entities connected to Person X
osmotic entities --graph                   # output relationship graph (DOT format)
```

### `osmotic deep`
Focused analysis on a specific topic. Uses LLM to synthesize across sources.
```
osmotic deep --topic="financial regulation"
osmotic deep --entity="Person X" --days=30
osmotic deep --pattern=42                  # deep dive on a specific detected pattern
```

### `osmotic publish`
Generate a static HTML site from the data lake.
```
osmotic publish --output=./site            # full site
osmotic publish --topic="investigation-x"  # scoped to a topic
osmotic publish --entities                 # entity-focused site with relationship maps
osmotic publish --timeline                 # chronological view
```
Output: a folder of static HTML files with vendored Leaflet.js and minimal CSS. No build step, no npm, no runtime dependencies. Copy to any web server or IPFS.

### `osmotic export`
Export data for sharing or external analysis.
```
osmotic export --format=csv --output=data.csv
osmotic export --format=json --output=data.json
osmotic export --format=sqlite --output=dataset.sqlite    # self-contained DB copy
osmotic export --format=gephi --output=network.gexf       # for network visualization
```

### `osmotic sources`
Manage monitored sources.
```
osmotic sources list
osmotic sources add --type=reddit --subreddit=politics
osmotic sources add --type=rss --url=https://example.com/feed.xml
osmotic sources add --type=hn --stories=topstories
osmotic sources disable 3
osmotic sources enable 3
```

## DoggoWoof Integration

DoggoWoof reads osmotic's SQLite database in read-only mode. It has its own config pointing to osmotic's DB path.

### New DoggoWoof Commands (Phase 2)

```
doggo sniff --source=reddit         # run all detection heuristics on reddit items
doggo sniff --detect=coordination   # specific heuristic
doggo sniff --detect=bots           # bot behavior detection
doggo sniff --watch                 # continuous monitoring mode
```

### Detection Heuristics (implemented in DoggoWoof, not osmotic)

**Temporal clustering**: Accounts posting within statistically improbable time windows. Flag when N+ accounts post on the same topic within M minutes.

**Stylometry / linguistic fingerprinting**: LLM-assisted analysis of writing patterns across accounts. Detect template-based content, repeated phrasing, similar vocabulary distributions.

**Account behavior profiling**: Cluster accounts by: age, karma trajectory, subreddit diversity, posting frequency, time-of-day patterns. Flag clusters with suspiciously uniform profiles.

**Coordination scoring**: Combine temporal, linguistic, and behavioral signals into a single coordination score per account cluster. Alert above configurable threshold.

DoggoWoof writes its findings to its own `alerts.sqlite` database, NOT to osmotic's database. This keeps the concerns cleanly separated.

## Configuration

Single config file at `~/.config/osmotic/config.toml`:

```toml
[database]
path = "~/.local/share/osmotic/osmotic.sqlite"

[ollama]
base_url = "http://localhost:11434"
model = "mistral:7b"
# model_fast = "phi3:mini"     # optional: cheaper model for pass 1
# model_deep = "mistral:7b"    # optional: better model for pass 3+

[collect]
default_interval_minutes = 60

[publish]
output_dir = "./site"
site_title = "Osmotic Archive"
# leaflet_tiles = "https://tile.openstreetmap.org/{z}/{x}/{y}.png"

# Optional: proxy all collection through Tor
# [proxy]
# socks5 = "127.0.0.1:9050"

# Optional: data hygiene
# [hygiene]
# strip_exif = true             # strip metadata from images before publishing
# strip_author_from_export = false
```

DoggoWoof config at `~/.config/doggowoof/config.toml`:
```toml
[osmotic]
database_path = "~/.local/share/osmotic/osmotic.sqlite"   # read-only

[alerts]
database_path = "~/.local/share/doggowoof/alerts.sqlite"

[thresholds]
coordination_score = 0.7
temporal_cluster_window_minutes = 5
temporal_cluster_min_accounts = 3
```

## Implementation Phases

### Phase 1: Foundation ✓
**Goal**: osmotic can ingest, store, and query items from RSS and HN.

- [x] Initialize Go module, directory structure
- [x] Implement `pkg/schema/` types and SQLite migrations
- [x] Implement `pkg/store/` CRUD operations
- [x] Implement `pkg/collector/collector.go` interface
- [x] Implement `pkg/collector/rss.go` (port from existing osmotic)
- [x] Implement `pkg/collector/hn.go` (simplest API, good validation)
- [x] Implement CLI: `osmotic sources`, `osmotic collect`, `osmotic status` (basic item count/summary)
- [x] Config file loading

### Phase 2: Reddit + Analysis ✓
**Goal**: Reddit collection works, LLM analysis pipeline produces entity extractions and topic classifications.

- [x] Implement `pkg/collector/reddit.go`
- [x] Implement `pkg/ollama/client.go`
- [x] Implement `pkg/analysis/pipeline.go` orchestration
- [x] Implement `pkg/analysis/entities.go` (pass 1)
- [x] Implement `pkg/analysis/topics.go` (pass 2)
- [x] Implement CLI: `osmotic analyze`, `osmotic entities`, `osmotic status` (now with pattern summaries)

### Phase 3: Document Ingestion + Correlation ✓
**Goal**: Can ingest PDF/document corpora. Cross-source correlation works.

- [x] Implement `pkg/collector/document.go` (PDF→text, CSV, JSON, plaintext)
- [x] Implement `pkg/analysis/correlation.go` (pass 3: fusion pattern)
- [x] Implement `pkg/analysis/confidence.go` (pass 4: accumulation)
- [x] Implement CLI: `osmotic ingest`, `osmotic deep`

### Phase 4: Publishing + Export ✓
**Goal**: Can generate a static site and export datasets.

- [x] Implement `pkg/publish/site.go` + HTML templates
- [x] Implement `pkg/export/export.go` (CSV, JSON, SQLite, GEXF)
- [x] Implement CLI: `osmotic publish`, `osmotic export`
- [ ] Vendor Leaflet.js + OpenStreetMap tiles config

### Phase 5: DoggoWoof OSINT Extensions
**Goal**: DoggoWoof can read osmotic's database and run detection heuristics.

- [ ] Add osmotic DB reader to DoggoWoof
- [ ] Implement temporal clustering heuristic
- [ ] Implement account behavior profiling
- [ ] Implement coordination scoring
- [ ] Implement `doggo sniff` commands
- [ ] Optional: LLM-based stylometry via shared Ollama instance

### Phase 6: Hardening (partial) ✓
**Goal**: Operational security, additional collectors, polish.

- [x] SOCKS5 proxy support for all collectors
- [ ] EXIF stripping in publish pipeline
- [x] Web collector (`pkg/collector/web.go`) with change detection
- [ ] X/Twitter collector (evaluate feasibility at time of implementation)
- [ ] YouTube collector (Data API v3 + transcript extraction)
- [x] `osmotic status --secret-agent` (self-destructing terminal output)

## Patterns Harvested from Examinator

These are the specific examinator approaches to reimplement in Go:

| Examinator file | Pattern | Osmotic equivalent |
|-----------------|---------|-------------------|
| `ingest.py` | PDF → structured extraction via LLM | `pkg/collector/document.go` + `pkg/analysis/entities.go` |
| `generate.py` | Ollama prompt → structured JSON output | `pkg/ollama/client.go` GenerateJSON method |
| `refine.py` | Multi-pass LLM refinement | `pkg/analysis/pipeline.go` sequential passes |
| `fusion/` | Cross-source correlation | `pkg/analysis/correlation.go` |
| `convert.py` | Format normalization | `pkg/collector/` adapters normalizing to QRY Item |
| `peekaboo.py` | Quick summary/preview | `osmotic status` command |
| `batch_generate.sh` | Bulk processing with progress | `osmotic analyze` with progress bar |
| `wiki-export.py` | Structured HTML/wiki export | `pkg/publish/site.go` |
| `setup-for-sharing.py` | Package data for distribution | `osmotic export` command |

### Key Examinator LLM Interaction Patterns to Preserve

1. **System prompt sets the format contract**: "Return JSON only, no preamble, no markdown fences." This is critical for reliable parsing.
2. **Content chunking**: Large documents get split into chunks before LLM processing. Each chunk analyzed independently, results merged.
3. **Graceful degradation**: If LLM returns unparseable output, retry once with explicit correction prompt. If still fails, store raw text result with confidence=0.
4. **Batch progress tracking**: When processing many items, show progress (items processed / total, estimated time remaining).

## Code Style and Conventions

- Standard Go formatting (`gofmt`)
- Errors are returned, not panicked. Use `fmt.Errorf("context: %w", err)` for wrapping.
- Context (`context.Context`) threaded through all I/O operations
- SQL queries as constants, not string concatenation. Use `?` placeholders.
- JSON stored in SQLite TEXT columns, marshaled/unmarshaled via Go structs
- All timestamps are ISO 8601 / RFC 3339 in UTC
- IDs are deterministic: `sha256(source + ":" + source_id)` truncated to 16 hex chars
- Log via `log/slog` structured logger
- No global state. Pass dependencies (store, ollama client, config) explicitly.

## Testing Strategy

- Unit tests for schema operations, collectors (with HTTP test servers), and analysis passes (with mock Ollama responses)
- Integration tests for the full pipeline: ingest → analyze → query → export
- Test fixtures: small set of realistic items from each platform, stored as JSON files in `testdata/`
- SQLite tests use `:memory:` databases

## Non-Goals

Things this project deliberately does NOT do:

- **Real-time streaming**: This is pull-based. Polling on a schedule, not websocket streams.
- **User management / multi-tenancy**: Single-user tool. One person, one machine, one database.
- **Web UI**: CLI + static site export. No running web server for the analysis interface.
- **Cloud deployment**: Local-first means local. No Docker, no Kubernetes, no SaaS.
- **Social media posting / interaction**: Read-only. We observe, we never participate or interact through the tool.
- **Deanonymization / doxxing**: Entity extraction identifies public figures and organizations from public content. It does not attempt to unmask anonymous accounts or link online identities to real people.
- **Automated scraping at scale that violates ToS**: Collectors respect rate limits and use official APIs where available. The goal is sustainable, long-term collection, not one-time bulk extraction.
