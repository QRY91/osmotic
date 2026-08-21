package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/qry/osmotic/internal/config"
	"github.com/qry/osmotic/pkg/archive"
	"github.com/qry/osmotic/pkg/collector"
	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

// RunCollect handles the `osmotic collect` command.
func RunCollect(args []string) {
	params := parseFlags(args)
	sourceFilter := params["source"]

	cfg, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	// Build HTTP client (with optional SOCKS5 proxy)
	httpClient, err := collector.NewHTTPClient(cfg.Proxy.SOCKS5)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating HTTP client: %v\n", err)
		os.Exit(1)
	}
	if cfg.Proxy.SOCKS5 != "" {
		fmt.Printf("Using SOCKS5 proxy: %s\n", cfg.Proxy.SOCKS5)
	}

	ctx := context.Background()

	sources, err := s.EnabledSources(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listing sources: %v\n", err)
		os.Exit(1)
	}

	if len(sources) == 0 {
		fmt.Println("No enabled sources. Add sources with 'osmotic sources add'.")
		return
	}

	// Set up archiver if enabled
	var ar *archive.Archiver
	doArchive := cfg.Archive.Enabled
	if doArchive {
		archiveDir := config.ExpandPath(cfg.Archive.Dir)
		ar = archive.New(archiveDir, httpClient)
	}

	totalItems := 0
	totalArchived := 0
	for _, src := range sources {
		if sourceFilter != "" && src.SourceType != sourceFilter {
			continue
		}

		c, err := collector.Get(src.SourceType)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  [%s] %v\n", src.SourceType, err)
			continue
		}

		// Inject proxy client into collectors that support it
		collector.SetHTTPClient(c, httpClient)

		// Parse source config into collector params
		var cfgParams map[string]string
		if err := json.Unmarshal([]byte(src.Config), &cfgParams); err != nil {
			fmt.Fprintf(os.Stderr, "  [%s] invalid config: %v\n", src.SourceType, err)
			continue
		}

		label := sourceLabel(src)
		fmt.Printf("  collecting %s... ", label)

		items, err := c.Collect(ctx, collector.CollectorConfig{
			Params: cfgParams,
		})
		if err != nil {
			fmt.Printf("error: %v\n", err)
			continue
		}

		n, err := s.SaveItems(ctx, items)
		if err != nil {
			fmt.Printf("save error: %v\n", err)
			continue
		}

		// Archive items if enabled
		srcArchived := 0
		if doArchive && ar != nil {
			for i := range items {
				if items[i].SourceURL == "" || archive.IsArchived(items[i]) {
					continue
				}
				result, archErr := ar.Archive(ctx, items[i])
				if archErr != nil {
					continue
				}
				if cfg.Archive.Wayback {
					wbURL, wbErr := ar.SubmitWayback(ctx, items[i].SourceURL)
					if wbErr == nil && wbURL != "" {
						result.WaybackURL = wbURL
					}
				}
				newMeta, metaErr := archive.MergeArchiveMetadata(items[i].Metadata, result)
				if metaErr != nil {
					continue
				}
				if updErr := s.UpdateItemMetadata(ctx, items[i].ID, newMeta); updErr != nil {
					continue
				}
				srcArchived++
			}
		}

		s.UpdateSourceLastCollected(ctx, src.ID, time.Now())
		if doArchive {
			fmt.Printf("%d items (%d archived)\n", n, srcArchived)
		} else {
			fmt.Printf("%d items\n", n)
		}
		totalItems += n
		totalArchived += srcArchived
	}

	if doArchive {
		fmt.Printf("\nTotal: %d items collected (%d archived)\n", totalItems, totalArchived)
	} else {
		fmt.Printf("\nTotal: %d items collected\n", totalItems)
	}
}

func sourceLabel(src schema.Source) string {
	var cfg map[string]string
	json.Unmarshal([]byte(src.Config), &cfg)

	switch src.SourceType {
	case schema.SourceRSS:
		return fmt.Sprintf("rss:%s", cfg["url"])
	case schema.SourceHN:
		stories := cfg["stories"]
		if stories == "" {
			stories = "topstories"
		}
		return fmt.Sprintf("hn:%s", stories)
	case schema.SourceReddit:
		return fmt.Sprintf("reddit:r/%s", cfg["subreddit"])
	case schema.SourceWeb:
		return fmt.Sprintf("web:%s", cfg["url"])
	default:
		return src.SourceType
	}
}

// collectFromSource collects items from a single source (used by integration tests).
func collectFromSource(ctx context.Context, s *store.Store, src schema.Source) (int, error) {
	c, err := collector.Get(src.SourceType)
	if err != nil {
		return 0, err
	}

	var cfgParams map[string]string
	if err := json.Unmarshal([]byte(src.Config), &cfgParams); err != nil {
		return 0, fmt.Errorf("invalid config: %w", err)
	}

	items, err := c.Collect(ctx, collector.CollectorConfig{
		Params: cfgParams,
	})
	if err != nil {
		return 0, err
	}

	return s.SaveItems(ctx, items)
}
