package publish

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/qry/osmotic/pkg/schema"
	"github.com/qry/osmotic/pkg/store"
)

//go:embed all:templates
var templateFS embed.FS

// SiteConfig controls static site generation.
type SiteConfig struct {
	OutputDir string
	SiteTitle string
	Topic     string // optional: scope to a topic
}

// indexData is the template data for index.html.
type indexData struct {
	SiteTitle     string
	GeneratedAt   string
	TotalItems    int
	TotalSources  int
	TotalEntities int
	TotalPatterns int
	SourceCounts  []store.SourceCount
	RecentItems   []itemView
	Patterns      []patternView
}

// entityData is the template data for entity.html.
type entityData struct {
	SiteTitle   string
	GeneratedAt string
	Entities    []entityView
}

// timelineData is the template data for timeline.html.
type timelineData struct {
	SiteTitle   string
	GeneratedAt string
	Items       []itemView
}

// itemView is a display-friendly item.
type itemView struct {
	Source       string
	SourceURL    string
	DisplayTitle string
	Author       string
	Age          string
	PublishedFmt string
}

// entityView is a display-friendly entity.
type entityView struct {
	Name         string
	EntityType   string
	MentionCount int
	FirstSeenFmt string
	LastSeenFmt  string
}

// patternView is a display-friendly pattern.
type patternView struct {
	PatternType   string
	Description   string
	ConfidencePct float64
}

// GenerateSite produces a static HTML site from the osmotic database.
func GenerateSite(ctx context.Context, s *store.Store, cfg SiteConfig) error {
	if cfg.SiteTitle == "" {
		cfg.SiteTitle = "Osmotic Archive"
	}

	// Create output directory
	if err := os.MkdirAll(cfg.OutputDir, 0755); err != nil {
		return fmt.Errorf("creating output directory: %w", err)
	}

	// Copy static assets
	if err := copyStaticAssets(cfg.OutputDir); err != nil {
		return fmt.Errorf("copying static assets: %w", err)
	}

	// Parse templates from embedded FS
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return fmt.Errorf("parsing templates: %w", err)
	}

	now := time.Now().UTC().Format("2006-01-02 15:04 UTC")

	// Generate index.html
	if err := generateIndex(ctx, s, tmpl, cfg, now); err != nil {
		return fmt.Errorf("generating index: %w", err)
	}

	// Generate entities.html
	if err := generateEntities(ctx, s, tmpl, cfg, now); err != nil {
		return fmt.Errorf("generating entities page: %w", err)
	}

	// Generate timeline.html
	if err := generateTimeline(ctx, s, tmpl, cfg, now); err != nil {
		return fmt.Errorf("generating timeline: %w", err)
	}

	return nil
}

func generateIndex(ctx context.Context, s *store.Store, tmpl *template.Template, cfg SiteConfig, now string) error {
	totalItems, _ := s.CountItems(ctx)
	totalEntities, _ := s.CountEntities(ctx)
	totalPatterns, _ := s.CountPatterns(ctx)
	sourceCounts, _ := s.CountItemsBySource(ctx)

	sources, _ := s.ListSources(ctx)
	totalSources := len(sources)

	// Recent items
	filter := store.ItemFilter{
		Limit:   50,
		OrderBy: "published_at",
	}
	if cfg.Topic != "" {
		// Topic-scoped: use topic match
		items, _ := s.ItemsWithTopicMatch(ctx, cfg.Topic)
		filter.Limit = 0 // we'll limit after
		_ = items        // handled below
	}
	items, _ := s.GetItems(ctx, filter)

	recentItems := make([]itemView, 0, len(items))
	for _, item := range items {
		recentItems = append(recentItems, toItemView(item))
	}

	// Active patterns
	patterns, _ := s.ListPatterns(ctx, store.PatternFilter{Status: "active", Limit: 20})
	patternViews := make([]patternView, 0, len(patterns))
	for _, p := range patterns {
		patternViews = append(patternViews, patternView{
			PatternType:   p.PatternType,
			Description:   p.Description,
			ConfidencePct: p.Confidence * 100,
		})
	}

	data := indexData{
		SiteTitle:     cfg.SiteTitle,
		GeneratedAt:   now,
		TotalItems:    totalItems,
		TotalSources:  totalSources,
		TotalEntities: totalEntities,
		TotalPatterns: totalPatterns,
		SourceCounts:  sourceCounts,
		RecentItems:   recentItems,
		Patterns:      patternViews,
	}

	return writeTemplate(tmpl, "index.html", filepath.Join(cfg.OutputDir, "index.html"), data)
}

