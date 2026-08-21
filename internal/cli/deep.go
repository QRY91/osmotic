package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/qry/osmotic/pkg/ollama"
	"github.com/qry/osmotic/pkg/store"
)

// RunDeep handles the `osmotic deep` command.
// Focused analysis on a specific topic, entity, or pattern using LLM synthesis.
func RunDeep(args []string) {
	params := parseFlags(args)
	topic := params["topic"]
	entity := params["entity"]
	patternID := params["pattern"]
	daysStr := params["days"]

	days := 30
	if daysStr != "" {
		fmt.Sscanf(daysStr, "%d", &days)
	}

	if topic == "" && entity == "" && patternID == "" {
		fmt.Fprintln(os.Stderr, "Error: specify --topic, --entity, or --pattern")
		fmt.Fprintln(os.Stderr, "Usage: osmotic deep --topic=\"financial regulation\"")
		fmt.Fprintln(os.Stderr, "       osmotic deep --entity=\"Person X\" --days=30")
		fmt.Fprintln(os.Stderr, "       osmotic deep --pattern=42")
		os.Exit(1)
	}

	cfg, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	ctx := context.Background()
	client := ollama.New(cfg.Ollama.BaseURL, cfg.Ollama.Model)

	switch {
	case topic != "":
		deepTopic(ctx, s, client, topic, days)
	case entity != "":
		deepEntity(ctx, s, client, entity, days)
	case patternID != "":
		id, err := strconv.Atoi(patternID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: invalid pattern ID %q\n", patternID)
			os.Exit(1)
		}
		deepPattern(ctx, s, client, id)
	}
}

func deepTopic(ctx context.Context, s *store.Store, client *ollama.Client, topic string, days int) {
	fmt.Printf("Deep analysis: topic %q (last %d days)\n\n", topic, days)

	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

	// Find items with this topic in their analysis
	items, err := s.ItemsWithTopicMatch(ctx, topic)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return
	}

	// Filter by date
	var relevant []string
	for _, item := range items {
		if t, err := ParseISO(item.CollectedAt); err == nil && t.After(since) {
			snippet := item.Title
			if snippet == "" {
				snippet = truncate(item.Content, 100)
			}
			relevant = append(relevant, fmt.Sprintf("[%s] %s — %s", item.Source, snippet, item.Author))
		}
	}

	if len(relevant) == 0 {
		fmt.Println("No items found matching this topic in the specified timeframe.")
		return
	}

	fmt.Printf("Found %d items. Synthesizing...\n\n", len(relevant))

	// Cap at 20 items for the prompt
	if len(relevant) > 20 {
		relevant = relevant[:20]
	}

	prompt := fmt.Sprintf(`Synthesize the following items about the topic "%s" into a brief intelligence summary.
Focus on: key developments, who is involved, what has changed, and what to watch for.
Be concise and factual. 3-5 paragraphs max.

Items:
`, topic)
	for _, r := range relevant {
		prompt += "- " + r + "\n"
	}

	result, err := client.Generate(ctx, prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "LLM synthesis failed: %v\n", err)
		fmt.Println("\nRaw items:")
		for _, r := range relevant {
			fmt.Println("  " + r)
		}
		return
	}

	fmt.Println(result)
}

func deepEntity(ctx context.Context, s *store.Store, client *ollama.Client, name string, days int) {
	fmt.Printf("Deep analysis: entity %q (last %d days)\n\n", name, days)

	// Find matching entities
	entities, err := s.ListEntities(ctx, store.EntityFilter{Name: name, Limit: 5})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return
	}

	if len(entities) == 0 {
		fmt.Printf("No entities matching %q found.\n", name)
		return
	}

	// Collect all mentions across matched entities
	var snippets []string
	for _, e := range entities {
		fmt.Printf("Entity: %s (%s, %d mentions)\n", e.Name, e.EntityType, e.MentionCount)

		mentions, err := s.GetEntityMentions(ctx, e.ID, 20)
		if err != nil {
			continue
		}

		for _, m := range mentions {
			item, err := s.GetItem(ctx, m.ItemID)
			if err != nil || item == nil {
				continue
			}
			snippet := item.Title
			if snippet == "" {
				snippet = truncate(item.Content, 100)
			}
			snippets = append(snippets, fmt.Sprintf("[%s] %s (context: %s)",
				item.Source, snippet, truncate(m.Context, 60)))
		}

		// Show related entities
		related, err := s.GetRelatedEntities(ctx, e.ID)
		if err == nil && len(related) > 0 {
			fmt.Println("  Related entities:")
			for _, r := range related {
				fmt.Printf("    %s (%s)\n", r.Name, r.EntityType)
			}
		}
	}

	if len(snippets) == 0 {
		fmt.Println("\nNo mentions found.")
		return
	}

	fmt.Printf("\nFound %d mentions. Synthesizing...\n\n", len(snippets))

	if len(snippets) > 20 {
		snippets = snippets[:20]
	}

	prompt := fmt.Sprintf(`Synthesize what is known about "%s" from the following intelligence items.
Focus on: who they are, what they're connected to, key events, and patterns of activity.
Be concise and factual. 3-5 paragraphs max.

Items:
`, name)
	for _, s := range snippets {
		prompt += "- " + s + "\n"
	}

	result, err := client.Generate(ctx, prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "LLM synthesis failed: %v\n", err)
		return
	}

	fmt.Println(result)
}

func deepPattern(ctx context.Context, s *store.Store, client *ollama.Client, id int) {
	pattern, err := s.GetPattern(ctx, id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return
	}
	if pattern == nil {
		fmt.Fprintf(os.Stderr, "Pattern %d not found\n", id)
		return
	}

	fmt.Printf("Deep analysis: pattern #%d\n\n", id)
	fmt.Printf("Type: %s\n", pattern.PatternType)
	fmt.Printf("Description: %s\n", pattern.Description)
	fmt.Printf("Confidence: %.2f\n", pattern.Confidence)
	fmt.Printf("Status: %s\n", pattern.Status)
	fmt.Printf("First seen: %s\n", pattern.FirstSeen)
	fmt.Printf("Last seen: %s\n", pattern.LastSeen)
	fmt.Printf("Occurrences: %d\n\n", pattern.Occurrences)

	// Parse evidence to find related item IDs
	var evidence map[string]any
	json.Unmarshal([]byte(pattern.Evidence), &evidence)

	// Gather items from evidence
	var snippets []string
	if triggerID, ok := evidence["trigger"].(string); ok {
		item, err := s.GetItem(ctx, triggerID)
		if err == nil && item != nil {
			snippet := item.Title
			if snippet == "" {
				snippet = truncate(item.Content, 100)
			}
			snippets = append(snippets, fmt.Sprintf("[%s] %s", item.Source, snippet))
		}
	}

	if len(snippets) == 0 {
		fmt.Println("Evidence: " + pattern.Evidence)
		return
	}

	fmt.Printf("Synthesizing from %d items...\n\n", len(snippets))

	prompt := fmt.Sprintf(`Analyze this detected pattern and provide a brief intelligence assessment.

Pattern: %s
Description: %s
Confidence: %.0f%%

Related items:
`, pattern.PatternType, pattern.Description, pattern.Confidence*100)
	for _, s := range snippets {
		prompt += "- " + s + "\n"
	}
	prompt += "\nProvide: assessment, significance, and recommended next steps. Be concise."

	result, err := client.Generate(ctx, prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "LLM synthesis failed: %v\n", err)
		return
	}

	fmt.Println(result)
}
