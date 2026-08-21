package analysis

import (
	"context"
	"fmt"
	"strings"

	"github.com/qry/osmotic/pkg/ollama"
	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

const entityPassName = "entities"

// EntityPass extracts named entities from item content using the LLM.
type EntityPass struct {
	Store *store.Store
}

func (p *EntityPass) Name() string { return entityPassName }

const entityPrompt = `Extract all named entities from the following text.
Return JSON only, no preamble.
Categories: person, organization, location, date, event.
For each entity, include: name, type, and a brief context snippet.

Text:
%s`

// entityResult is the expected JSON structure from the LLM.
type entityResult struct {
	Entities []extractedEntity `json:"entities"`
}

type extractedEntity struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Context string `json:"context"`
}

func (p *EntityPass) Analyze(ctx context.Context, item schema.Item, client *ollama.Client) (*schema.Analysis, error) {
	content := item.Content
	if content == "" {
		content = item.Title
	}
	if content == "" {
		return nil, fmt.Errorf("item %s has no content to analyze", item.ID)
	}

	// Truncate very long content for the prompt
	if len(content) > 4000 {
		content = content[:4000]
	}

	prompt := fmt.Sprintf(entityPrompt, content)

	var result entityResult
	if err := client.GenerateJSON(ctx, prompt, &result); err != nil {
		return nil, fmt.Errorf("entity extraction failed: %w", err)
	}

	// Persist extracted entities to denormalized tables
	now := schema.NowISO()
	for _, extracted := range result.Entities {
		entityType := normalizeEntityType(extracted.Type)

		entity := &schema.Entity{
			Name:         extracted.Name,
			EntityType:   entityType,
			FirstSeen:    now,
			LastSeen:     now,
			MentionCount: 1,
		}
		entityID, err := p.Store.SaveEntity(ctx, entity)
		if err != nil {
			continue
		}

		mention := &schema.EntityMention{
			EntityID:    entityID,
			ItemID:      item.ID,
			Context:     truncateContext(extracted.Context, 200),
			MentionedAt: now,
		}
		p.Store.SaveEntityMention(ctx, mention)
	}

	// Build entity co-occurrence relations for entities in the same item
	if len(result.Entities) > 1 {
		p.buildRelations(ctx, result.Entities, item.ID, now)
	}

	// Marshal result for storage
	resultJSON := marshalJSON(result)

	confidence := 0.7
	if len(result.Entities) == 0 {
		confidence = 0.3
	}

	return &schema.Analysis{
		ItemID:     item.ID,
		PassName:   entityPassName,
		Result:     resultJSON,
		Confidence: confidence,
		ModelUsed:  client.Model,
		AnalyzedAt: now,
	}, nil
}

func (p *EntityPass) buildRelations(ctx context.Context, entities []extractedEntity, itemID, now string) {
	// Look up entity IDs and build co-occurrence pairs
	type entityRef struct {
		id   int
		name string
	}

	var refs []entityRef
	for _, e := range entities {
		entityType := normalizeEntityType(e.Type)
		existing, err := p.Store.GetEntityByName(ctx, e.Name, entityType)
		if err != nil || existing == nil {
			continue
		}
		refs = append(refs, entityRef{id: existing.ID, name: existing.Name})
	}

	for i := 0; i < len(refs); i++ {
		for j := i + 1; j < len(refs); j++ {
			a, b := refs[i].id, refs[j].id
			if a > b {
				a, b = b, a // canonical ordering
			}
			p.Store.SaveEntityRelation(ctx, &schema.EntityRelation{
				EntityA:      a,
				EntityB:      b,
				RelationType: "mentioned_together",
				Strength:     1,
				FirstSeen:    now,
				LastSeen:     now,
				SourceItems:  marshalJSON([]string{itemID}),
			})
		}
	}
}

func normalizeEntityType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	switch t {
	case "person", "people":
		return "person"
	case "organization", "org", "company":
		return "organization"
	case "location", "place", "city", "country":
		return "location"
	case "date", "time":
		return "date"
	case "event":
		return "event"
	default:
		return t
	}
}

func truncateContext(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