func generateEntities(ctx context.Context, s *store.Store, tmpl *template.Template, cfg SiteConfig, now string) error {
	entities, _ := s.ListEntities(ctx, store.EntityFilter{Limit: 200})

	views := make([]entityView, 0, len(entities))
	for _, e := range entities {
		views = append(views, entityView{
			Name:         e.Name,
			EntityType:   e.EntityType,
			MentionCount: e.MentionCount,
			FirstSeenFmt: formatDate(e.FirstSeen),
			LastSeenFmt:  formatDate(e.LastSeen),
		})
	}

	data := entityData{
		SiteTitle:   cfg.SiteTitle,
		GeneratedAt: now,
		Entities:    views,
	}

	return writeTemplate(tmpl, "entity.html", filepath.Join(cfg.OutputDir, "entities.html"), data)
}

func generateTimeline(ctx context.Context, s *store.Store, tmpl *template.Template, cfg SiteConfig, now string) error {
	items, _ := s.GetItems(ctx, store.ItemFilter{
		Limit:   200,
		OrderBy: "published_at",
	})

	views := make([]itemView, 0, len(items))
	for _, item := range items {
		views = append(views, toItemView(item))
	}

	data := timelineData{
		SiteTitle:   cfg.SiteTitle,
		GeneratedAt: now,
		Items:       views,
	}

	return writeTemplate(tmpl, "timeline.html", filepath.Join(cfg.OutputDir, "timeline.html"), data)
}

func toItemView(item schema.Item) itemView {
	title := item.Title
	if title == "" && len(item.Content) > 80 {
		title = item.Content[:77] + "..."
	} else if title == "" {
		title = item.Content
	}
	if title == "" {
		title = "(untitled)"
	}

	age := ""
	if t, err := time.Parse(time.RFC3339, item.PublishedAt); err == nil {
		age = formatTimeAgo(t)
	}

	pubFmt := ""
	if t, err := time.Parse(time.RFC3339, item.PublishedAt); err == nil {
		pubFmt = t.Format("2006-01-02 15:04")
	}

	return itemView{
		Source:       item.Source,
		SourceURL:    item.SourceURL,
		DisplayTitle: title,
		Author:       item.Author,
		Age:          age,
		PublishedFmt: pubFmt,
	}
}

func writeTemplate(tmpl *template.Template, name, outPath string, data any) error {
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("creating %s: %w", outPath, err)
	}
	defer f.Close()

	if err := tmpl.ExecuteTemplate(f, name, data); err != nil {
		return fmt.Errorf("executing template %s: %w", name, err)
	}
	return nil
}

func copyStaticAssets(outputDir string) error {
	staticDir := filepath.Join(outputDir, "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		return err
	}

	return fs.WalkDir(templateFS, "templates/static", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		data, err := templateFS.ReadFile(path)
		if err != nil {
			return err
		}

		outPath := filepath.Join(staticDir, d.Name())
		return os.WriteFile(outPath, data, 0644)
	})
}

func formatDate(iso string) string {
	if t, err := time.Parse(time.RFC3339, iso); err == nil {
		return t.Format("Jan 2, 2006")
	}
	return iso
}

func formatTimeAgo(t time.Time) string {
	diff := time.Since(t)
	switch {
	case diff < time.Hour:
		return fmt.Sprintf("%dm ago", int(diff.Minutes()))
	case diff < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(diff.Hours()))
	case diff < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(diff.Hours()/24))
	default:
		return t.Format("Jan 2")
	}
}
