package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/qry/osmotic/pkg/schema"
)

func init() {
	Register(&HNCollector{})
}

const (
	hnBaseURL    = "https://hacker-news.firebaseio.com/v0"
	hnMaxWorkers = 5
)

// HNCollector fetches stories from Hacker News via the Firebase API.
type HNCollector struct {
	Client *http.Client // nil uses http.DefaultClient
}

func (c *HNCollector) Name() string { return schema.SourceHN }

func (c *HNCollector) SetClient(client *http.Client) { c.Client = client }

func (c *HNCollector) Validate(config CollectorConfig) error {
	stories := config.Params["stories"]
	if stories == "" {
		stories = "topstories"
	}
	switch stories {
	case "topstories", "newstories", "beststories":
		return nil
	default:
		return fmt.Errorf("hn: invalid stories type %q (use topstories, newstories, or beststories)", stories)
	}
}

func (c *HNCollector) httpClient() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return http.DefaultClient
}

func (c *HNCollector) Collect(ctx context.Context, config CollectorConfig) ([]schema.Item, error) {
	if err := c.Validate(config); err != nil {
		return nil, err
	}

	stories := config.Params["stories"]
	if stories == "" {
		stories = "topstories"
	}

	maxItems := config.MaxItems
	if maxItems <= 0 {
		maxItems = 30
	}

	// Fetch story IDs
	storyIDs, err := c.fetchIDs(ctx, stories)
	if err != nil {
		return nil, fmt.Errorf("hn: fetching %s: %w", stories, err)
	}

	if len(storyIDs) > maxItems {
		storyIDs = storyIDs[:maxItems]
	}

	// Fetch items concurrently
	type result struct {
		idx  int
		item *hnItem
		err  error
	}

	results := make([]result, len(storyIDs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, hnMaxWorkers)

	for i, id := range storyIDs {
		wg.Add(1)
		go func(idx, itemID int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			item, err := c.fetchItem(ctx, itemID)
			results[idx] = result{idx: idx, item: item, err: err}
		}(i, id)
	}
	wg.Wait()

	now := schema.NowISO()
	items := make([]schema.Item, 0, len(storyIDs))

	for _, r := range results {
		if r.err != nil || r.item == nil {
			continue
		}
		hi := r.item

		if hi.Deleted || hi.Dead {
			continue
		}

		// Skip items older than Since
		pubTime := time.Unix(hi.Time, 0)
		if !config.Since.IsZero() && pubTime.Before(config.Since) {
			continue
		}

		sourceID := strconv.Itoa(hi.ID)
		sourceURL := fmt.Sprintf("https://news.ycombinator.com/item?id=%d", hi.ID)

		content := hi.Text
		if content == "" && hi.URL != "" {
			content = hi.URL
		}

		contentType := schema.ContentPost
		if hi.Type == "comment" {
			contentType = schema.ContentComment
		}

		parentID := ""
		if hi.Parent > 0 {
			parentID = schema.GenerateID(schema.SourceHN, strconv.Itoa(hi.Parent))
		}

		metadata := ""
		if hi.Score > 0 || hi.Descendants > 0 || hi.URL != "" {
			metadata = marshalJSON(map[string]any{
				"score":       hi.Score,
				"descendants": hi.Descendants,
				"url":         hi.URL,
				"type":        hi.Type,
			})
		}

		id := schema.GenerateID(schema.SourceHN, sourceID)

		items = append(items, schema.Item{
			ID:          id,
			Source:      schema.SourceHN,
			SourceID:    sourceID,
			SourceURL:   sourceURL,
			Author:      hi.By,
			Content:     content,
			ContentType: contentType,
			Title:       hi.Title,
			ParentID:    parentID,
			Metadata:    metadata,
			CollectedAt: now,
			PublishedAt: schema.TimeToISO(pubTime),
			Checksum:    schema.ComputeChecksum(content),
		})
	}

	return items, nil
}

// hnItem is the Firebase API response for a single HN item.
type hnItem struct {
	ID          int    `json:"id"`
	Type        string `json:"type"`
	By          string `json:"by"`
	Time        int64  `json:"time"`
	Text        string `json:"text"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Score       int    `json:"score"`
	Descendants int    `json:"descendants"`
	Parent      int    `json:"parent"`
	Kids        []int  `json:"kids"`
	Deleted     bool   `json:"deleted"`
	Dead        bool   `json:"dead"`
}

func (c *HNCollector) fetchIDs(ctx context.Context, endpoint string) ([]int, error) {
	url := fmt.Sprintf("%s/%s.json", hnBaseURL, endpoint)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hn API returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var ids []int
	if err := json.Unmarshal(body, &ids); err != nil {
		return nil, fmt.Errorf("parsing story IDs: %w", err)
	}
	return ids, nil
}

func (c *HNCollector) fetchItem(ctx context.Context, id int) (*hnItem, error) {
	url := fmt.Sprintf("%s/item/%d.json", hnBaseURL, id)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hn API returned %d for item %d", resp.StatusCode, id)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var item hnItem
	if err := json.Unmarshal(body, &item); err != nil {
		return nil, fmt.Errorf("parsing item %d: %w", id, err)
	}
	return &item, nil
}
