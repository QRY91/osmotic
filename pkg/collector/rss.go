package collector

import (
	"context"
	"fmt"

	"github.com/mmcdole/gofeed"
	"github.com/qry/osmotic/pkg/schema"
)

func init() {
	Register(&RSSCollector{})
}

// RSSCollector fetches items from RSS/Atom feeds.
type RSSCollector struct{}

func (c *RSSCollector) Name() string { return schema.SourceRSS }

func (c *RSSCollector) Validate(config CollectorConfig) error {
	if config.Params["url"] == "" {
		return fmt.Errorf("rss collector requires 'url' param")
	}
	return nil
}

func (c *RSSCollector) Collect(ctx context.Context, config CollectorConfig) ([]schema.Item, error) {
	if err := c.Validate(config); err != nil {
		return nil, err
	}

	feedURL := config.Params["url"]

	fp := gofeed.NewParser()
	feed, err := fp.ParseURLWithContext(feedURL, ctx)
	if err != nil {
		return nil, fmt.Errorf("parsing feed %s: %w", feedURL, err)
	}

	now := schema.NowISO()
	items := make([]schema.Item, 0, len(feed.Items))

	for _, entry := range feed.Items {
		// Date fallback: PublishedParsed → UpdatedParsed → now
		publishedAt := now
		if entry.PublishedParsed != nil {
			publishedAt = schema.TimeToISO(*entry.PublishedParsed)
		} else if entry.UpdatedParsed != nil {
			publishedAt = schema.TimeToISO(*entry.UpdatedParsed)
		}

		// Skip items older than Since
		if !config.Since.IsZero() {
			var pubTime string
			if entry.PublishedParsed != nil {
				pubTime = schema.TimeToISO(*entry.PublishedParsed)
			} else if entry.UpdatedParsed != nil {
				pubTime = schema.TimeToISO(*entry.UpdatedParsed)
			}
			if pubTime != "" && pubTime < schema.TimeToISO(config.Since) {
				continue
			}
		}

		// ID: GUID → Link
		sourceID := entry.GUID
		if sourceID == "" {
			sourceID = entry.Link
		}
		if sourceID == "" {
			continue // skip items with no identifier
		}

		content := entry.Content
		if content == "" {
			content = entry.Description
		}

		author := ""
		if entry.Author != nil {
			author = entry.Author.Name
		}

		tags := ""
		if len(entry.Categories) > 0 {
			tags = marshalJSON(entry.Categories)
		}

		id := schema.GenerateID(schema.SourceRSS, sourceID)

		items = append(items, schema.Item{
			ID:          id,
			Source:      schema.SourceRSS,
			SourceID:    sourceID,
			SourceURL:   entry.Link,
			Author:      author,
			Content:     content,
			ContentRaw:  entry.Content,
			ContentType: schema.ContentArticle,
			Title:       entry.Title,
			Tags:        tags,
			CollectedAt: now,
			PublishedAt: publishedAt,
			Checksum:    schema.ComputeChecksum(content),
		})

		if config.MaxItems > 0 && len(items) >= config.MaxItems {
			break
		}
	}

	return items, nil
}
