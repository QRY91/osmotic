package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/qry/osmotic/pkg/schema"
)

func init() {
	Register(&RedditCollector{})
}

// RedditCollector fetches posts from Reddit subreddits via the JSON API.
type RedditCollector struct {
	Client *http.Client // nil uses a default with 30s timeout
}

func (c *RedditCollector) Name() string { return schema.SourceReddit }

func (c *RedditCollector) SetClient(client *http.Client) { c.Client = client }

func (c *RedditCollector) Validate(config CollectorConfig) error {
	if config.Params["subreddit"] == "" {
		return fmt.Errorf("reddit collector requires 'subreddit' param")
	}
	sort := config.Params["sort"]
	if sort == "" {
		sort = "hot"
	}
	switch sort {
	case "hot", "new", "rising", "top":
		return nil
	default:
		return fmt.Errorf("reddit: invalid sort %q (use hot, new, rising, or top)", sort)
	}
}

func (c *RedditCollector) httpClient() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *RedditCollector) Collect(ctx context.Context, config CollectorConfig) ([]schema.Item, error) {
	if err := c.Validate(config); err != nil {
		return nil, err
	}

	subreddit := config.Params["subreddit"]
	sort := config.Params["sort"]
	if sort == "" {
		sort = "hot"
	}

	maxItems := config.MaxItems
	if maxItems <= 0 {
		maxItems = 25
	}

	url := fmt.Sprintf("https://www.reddit.com/r/%s/%s.json?limit=%d&raw_json=1",
		subreddit, sort, maxItems)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	// Reddit requires a descriptive User-Agent for API access
	req.Header.Set("User-Agent", "osmotic/0.1 (local OSINT toolkit; +https://github.com/qry/osmotic)")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("reddit: fetching r/%s: %w", subreddit, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("reddit: rate limited or forbidden (status %d) — try again later", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("reddit: API returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reddit: reading response: %w", err)
	}

	var listing redditListing
	if err := json.Unmarshal(body, &listing); err != nil {
		return nil, fmt.Errorf("reddit: parsing response: %w", err)
	}

	now := schema.NowISO()
	items := make([]schema.Item, 0, len(listing.Data.Children))

	for _, child := range listing.Data.Children {
		post := child.Data

		// Skip stickied/pinned posts unless explicitly wanted
		if post.Stickied {
			continue
		}

		publishedAt := schema.TimeToISO(time.Unix(int64(post.CreatedUTC), 0))

		// Skip items older than Since
		if !config.Since.IsZero() {
			pubTime := time.Unix(int64(post.CreatedUTC), 0)
			if pubTime.Before(config.Since) {
				continue
			}
		}

		content := post.SelfText
		if content == "" && post.URL != "" {
			content = post.URL
		}

		contentType := schema.ContentPost
		if post.IsSelf {
			contentType = schema.ContentPost
		} else {
			contentType = schema.ContentArticle // link post
		}

		authorMeta := marshalJSON(map[string]any{
			"is_self":       post.IsSelf,
			"score":         post.Score,
			"upvote_ratio":  post.UpvoteRatio,
			"num_comments":  post.NumComments,
			"over_18":       post.Over18,
			"post_hint":     post.PostHint,
		})

		tags := marshalJSON([]string{"r/" + post.Subreddit, post.LinkFlairText})

		metadata := marshalJSON(map[string]any{
			"domain":       post.Domain,
			"permalink":    post.Permalink,
			"thumbnail":    post.Thumbnail,
			"url":          post.URL,
			"is_video":     post.IsVideo,
		})

		sourceID := post.Name // reddit fullname like "t3_abc123"
		id := schema.GenerateID(schema.SourceReddit, sourceID)

		items = append(items, schema.Item{
			ID:          id,
			Source:      schema.SourceReddit,
			SourceID:    sourceID,
			SourceURL:   "https://www.reddit.com" + post.Permalink,
			Author:      post.Author,
			AuthorMeta:  authorMeta,
			Content:     content,
			ContentRaw:  post.SelfTextHTML,
			ContentType: contentType,
			Title:       post.Title,
			Tags:        tags,
			Metadata:    metadata,
			CollectedAt: now,
			PublishedAt: publishedAt,
			Checksum:    schema.ComputeChecksum(content),
		})

		if len(items) >= maxItems {
			break
		}
	}

	return items, nil
}

// Reddit JSON API structures

type redditListing struct {
	Data struct {
		Children []redditChild `json:"children"`
		After    string        `json:"after"`
	} `json:"data"`
}

type redditChild struct {
	Kind string     `json:"kind"`
	Data redditPost `json:"data"`
}

type redditPost struct {
	Name          string  `json:"name"` // fullname: t3_xxxxx
	ID            string  `json:"id"`
	Subreddit     string  `json:"subreddit"`
	Title         string  `json:"title"`
	Author        string  `json:"author"`
	SelfText      string  `json:"selftext"`
	SelfTextHTML  string  `json:"selftext_html"`
	URL           string  `json:"url"`
	Domain        string  `json:"domain"`
	Permalink     string  `json:"permalink"`
	Score         int     `json:"score"`
	UpvoteRatio   float64 `json:"upvote_ratio"`
	NumComments   int     `json:"num_comments"`
	CreatedUTC    float64 `json:"created_utc"`
	IsSelf        bool    `json:"is_self"`
	Over18        bool    `json:"over_18"`
	Stickied      bool    `json:"stickied"`
	IsVideo       bool    `json:"is_video"`
	Thumbnail     string  `json:"thumbnail"`
	PostHint      string  `json:"post_hint"`
	LinkFlairText string  `json:"link_flair_text"`
}
