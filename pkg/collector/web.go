package collector

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/qry/osmotic/pkg/schema"
)

func init() {
	Register(&WebCollector{})
}

// WebCollector fetches and archives web pages, with optional change detection.
type WebCollector struct {
	Client *http.Client // nil uses a default with 30s timeout
}

func (c *WebCollector) Name() string { return schema.SourceWeb }

func (c *WebCollector) SetClient(client *http.Client) { c.Client = client }

func (c *WebCollector) Validate(config CollectorConfig) error {
	if config.Params["url"] == "" {
		return fmt.Errorf("web collector requires 'url' param")
	}
	return nil
}

func (c *WebCollector) httpClient() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *WebCollector) Collect(ctx context.Context, config CollectorConfig) ([]schema.Item, error) {
	if err := c.Validate(config); err != nil {
		return nil, err
	}

	pageURL := config.Params["url"]
	selector := config.Params["selector"]

	req, err := http.NewRequestWithContext(ctx, "GET", pageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("web: creating request: %w", err)
	}
	req.Header.Set("User-Agent", "osmotic/0.1 (local OSINT toolkit)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("web: fetching %s: %w", pageURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("web: %s returned %d", pageURL, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("web: reading response: %w", err)
	}

	rawHTML := string(body)

	// Extract text content
	content := extractText(rawHTML, selector)

	// Extract page title
	title := extractTitle(rawHTML)
	if title == "" {
		title = pageURL
	}

	now := schema.NowISO()
	sourceID := pageURL
	id := schema.GenerateID(schema.SourceWeb, sourceID)

	items := []schema.Item{
		{
			ID:          id,
			Source:      schema.SourceWeb,
			SourceID:    sourceID,
			SourceURL:   pageURL,
			Content:     content,
			ContentRaw:  rawHTML,
			ContentType: schema.ContentPage,
			Title:       title,
			CollectedAt: now,
			PublishedAt: now,
			Checksum:    schema.ComputeChecksum(content),
		},
	}

	return items, nil
}

// extractText strips HTML tags to produce plain text.
// If selector is provided, it extracts content from the first matching element.
func extractText(html, selector string) string {
	target := html

	// If a selector is provided, try to find the matching element.
	// Simple CSS ID/class selector support without a full parser.
	if selector != "" {
		if extracted := extractBySelector(html, selector); extracted != "" {
			target = extracted
		}
	}

	return stripTags(target)
}

// extractBySelector does basic element extraction by id or class name.
// Supports: #id, .class, or tag name. Not a full CSS selector engine.
func extractBySelector(html, selector string) string {
	var pattern string
	switch {
	case strings.HasPrefix(selector, "#"):
		// ID selector: find element with id="value"
		id := selector[1:]
		pattern = fmt.Sprintf(`(?is)<[^>]+id=["']%s["'][^>]*>(.*?)</`, regexp.QuoteMeta(id))
	case strings.HasPrefix(selector, "."):
		// Class selector: find element with class containing value
		class := selector[1:]
		pattern = fmt.Sprintf(`(?is)<[^>]+class=["'][^"']*%s[^"']*["'][^>]*>(.*?)</`, regexp.QuoteMeta(class))
	default:
		// Tag selector
		pattern = fmt.Sprintf(`(?is)<%s[^>]*>(.*?)</%s>`, regexp.QuoteMeta(selector), regexp.QuoteMeta(selector))
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}

	matches := re.FindStringSubmatch(html)
	if len(matches) >= 2 {
		return matches[1]
	}
	return ""
}

// extractTitle gets the <title> content from HTML.
func extractTitle(html string) string {
	re := regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	matches := re.FindStringSubmatch(html)
	if len(matches) >= 2 {
		return strings.TrimSpace(stripTags(matches[1]))
	}
	return ""
}

// stripTags removes HTML tags and normalizes whitespace.
func stripTags(html string) string {
	// Remove script and style blocks (Go regexp doesn't support backreferences)
	reScript := regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	text := reScript.ReplaceAllString(html, "")
	reStyle := regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	text = reStyle.ReplaceAllString(text, "")

	// Remove all HTML tags
	reTag := regexp.MustCompile(`<[^>]+>`)
	text = reTag.ReplaceAllString(text, " ")

	// Decode common HTML entities
	text = strings.ReplaceAll(text, "&amp;", "&")
	text = strings.ReplaceAll(text, "&lt;", "<")
	text = strings.ReplaceAll(text, "&gt;", ">")
	text = strings.ReplaceAll(text, "&quot;", `"`)
	text = strings.ReplaceAll(text, "&#39;", "'")
	text = strings.ReplaceAll(text, "&apos;", "'")
	text = strings.ReplaceAll(text, "&nbsp;", " ")

	// Normalize whitespace
	reSpace := regexp.MustCompile(`\s+`)
	text = reSpace.ReplaceAllString(text, " ")

	return strings.TrimSpace(text)
}
