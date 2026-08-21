package schema

import (
	"crypto/sha256"
	"fmt"
	"time"
)

// Source type constants.
const (
	SourceReddit   = "reddit"
	SourceHN       = "hn"
	SourceX        = "x"
	SourceYouTube  = "youtube"
	SourceRSS      = "rss"
	SourceDocument = "document"
	SourceWeb      = "web"
)

// Content type constants.
const (
	ContentPost            = "post"
	ContentComment         = "comment"
	ContentArticle         = "article"
	ContentVideoTranscript = "video_transcript"
	ContentDocument        = "document"
	ContentPage            = "page"
)

// Item is the universal content record — every piece of content from any
// platform gets normalized into this shape.
type Item struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	SourceID    string `json:"source_id"`
	SourceURL   string `json:"source_url,omitempty"`
	Author      string `json:"author,omitempty"`
	AuthorMeta  string `json:"author_meta,omitempty"`  // JSON
	Content     string `json:"content,omitempty"`
	ContentRaw  string `json:"content_raw,omitempty"`
	ContentType string `json:"content_type"`
	Title       string `json:"title,omitempty"`
	ParentID    string `json:"parent_id,omitempty"`
	Tags        string `json:"tags,omitempty"`     // JSON array
	Metadata    string `json:"metadata,omitempty"` // JSON
	CollectedAt string `json:"collected_at"`
	PublishedAt string `json:"published_at,omitempty"`
	Checksum    string `json:"checksum"`
}

// Source represents a monitored collection source.
type Source struct {
	ID                      int    `json:"id"`
	SourceType              string `json:"source_type"`
	Config                  string `json:"config"` // JSON
	Enabled                 bool   `json:"enabled"`
	LastCollected           string `json:"last_collected,omitempty"`
	CollectIntervalMinutes  int    `json:"collect_interval_minutes"`
}

// GenerateID produces a deterministic 16-char hex ID from source + source_id.
func GenerateID(source, sourceID string) string {
	h := sha256.Sum256([]byte(source + ":" + sourceID))
	return fmt.Sprintf("%x", h[:8])
}

// ComputeChecksum returns the sha256 hex digest of content, for dedup and
// change detection.
func ComputeChecksum(content string) string {
	h := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", h)
}

// NowISO returns the current time as an ISO 8601 / RFC 3339 UTC string.
func NowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// TimeToISO formats a time.Time as ISO 8601 UTC.
func TimeToISO(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
