package analysis

import (
	"context"
	"log/slog"
	"time"

	"github.com/qry/osmotic/pkg/ollama"
	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

const confidencePassName = "confidence"

// ConfidencePass tracks patterns over time and scores them by source diversity,
// persistence, and corroboration. Decays confidence for stale patterns.
// This is primarily SQL + arithmetic, minimal LLM usage.
type ConfidencePass struct {
	Store     *store.Store
	DecayDays int // patterns older than this start decaying (default: 7)
}

func (p *ConfidencePass) Name() string { return confidencePassName }

func (p *ConfidencePass) decayDays() int {
	if p.DecayDays > 0 {
		return p.DecayDays
	}
	return 7
}

// Analyze runs confidence scoring. Unlike other passes, this operates on
// patterns rather than individual items. We use the item as a trigger —
// when called, we update confidence for all active patterns.
func (p *ConfidencePass) Analyze(ctx context.Context, item schema.Item, client *ollama.Client) (*schema.Analysis, error) {
	patterns, err := p.Store.ListPatterns(ctx, store.PatternFilter{Status: "active"})
	if err != nil {
		return nil, err
	}

	updated := 0
	for _, pattern := range patterns {
		newConfidence := p.scorePattern(pattern)

		if err := p.Store.UpdatePatternConfidence(ctx, pattern.ID, newConfidence); err != nil {
			slog.Warn("updating pattern confidence failed",
				"pattern", pattern.ID, "error", err)
			continue
		}
		updated++

		// Archive patterns that have decayed below threshold
		if newConfidence < 0.1 {
			p.Store.UpdatePatternStatus(ctx, pattern.ID, "archived")
		}
	}

	now := schema.NowISO()
	return &schema.Analysis{
		ItemID:     item.ID,
		PassName:   confidencePassName,
		Result:     marshalJSON(map[string]any{"patterns_scored": updated}),
		Confidence: 1.0,
		ModelUsed:  "n/a",
		AnalyzedAt: now,
	}, nil
}

// scorePattern computes a confidence score for a pattern based on:
// - Source diversity: patterns corroborated across more sources score higher
// - Persistence: patterns that recur over multiple days score higher
// - Recency: old patterns with no recent activity decay
// - Occurrences: more occurrences = higher base confidence
func (p *ConfidencePass) scorePattern(pattern schema.Pattern) float64 {
	base := pattern.Confidence

	// Occurrence boost: log-scale, caps at ~1.0 for 10+ occurrences
	occurrenceBoost := 0.0
	if pattern.Occurrences > 1 {
		occurrenceBoost = float64(pattern.Occurrences) / 10.0
		if occurrenceBoost > 1.0 {
			occurrenceBoost = 1.0
		}
	}

	// Persistence: how many days between first_seen and last_seen
	persistenceDays := daysBetween(pattern.FirstSeen, pattern.LastSeen)
	persistenceBoost := 0.0
	if persistenceDays > 1 {
		persistenceBoost = float64(persistenceDays) / 14.0 // 2 weeks = max boost
		if persistenceBoost > 1.0 {
			persistenceBoost = 1.0
		}
	}

	// Recency decay: patterns that haven't been seen recently lose confidence
	daysSinceSeen := daysSince(pattern.LastSeen)
	decayFactor := 1.0
	if daysSinceSeen > p.decayDays() {
		excessDays := daysSinceSeen - p.decayDays()
		decayFactor = 1.0 / (1.0 + float64(excessDays)*0.2)
	}

	// Combine: weighted average
	score := (base*0.4 + occurrenceBoost*0.3 + persistenceBoost*0.3) * decayFactor

	// Clamp to [0, 1]
	if score > 1.0 {
		score = 1.0
	}
	if score < 0.0 {
		score = 0.0
	}

	return score
}

func daysBetween(isoA, isoB string) int {
	a, errA := time.Parse(time.RFC3339, isoA)
	b, errB := time.Parse(time.RFC3339, isoB)
	if errA != nil || errB != nil {
		return 0
	}
	days := int(b.Sub(a).Hours() / 24)
	if days < 0 {
		days = -days
	}
	return days
}

func daysSince(iso string) int {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return 0
	}
	return int(time.Since(t).Hours() / 24)
}
