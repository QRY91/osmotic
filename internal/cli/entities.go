package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/qry/osmotic/pkg/store"
)

// RunEntities handles the `osmotic entities` command.
func RunEntities(args []string) {
	params := parseFlags(args)
	nameFilter := params["name"]
	typeFilter := params["type"]
	relatedTo := params["related"]

	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	ctx := context.Background()

	// If --related is specified, show related entities
	if relatedTo != "" {
		showRelated(ctx, s, relatedTo)
		return
	}

	// If --name is specified with an exact match, show details
	if nameFilter != "" {
		showEntityDetails(ctx, s, nameFilter, typeFilter)
		return
	}

	// Default: list entities
	listEntities(ctx, s, typeFilter)
}

func listEntities(ctx context.Context, s *store.Store, typeFilter string) {
	entities, err := s.ListEntities(ctx, store.EntityFilter{
		EntityType: typeFilter,
		Limit:      50,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(entities) == 0 {
		fmt.Println("No entities found.")
		fmt.Println("Run 'osmotic analyze' to extract entities from collected items.")
		return
	}

	total, _ := s.CountEntities(ctx)
	fmt.Printf("Entities: %d total", total)
	if typeFilter != "" {
		fmt.Printf(" (filtered: %s)", typeFilter)
	}
	fmt.Printf(", showing top %d\n\n", len(entities))

	for _, e := range entities {
		fmt.Printf("  %-12s %-30s (mentions: %d)\n", e.EntityType, e.Name, e.MentionCount)
	}
}

func showEntityDetails(ctx context.Context, s *store.Store, name, entityType string) {
	// Try exact match first, then substring
	entities, err := s.ListEntities(ctx, store.EntityFilter{
		Name:       name,
		EntityType: entityType,
		Limit:      10,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(entities) == 0 {
		fmt.Printf("No entities matching %q\n", name)
		return
	}

	for _, e := range entities {
		fmt.Printf("%s: %s\n", e.EntityType, e.Name)
		fmt.Printf("  mentions: %d\n", e.MentionCount)
		fmt.Printf("  first seen: %s\n", e.FirstSeen)
		fmt.Printf("  last seen: %s\n", e.LastSeen)

		if e.Aliases != "" && e.Aliases != "null" {
			fmt.Printf("  aliases: %s\n", e.Aliases)
		}

		// Show recent mentions
		mentions, err := s.GetEntityMentions(ctx, e.ID, 5)
		if err == nil && len(mentions) > 0 {
			fmt.Println("  recent mentions:")
			for _, m := range mentions {
				age := ""
				if t, err := ParseISO(m.MentionedAt); err == nil {
					age = FormatTimeAgo(t)
				}
				ctx := m.Context
				if len(ctx) > 80 {
					ctx = ctx[:77] + "..."
				}
				if ctx != "" {
					fmt.Printf("    %s — %s\n", age, ctx)
				} else {
					fmt.Printf("    %s — (item: %s)\n", age, m.ItemID[:8])
				}
			}
		}

		// Show related entities
		related, err := s.GetRelatedEntities(ctx, e.ID)
		if err == nil && len(related) > 0 {
			fmt.Println("  related:")
			for _, r := range related {
				fmt.Printf("    %s (%s, %d mentions)\n", r.Name, r.EntityType, r.MentionCount)
			}
		}

		fmt.Println()
	}
}

func showRelated(ctx context.Context, s *store.Store, name string) {
	// Find the entity first
	entities, err := s.ListEntities(ctx, store.EntityFilter{
		Name:  name,
		Limit: 1,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if len(entities) == 0 {
		fmt.Printf("No entity matching %q\n", name)
		return
	}

	e := entities[0]
	related, err := s.GetRelatedEntities(ctx, e.ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(related) == 0 {
		fmt.Printf("No entities related to %q\n", e.Name)
		return
	}

	fmt.Printf("Entities related to %s (%s):\n\n", e.Name, e.EntityType)
	for _, r := range related {
		fmt.Printf("  %-12s %-30s (mentions: %d)\n", r.EntityType, r.Name, r.MentionCount)
	}
}
