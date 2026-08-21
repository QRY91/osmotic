package cli

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/qry/osmotic/pkg/store"
)

// RunStatus handles the `osmotic status` command.
func RunStatus(args []string) {
	params := parseFlags(args)
	sourceFilter := params["source"]
	secretAgent := params["secret-agent"] == "true"

	daysStr := params["days"]
	days := 7
	if daysStr != "" {
		fmt.Sscanf(daysStr, "%d", &days)
	}

	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	ctx := context.Background()
	printStatus(ctx, s, sourceFilter, days)

	if secretAgent {
		fmt.Println()
		fmt.Println("This message will self-destruct in 30 seconds...")
		time.Sleep(30 * time.Second)
		// Clear terminal: move cursor home + clear screen + clear scrollback
		fmt.Print("\033[H\033[2J\033[3J")
	}
}

func printStatus(ctx context.Context, s *store.Store, sourceFilter string, days int) {
	total, err := s.CountItems(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return
	}

	fmt.Println("=== osmotic status ===")
	fmt.Println()

	if total == 0 {
		fmt.Println("No items in database.")
		fmt.Println("Run 'osmotic collect' to fetch from configured sources.")
		return
	}

	// Item counts by source
	counts, err := s.CountItemsBySource(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return
	}

	fmt.Printf("Items: %d total\n", total)
	for _, c := range counts {
		fmt.Printf("  %s: %d\n", c.Source, c.Count)
	}
	fmt.Println()

	// Source health
	sources, err := s.ListSources(ctx)
	if err == nil && len(sources) > 0 {
		fmt.Println("Sources:")
		for _, src := range sources {
			status := "enabled"
			if !src.Enabled {
				status = "disabled"
			}
			lastStr := "never"
			if src.LastCollected != "" {
				if t, err := ParseISO(src.LastCollected); err == nil {
					lastStr = FormatTimeAgo(t)
				}
			}
			fmt.Printf("  [%d] %s (%s) — last: %s\n", src.ID, src.SourceType, status, lastStr)
		}
		fmt.Println()
	}

	// Analysis summary
	analysisCounts, err := s.CountAnalyses(ctx)
	if err == nil && len(analysisCounts) > 0 {
		fmt.Println("Analysis:")
		for pass, count := range analysisCounts {
			fmt.Printf("  %s: %d items analyzed\n", pass, count)
		}
		entityCount, _ := s.CountEntities(ctx)
		if entityCount > 0 {
			fmt.Printf("  entities extracted: %d\n", entityCount)
		}
		patternCount, _ := s.CountPatterns(ctx)
		if patternCount > 0 {
			fmt.Printf("  active patterns: %d\n", patternCount)
		}
		fmt.Println()
	}

	// Recent headlines
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	filter := store.ItemFilter{
		Source:  sourceFilter,
		Limit:   15,
		Since:   since,
		OrderBy: "published_at",
	}

	items, err := s.GetItems(ctx, filter)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching items: %v\n", err)
		return
	}

	if len(items) == 0 {
		fmt.Printf("No items in the last %d days", days)
		if sourceFilter != "" {
			fmt.Printf(" from %s", sourceFilter)
		}
		fmt.Println(".")
		return
	}

	fmt.Printf("Recent (%d days", days)
	if sourceFilter != "" {
		fmt.Printf(", %s", sourceFilter)
	}
	fmt.Println("):")

	for _, item := range items {
		title := item.Title
		if title == "" {
			title = truncate(item.Content, 60)
		}
		if title == "" {
			continue
		}

		age := ""
		if t, err := ParseISO(item.PublishedAt); err == nil {
			age = FormatTimeAgo(t)
		}

		fmt.Printf("  [%s] %s", item.Source, title)
		if age != "" {
			fmt.Printf(" (%s)", age)
		}
		fmt.Println()
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
