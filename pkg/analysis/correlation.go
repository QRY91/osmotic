package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/qry/osmotic/pkg/ollama"
	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

const correlationPassName = "correlation"

// CorrelationPass finds entities and topics appearing across multiple sources
// and creates patterns when correlations exceed a confidence threshold.
// This is the "fusion" pattern — primarily DB queries, minimal LLM usage.
type CorrelationPass struct {
	Store              *store.Store
	ConfidenceThreshold float64 // default: 0.6
	MinSources         int     // entities must appear in at least this many sources (default: 2)
}

func (p *CorrelationPass) Name() string { return correlationPassName }

func (p *CorrelationPass) threshold() float64 {
	if p.ConfidenceThreshold > 0 {
		return p.ConfidenceThreshold
	}
	return 0.6
}

func (p *CorrelationPass) minSources() int {
	if p.MinSources > 0 {
		return p.MinSources
	}
	return 2
}

// Analyze is called per-item but correlation is a cross-item pass.
// We use each item as a trigger to check for cross-source patterns involving
// entities from that item's analysis.
func (p *CorrelationPass) Analyze(ctx context.Context, item schema.Item, client *ollama.Client) (*schema.Analysis, error) {
	// Get entity analysis for this item
	entityAnalysis, err := p.Store.GetAnalysis(ctx, item.ID, "entities")
	if err != nil || entityAnalysis == nil {
		return p.emptyResult(item), nil
	}

	var entityResult struct {
		Entities []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"entities"`
	}
	if err := json.Unmarshal([]byte(entityAnalysis.Result), &entityResult); err != nil {
		return p.emptyResult(item), nil
	}

	// For each entity, check if it appears across multiple sources
	var correlations []crossSourceMatch
	for _, e := range entityResult.Entities {
		matches, err := p.findCrossSourceMentions(ctx, e.Name, normalizeEntityType(e.Type))
		if err != nil {
			continue
		}
		if len(matches) >= p.minSources() {
			correlations = append(correlations, crossSourceMatch{
				EntityName: e.Name,
				EntityType: normalizeEntityType(e.Type),
				Sources:    matches,
			})
		}
	}

	// Also check topic correlations
	topicAnalysis, err := p.Store.GetAnalysis(ctx, item.ID, "topics")
	if err == nil && topicAnalysis != nil {
		var topicResult struct {
			Topics []string `json:"topics"`
		}
		if json.Unmarshal([]byte(topicAnalysis.Result), &topicResult) == nil {
			for _, topic := range topicResult.Topics {
				matches, err := p.findCrossSourceTopics(ctx, topic)
				if err != nil || len(matches) < p.minSources() {
					continue
				}
				correlations = append(correlations, crossSourceMatch{
					EntityName: topic,
					EntityType: "topic",
					Sources:    matches,
				})
			}
		}
	}

	// Create patterns for significant correlations
	for _, corr := range correlations {
		p.createOrUpdatePattern(ctx, corr, item.ID)
	}

	now := schema.NowISO()
	confidence := 0.3
	if len(correlations) > 0 {
		confidence = 0.7
	}

	return &schema.Analysis{
		ItemID:     item.ID,
		PassName:   correlationPassName,
		Result:     marshalJSON(correlations),
		Confidence: confidence,
		ModelUsed:  "n/a",
		AnalyzedAt: now,
	}, nil
}

type crossSourceMatch struct {
	EntityName string          `json:"entity_name"`
	EntityType string          `json:"entity_type"`
	Sources    []sourceOccurrence `json:"sources"`
}

type sourceOccurrence struct {
	Source string `json:"source"`
	Count  int    `json:"count"`
}

// findCrossSourceMentions checks if an entity appears in items from multiple sources.
func (p *CorrelationPass) findCrossSourceMentions(ctx context.Context, name, entityType string) ([]sourceOccurrence, error) {
	entity, err := p.Store.GetEntityByName(ctx, name, entityType)
	if err != nil || entity == nil {
		return nil, nil
	}

	// Query: which sources have items mentioning this entity?
	mentions, err := p.Store.GetEntityMentions(ctx, entity.ID, 100)
	if err != nil {
		return nil, err
	}

	sourceCounts := make(map[string]int)
	for _, m := range mentions {
		item, err := p.Store.GetItem(ctx, m.ItemID)
		if err != nil || item == nil {
			continue
		}
		sourceCounts[item.Source]++
	}

	var results []sourceOccurrence
	for src, count := range sourceCounts {
		results = append(results, sourceOccurrence{Source: src, Count: count})
	}
	return results, nil
}

// findCrossSourceTopics checks if a topic appears in analyses from multiple sources.
func (p *CorrelationPass) findCrossSourceTopics(ctx context.Context, topic string) ([]sourceOccurrence, error) {
	// Get all items with topic analyses containing this topic
	items, err := p.Store.ItemsWithTopicMatch(ctx, topic)
	if err != nil {
		return nil, err
	}

	sourceCounts := make(map[string]int)
	for _, item := range items {
		sourceCounts[item.Source]++
	}

	var results []sourceOccurrence
	for src, count := range sourceCounts {
		results = append(results, sourceOccurrence{Source: src, Count: count})
	}
	return results, nil
}

func (p *CorrelationPass) createOrUpdatePattern(ctx context.Context, corr crossSourceMatch, triggerItemID string) {
	now := schema.NowISO()

	patternType := "entity_cross_source"
	if corr.EntityType == "topic" {
		patternType = "topic_trend"
	}

	description := fmt.Sprintf("%s %q appears across %d sources",
		corr.EntityType, corr.EntityName, len(corr.Sources))

	sourceList := make([]string, 0, len(corr.Sources))
	for _, s := range corr.Sources {
		sourceList = append(sourceList, s.Source)
	}

	confidence := float64(len(corr.Sources)) / 5.0 // normalize: 5 sources = 1.0
	if confidence > 1.0 {
		confidence = 1.0
	}
	if confidence < p.threshold() {
		return
	}

	pattern := &schema.Pattern{
		PatternType: patternType,
		Description: description,
		Evidence:    marshalJSON(map[string]any{"trigger": triggerItemID, "sources": sourceList, "correlation": corr}),
		Confidence:  confidence,
		FirstSeen:   now,
		LastSeen:    now,
		Occurrences: 1,
		Status:      "active",
	}

	if err := p.Store.SavePattern(ctx, pattern); err != nil {
		slog.Warn("saving correlation pattern failed", "error", err)
	}
}

func (p *CorrelationPass) emptyResult(item schema.Item) *schema.Analysis {
	return &schema.Analysis{
		ItemID:     item.ID,
		PassName:   correlationPassName,
		Result:     "[]",
		Confidence: 0.0,
		ModelUsed:  "n/a",
		AnalyzedAt: schema.NowISO(),
	}
}
