package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/qry/osmotic/internal/config"
	"github.com/qry/osmotic/pkg/archive"
	"github.com/qry/osmotic/pkg/collector"
)

// RunArchive handles the `osmotic archive` command.
func RunArchive(args []string) {
	params := parseFlags(args)

	cfg, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	archiveDir := config.ExpandPath(cfg.Archive.Dir)

	// --status: show archive stats and exit
	if params["status"] == "true" {
		printArchiveStatus(archiveDir, s)
		return
	}

	// Build HTTP client (with optional SOCKS5 proxy)
	httpClient, err := collector.NewHTTPClient(cfg.Proxy.SOCKS5)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating HTTP client: %v\n", err)
		os.Exit(1)
	}
	if cfg.Proxy.SOCKS5 != "" {
		fmt.Printf("Using SOCKS5 proxy: %s\n", cfg.Proxy.SOCKS5)
	}

	ar := archive.New(archiveDir, httpClient)
	ctx := context.Background()

	sourceFilter := params["source"]
	limit := parseIntFlag(params, "limit", 0)
	doWayback := params["wayback"] == "true" || cfg.Archive.Wayback

	items, err := s.UnarchivedItems(ctx, sourceFilter, limit)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error querying items: %v\n", err)
		os.Exit(1)
	}

	if len(items) == 0 {
		fmt.Println("No unarchived items found.")
		return
	}

	fmt.Printf("Archiving %d items...\n", len(items))

	archived := 0
	waybackCount := 0
	for i, item := range items {
		fmt.Printf("  [%d/%d] %s... ", i+1, len(items), truncate(item.SourceURL, 60))

		result, err := ar.Archive(ctx, item)
		if err != nil {
			fmt.Printf("error: %v\n", err)
			continue
		}

		if doWayback && item.SourceURL != "" {
			wbURL, wbErr := ar.SubmitWayback(ctx, item.SourceURL)
			if wbErr == nil && wbURL != "" {
				result.WaybackURL = wbURL
				waybackCount++
			}
		}

		newMeta, err := archive.MergeArchiveMetadata(item.Metadata, result)
		if err != nil {
			fmt.Printf("metadata error: %v\n", err)
			continue
		}

		if err := s.UpdateItemMetadata(ctx, item.ID, newMeta); err != nil {
			fmt.Printf("save error: %v\n", err)
			continue
		}

		archived++
		fmt.Println("ok")
	}

	fmt.Printf("\nArchived: %d items", archived)
	if doWayback {
		fmt.Printf(" (%d submitted to Wayback Machine)", waybackCount)
	}
	fmt.Println()
}

func printArchiveStatus(dir string, s interface{ CountItems(ctx context.Context) (int, error) }) {
	ctx := context.Background()

	type storeWithArchive interface {
		CountItems(ctx context.Context) (int, error)
		ArchivedItemCount(ctx context.Context) (int, error)
		WaybackItemCount(ctx context.Context) (int, error)
	}

	fmt.Printf("Archive: %s\n", dir)

	// Count files on disk
	fileCount, _ := archive.FileCount(dir)
	diskUsage, _ := archive.DiskUsage(dir)

	fmt.Printf("  HTML files on disk: %d\n", fileCount)
	fmt.Printf("  Disk usage:         %s\n", formatBytes(diskUsage))

	// Try to get database stats if the store supports it
	if sa, ok := s.(storeWithArchive); ok {
		total, _ := sa.CountItems(ctx)
		archivedCount, _ := sa.ArchivedItemCount(ctx)
		waybackCount, _ := sa.WaybackItemCount(ctx)

		pct := 0
		unarchived := total - archivedCount
		if total > 0 {
			pct = archivedCount * 100 / total
		}

		fmt.Printf("  Total items:        %d\n", total)
		fmt.Printf("  Archived:           %d (%d%%)\n", archivedCount, pct)
		fmt.Printf("  Unarchived:         %d\n", unarchived)
		if waybackCount > 0 {
			fmt.Printf("  Wayback submitted:  %d\n", waybackCount)
		}
	}
}

func formatBytes(b int64) string {
	switch {
	case b >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GB", float64(b)/(1024*1024*1024))
	case b >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

