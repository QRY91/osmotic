# osmotic

Local-first OSINT toolkit. Collect, analyze, publish. Stay informed without getting sucked in.

Osmotic pulls public information from RSS feeds, Hacker News, Reddit, web pages, and local documents into a single SQLite database. A local LLM (via Ollama) extracts entities, classifies topics, detects cross-source patterns, and tracks confidence over time. Output is static HTML or flat exports — no cloud, no accounts, no runtime dependencies.

## Install

```bash
go install github.com/qry/osmotic/cmd/osmotic@latest
```

Or build from source:

```bash
git clone https://github.com/qry/osmotic
cd osmotic
go build ./cmd/osmotic
```

Requires Go 1.21+. Builds with `CGO_ENABLED=0` (pure Go SQLite via `modernc.org/sqlite`).

## Quick start

```bash
osmotic init
osmotic sources add --type=rss --url=https://hnrss.org/frontpage
osmotic sources add --type=hn --stories=topstories
osmotic collect
osmotic status
```

## Commands

```
osmotic init                                       Create config and database
osmotic sources list|add|enable|disable|remove      Manage monitored sources
osmotic collect [--source=X]                        Collect from sources
osmotic ingest --file=PATH                          Ingest local files or directories
osmotic analyze [--pass=X] [--source=X]             Run LLM analysis pipeline
osmotic entities [--name=X] [--type=X] [--related=X]  Query extracted entities
osmotic deep --topic=X|--entity=X|--pattern=N       Focused LLM synthesis
osmotic publish [--output=DIR] [--topic=X]          Generate static HTML site
osmotic export --format=FMT --output=FILE           Export (csv/json/sqlite/gephi)
osmotic status [--source=X] [--days=N]              Status briefing
```

## Sources

| Type | Add command | Notes |
|------|-----------|-------|
| RSS/Atom | `--type=rss --url=URL` | Any RSS or Atom feed |
| Hacker News | `--type=hn --stories=topstories` | topstories, newstories, beststories |
| Reddit | `--type=reddit --subreddit=NAME` | JSON API, optional `--sort=hot\|new\|rising\|top` |
| Web page | `--type=web --url=URL` | HTML text extraction, optional `--selector=#content` |
| Documents | via `osmotic ingest` | PDF, text, CSV, JSON, HTML. Directories supported. |

## Analysis pipeline

Requires a running [Ollama](https://ollama.com/) instance. Four passes, each independent:

1. **Entity extraction** — people, organizations, locations, dates, events
2. **Topic classification** — topic labels, narrative framing, sentiment
3. **Cross-source correlation** — entities/topics appearing across multiple sources
4. **Confidence scoring** — pattern accumulation, persistence, recency decay

## Config

`~/.config/osmotic/config.toml`

```toml
[database]
path = "~/.local/share/osmotic/osmotic.sqlite"

[ollama]
base_url = "http://localhost:11434"
model = "mistral:7b"

[collect]
default_interval_minutes = 60

[publish]
output_dir = "./site"
site_title = "Osmotic Archive"

# Optional: route collection through Tor
# [proxy]
# socks5 = "127.0.0.1:9050"
```

## Architecture

```
pkg/schema/       QRY Item types, SQLite migrations
pkg/store/        SQLite CRUD (WAL mode, pure Go driver)
pkg/collector/    Collector interface + RSS, HN, Reddit, Web, Document implementations
pkg/analysis/     Multi-pass LLM pipeline (entities, topics, correlation, confidence)
pkg/ollama/       Ollama HTTP client
pkg/publish/      Static HTML site generator (embedded templates)
pkg/export/       CSV, JSON, SQLite, GEXF export
internal/config/  TOML config loading
internal/cli/     CLI command implementations
```

Everything normalizes to the QRY Item schema — one table, deterministic IDs, content checksums for dedup. The SQLite database is the integration layer: [DoggoWoof](https://github.com/QRY91/doggowoof) reads it in read-only mode for coordination detection and anomaly scoring.

## DoggoWoof integration

[DoggoWoof](https://github.com/QRY91/doggowoof) is the detection companion. It reads osmotic's database (read-only, `PRAGMA query_only`) and runs heuristics to find coordinated inauthentic behavior — temporal clustering, account behavior profiling, coordination scoring.

```bash
go install github.com/QRY91/doggowoof/cmd/doggowoof@latest
ln -sf $(go env GOPATH)/bin/doggowoof $(go env GOPATH)/bin/doggo
doggo init
doggo sniff          # run detection against osmotic data
doggo status         # dashboard
```

## License

MIT
