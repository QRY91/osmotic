package analysis

import (
	"context"
	"fmt"

	"github.com/qry/osmotic/pkg/ollama"
	"github.com/qry/osmotic/pkg/schema"
)

const topicsPassName = "topics"

// TopicsPass classifies content into topics and identifies narrative framing.
type TopicsPass struct{}

func (p *TopicsPass) Name() string { return topicsPassName }

const topicsPrompt = `Classify the following text.
Return JSON only, no preamble.
Fields:
- topics: array of topic labels (use short, consistent labels like "financial_regulation", "cybersecurity", "climate")
- narrative_frame: how the topic is framed (e.g. "security_threat", "rights_issue", "corruption_exposure", "technical_discussion", "announcement")
- sentiment: float from -1.0 (very negative) to 1.0 (very positive)

Text:
%s`

// topicsResult is the expected JSON structure from the LLM.
type topicsResult struct {
	Topics         []string `json:"topics"`
	NarrativeFrame string   `json:"narrative_frame"`
	Sentiment      float64  `json:"sentiment"`
}

func (p *TopicsPass) Analyze(ctx context.Context, item schema.Item, client *ollama.Client) (*schema.Analysis, error) {
	content := item.Content
	if content == "" {
		content = item.Title
	}
	if content == "" {
		return nil, fmt.Errorf("item %s has no content to analyze", item.ID)
	}

	// Truncate very long content
	if len(content) > 4000 {
		content = content[:4000]
	}

	prompt := fmt.Sprintf(topicsPrompt, content)

	var result topicsResult
	if err := client.GenerateJSON(ctx, prompt, &result); err != nil {
		return nil, fmt.Errorf("topic classification failed: %w", err)
	}

	resultJSON := marshalJSON(result)

	confidence := 0.7
	if len(result.Topics) == 0 {
		confidence = 0.3
	}

	now := schema.NowISO()

	return &schema.Analysis{
		ItemID:     item.ID,
		PassName:   topicsPassName,
		Result:     resultJSON,
		Confidence: confidence,
		ModelUsed:  client.Model,
		AnalyzedAt: now,
	}, nil
}
