package collector

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/qry/osmotic/pkg/schema"
)

// CollectorConfig holds source-specific configuration.
type CollectorConfig struct {
	MaxItems int
	Since    time.Time
	Params   map[string]string
}

// Collector defines how a platform adapter works.
type Collector interface {
	// Name returns the source identifier (e.g. "rss", "hn").
	Name() string

	// Collect fetches items from the source and returns normalized Items.
	Collect(ctx context.Context, config CollectorConfig) ([]schema.Item, error)

	// Validate checks whether the config is valid for this collector.
	Validate(config CollectorConfig) error
}

// registry holds all registered collectors.
var (
	registryMu  sync.RWMutex
	registry    = make(map[string]Collector)
)

// Register adds a collector to the global registry. Called from init() in
// each collector implementation.
func Register(c Collector) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[c.Name()] = c
}

// Get returns a collector by name, or an error if not found.
func Get(name string) (Collector, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	c, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown collector: %q", name)
	}
	return c, nil
}

// List returns the names of all registered collectors.
func List() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	return names
}
