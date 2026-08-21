package export

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

// Format specifies the export output format.
type Format string

const (
	FormatCSV    Format = "csv"
	FormatJSON   Format = "json"
	FormatSQLite Format = "sqlite"
	FormatGEXF   Format = "gephi"
)

// Config controls what and how to export.
type Config struct {
	Format Format
	Output string // file path
	Source string // optional source filter
}

// Run exports data from the store in the specified format.
func Run(ctx context.Context, s *store.Store, cfg Config) error {
	switch cfg.Format {
	case FormatCSV:
		return exportCSV(ctx, s, cfg)
	case FormatJSON:
		return exportJSON(ctx, s, cfg)
	case FormatSQLite:
		return exportSQLite(ctx, s, cfg)
	case FormatGEXF:
		return exportGEXF(ctx, s, cfg)
	default:
		return fmt.Errorf("unknown export format: %s", cfg.Format)
	}
}

func exportCSV(ctx context.Context, s *store.Store, cfg Config) error {
	items, err := getExportItems(ctx, s, cfg.Source)
	if err != nil {
		return err
	}

	f, err := os.Create(cfg.Output)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	// Header
	if err := w.Write([]string{
		"id", "source", "source_id", "source_url", "author",
		"content_type", "title", "published_at", "collected_at",
	}); err != nil {
		return err
	}

	for _, item := range items {
		if err := w.Write([]string{
			item.ID, item.Source, item.SourceID, item.SourceURL, item.Author,
			item.ContentType, item.Title, item.PublishedAt, item.CollectedAt,
		}); err != nil {
			return err
		}
	}

	return nil
}

func exportJSON(ctx context.Context, s *store.Store, cfg Config) error {
	items, err := getExportItems(ctx, s, cfg.Source)
	if err != nil {
		return err
	}

	f, err := os.Create(cfg.Output)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")

	// Export as a structured document
	data := struct {
		ExportedAt string        `json:"exported_at"`
		ItemCount  int           `json:"item_count"`
		Items      []schema.Item `json:"items"`
	}{
		ExportedAt: schema.NowISO(),
		ItemCount:  len(items),
		Items:      items,
	}

	return enc.Encode(data)
}

func exportSQLite(ctx context.Context, s *store.Store, cfg Config) error {
	// Create a new database and copy items into it
	dest, err := store.New(cfg.Output)
	if err != nil {
		return fmt.Errorf("creating export database: %w", err)
	}
	defer dest.Close()

	items, err := getExportItems(ctx, s, cfg.Source)
	if err != nil {
		return err
	}

	n, err := dest.SaveItems(ctx, items)
	if err != nil {
		return fmt.Errorf("copying items: %w", err)
	}

	// Copy entities
	entities, _ := s.ListEntities(ctx, store.EntityFilter{Limit: 0})
	for i := range entities {
		dest.SaveEntity(ctx, &entities[i])
	}

	// Copy patterns
	patterns, _ := s.ListPatterns(ctx, store.PatternFilter{Limit: 0})
	for i := range patterns {
		dest.SavePattern(ctx, &patterns[i])
	}

	fmt.Printf("Exported %d items to %s\n", n, cfg.Output)
	return nil
}

func exportGEXF(ctx context.Context, s *store.Store, cfg Config) error {
	entities, err := s.ListEntities(ctx, store.EntityFilter{Limit: 0})
	if err != nil {
		return fmt.Errorf("listing entities: %w", err)
	}

	if len(entities) == 0 {
		return fmt.Errorf("no entities to export — run 'osmotic analyze' first")
	}

	relations, err := s.ListEntityRelations(ctx)
	if err != nil {
		return fmt.Errorf("listing relations: %w", err)
	}

	f, err := os.Create(cfg.Output)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer f.Close()

	return writeGEXF(f, entities, relations)
}

func writeGEXF(w io.Writer, entities []schema.Entity, relations []schema.EntityRelation) error {
	fmt.Fprintln(w, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintln(w, `<gexf xmlns="http://gexf.net/1.3" version="1.3">`)
	fmt.Fprintln(w, `  <meta>`)
	fmt.Fprintf(w, "    <creator>osmotic</creator>\n")
	fmt.Fprintf(w, "    <description>Entity relationship graph</description>\n")
	fmt.Fprintln(w, `  </meta>`)
	fmt.Fprintln(w, `  <graph defaultedgetype="undirected">`)

	// Nodes
	fmt.Fprintln(w, `    <nodes>`)
	for _, e := range entities {
		fmt.Fprintf(w, "      <node id=\"%d\" label=\"%s\">\n", e.ID, xmlEscape(e.Name))
		fmt.Fprintf(w, "        <attvalues>\n")
		fmt.Fprintf(w, "          <attvalue for=\"type\" value=\"%s\"/>\n", xmlEscape(e.EntityType))
		fmt.Fprintf(w, "          <attvalue for=\"mentions\" value=\"%d\"/>\n", e.MentionCount)
		fmt.Fprintf(w, "        </attvalues>\n")
		fmt.Fprintf(w, "      </node>\n")
	}
	fmt.Fprintln(w, `    </nodes>`)

	// Edges
	fmt.Fprintln(w, `    <edges>`)
	for i, r := range relations {
		fmt.Fprintf(w, "      <edge id=\"%d\" source=\"%d\" target=\"%d\" weight=\"%d\" label=\"%s\"/>\n",
			i, r.EntityA, r.EntityB, r.Strength, xmlEscape(r.RelationType))
	}
	fmt.Fprintln(w, `    </edges>`)

	fmt.Fprintln(w, `  </graph>`)
	fmt.Fprintln(w, `</gexf>`)
	return nil
}

func xmlEscape(s string) string {
	var buf []byte
	for _, b := range []byte(s) {
		switch b {
		case '&':
			buf = append(buf, []byte("&amp;")...)
		case '<':
			buf = append(buf, []byte("&lt;")...)
		case '>':
			buf = append(buf, []byte("&gt;")...)
		case '"':
			buf = append(buf, []byte("&quot;")...)
		case '\'':
			buf = append(buf, []byte("&apos;")...)
		default:
			buf = append(buf, b)
		}
	}
	return string(buf)
}

func getExportItems(ctx context.Context, s *store.Store, source string) ([]schema.Item, error) {
	return s.GetItems(ctx, store.ItemFilter{
		Source: source,
	})
}
