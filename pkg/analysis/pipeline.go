package analysis

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/qry/osmotic/pkg/ollama"
	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

// Pass defines a single analysis step.
type Pass interface {
	// Name returns the pass identifier (e.g. "entities", "topics").
	Name() string

	// Analyze runs the pass on a single item and returns the result.
	Analyze(ctx context.Context, item schema.Item, client *ollama.Client) (*schema.Analysis, error)
}

// Pipeline orchestrates multi-pass analysis.
type Pipeline struct {
	passes []Pass
	store  *store.Store
	client *ollama.Client
}

// NewPipeline creates a pipeline with the given passes.
func NewPipeline(s *store.Store, client *ollama.Client, passes ...Pass) *Pipeline {
	return &Pipeline{
		passes: passes,
		store:  s,
		client: client,
	}
}

// PassNames returns the names of all configured passes.
func (p *Pipeline) PassNames() []string {
	names := make([]string, len(p.passes))
	for i, pass := range p.passes {
		names[i] = pass.Name()
	}
	return names
}

// RunItem executes all passes on a single item sequentially.
// Each pass can fail independently without blocking subsequent passes.
func (p *Pipeline) RunItem(ctx context.Context, item schema.Item) error {
	for _, pass := range p.passes {
		result, err := pass.Analyze(ctx, item, p.client)
		if err != nil {
			slog.Warn("analysis pass failed",
				"pass", pass.Name(),
				"item", item.ID,
				"error", err)
			continue
		}

		if err := p.store.SaveAnalysis(ctx, result); err != nil {
			slog.Warn("saving analysis failed",
				"pass", pass.Name(),
				"item", item.ID,
				"error", err)
			continue
		}
	}
	return nil
}

// ProgressFunc is called after each item is processed.
// total is the number of items to process, done is how many are complete.
type ProgressFunc func(passName string, done, total int)

// RunPass runs a specific pass on all unanalyzed items.
// Returns the number of items processed.
func (p *Pipeline) RunPass(ctx context.Context, passName string, source string, limit int) (int, error) {
	return p.RunPassWithProgress(ctx, passName, source, limit, nil)
}

// RunPassWithProgress runs a specific pass with an optional progress callback.
func (p *Pipeline) RunPassWithProgress(ctx context.Context, passName string, source string, limit int, progress ProgressFunc) (int, error) {
	var pass Pass
	for _, pp := range p.passes {
		if pp.Name() == passName {
			pass = pp
			break
		}
	}
	if pass == nil {
		return 0, fmt.Errorf("unknown pass: %q", passName)
	}

	items, err := p.store.UnanalyzedItems(ctx, passName, source, limit)
	if err != nil {
		return 0, fmt.Errorf("fetching unanalyzed items: %w", err)
	}

	total := len(items)
	processed := 0
	for _, item := range items {
		if ctx.Err() != nil {
			break
		}

		result, err := pass.Analyze(ctx, item, p.client)
		if err != nil {
			slog.Warn("analysis pass failed",
				"pass", passName,
				"item", item.ID,
				"error", err)
			processed++
			if progress != nil {
				progress(passName, processed, total)
			}
			continue
		}

		if err := p.store.SaveAnalysis(ctx, result); err != nil {
			slog.Warn("saving analysis failed",
				"pass", passName,
				"item", item.ID,
				"error", err)
			processed++
			if progress != nil {
				progress(passName, processed, total)
			}
			continue
		}
		processed++
		if progress != nil {
			progress(passName, processed, total)
		}
	}

	return processed, nil
}

// RunAll runs all passes on all unanalyzed items.
// Returns total items processed across all passes.
func (p *Pipeline) RunAll(ctx context.Context, source string, limit int) (int, error) {
	total := 0
	for _, pass := range p.passes {
		n, err := p.RunPass(ctx, pass.Name(), source, limit)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
