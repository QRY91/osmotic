package cli

import (
	"fmt"
	"time"

	"github.com/qry/osmotic/internal/config"
	"github.com/qry/osmotic/pkg/store"
)

// LoadConfigAndStore opens the config and database.
func LoadConfigAndStore() (*config.Config, *store.Store, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}

	s, err := store.New(cfg.Database.Path)
	if err != nil {
		return nil, nil, fmt.Errorf("opening database: %w", err)
	}

	return cfg, s, nil
}

// FormatTimeAgo returns a human-friendly relative time string.
func FormatTimeAgo(t time.Time) string {
	now := time.Now()
	diff := now.Sub(t)

	switch {
	case diff < time.Minute:
		return "just now"
	case diff < time.Hour:
		mins := int(diff.Minutes())
		if mins == 1 {
			return "1m ago"
		}
		return fmt.Sprintf("%dm ago", mins)
	case diff < 24*time.Hour:
		hours := int(diff.Hours())
		if hours == 1 {
			return "1h ago"
		}
		return fmt.Sprintf("%dh ago", hours)
	case diff < 7*24*time.Hour:
		days := int(diff.Hours() / 24)
		if days == 1 {
			return "yesterday"
		}
		return fmt.Sprintf("%dd ago", days)
	default:
		return t.Format("Jan 2")
	}
}

// ParseISO parses an ISO 8601 / RFC 3339 timestamp string.
func ParseISO(s string) (time.Time, error) {
	return time.Parse(time.RFC3339, s)
}

// parseIntFlag reads an integer from a flag map, returning a default if missing or invalid.
func parseIntFlag(flags map[string]string, key string, defaultVal int) int {
	v, ok := flags[key]
	if !ok {
		return defaultVal
	}
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' {
			return defaultVal
		}
		n = n*10 + int(c-'0')
	}
	return n
}
