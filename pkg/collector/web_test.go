package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebCollector_Validate(t *testing.T) {
	c := &WebCollector{}

	if err := c.Validate(CollectorConfig{Params: map[string]string{}}); err == nil {
		t.Error("expected error for missing url")
	}

	if err := c.Validate(CollectorConfig{Params: map[string]string{"url": "https://example.com"}}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestWebCollector_Collect(t *testing.T) {
	html := `<!DOCTYPE html>
<html>
<head><title>Test Page</title></head>
<body>
<h1>Hello World</h1>
<p>This is some content on the page.</p>
<script>var x = 1;</script>
</body>
</html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(html))
	}))
	defer srv.Close()

	c := &WebCollector{Client: srv.Client()}

	items, err := c.Collect(context.Background(), CollectorConfig{
		Params: map[string]string{"url": srv.URL},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}

	item := items[0]

	if item.Title != "Test Page" {
		t.Errorf("expected title 'Test Page', got %q", item.Title)
	}
	if item.Source != "web" {
		t.Errorf("expected source 'web', got %q", item.Source)
	}
	if item.ContentType != "page" {
		t.Errorf("expected content_type 'page', got %q", item.ContentType)
	}
	if !strings.Contains(item.Content, "Hello World") {
		t.Error("content should contain 'Hello World'")
	}
	if !strings.Contains(item.Content, "some content on the page") {
		t.Error("content should contain paragraph text")
	}
	// Script content should be stripped
	if strings.Contains(item.Content, "var x") {
		t.Error("content should not contain script content")
	}
	// Raw HTML preserved
	if !strings.Contains(item.ContentRaw, "<h1>") {
		t.Error("content_raw should contain original HTML")
	}
	if item.Checksum == "" {
		t.Error("expected non-empty checksum")
	}
}

func TestWebCollector_WithSelector(t *testing.T) {
	html := `<!DOCTYPE html>
<html>
<head><title>Page with Sections</title></head>
<body>
<div id="nav">Navigation here</div>
<div id="content"><p>The important content lives here.</p></div>
<div id="footer">Footer stuff</div>
</body>
</html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(html))
	}))
	defer srv.Close()

	c := &WebCollector{Client: srv.Client()}

	items, err := c.Collect(context.Background(), CollectorConfig{
		Params: map[string]string{"url": srv.URL, "selector": "#content"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}

	content := items[0].Content
	if !strings.Contains(content, "important content") {
		t.Errorf("expected content from #content div, got %q", content)
	}
	// Should NOT contain nav/footer content
	if strings.Contains(content, "Navigation") {
		t.Error("content should not contain nav text when selector is used")
	}
}

func TestWebCollector_ClassSelector(t *testing.T) {
	html := `<html><body>
<div class="sidebar">Side content</div>
<article class="main-content"><p>Article body text.</p></article>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(html))
	}))
	defer srv.Close()

	c := &WebCollector{Client: srv.Client()}

	items, err := c.Collect(context.Background(), CollectorConfig{
		Params: map[string]string{"url": srv.URL, "selector": ".main-content"},
	})
	if err != nil {
		t.Fatal(err)
	}

	content := items[0].Content
	if !strings.Contains(content, "Article body text") {
		t.Errorf("expected article content, got %q", content)
	}
}

func TestWebCollector_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := &WebCollector{Client: srv.Client()}

	_, err := c.Collect(context.Background(), CollectorConfig{
		Params: map[string]string{"url": srv.URL},
	})
	if err == nil {
		t.Fatal("expected error for 404")
	}
}

func TestStripTags(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"<p>hello</p>", "hello"},
		{"<script>evil()</script>text", "text"},
		{"a &amp; b", "a & b"},
		{"multi\n  space", "multi space"},
		{"<style>.x{color:red}</style>visible", "visible"},
	}
	for _, tt := range tests {
		got := stripTags(tt.input)
		if got != tt.want {
			t.Errorf("stripTags(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestExtractTitle(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{`<title>My Page</title>`, "My Page"},
		{`<TITLE>Case Insensitive</TITLE>`, "Case Insensitive"},
		{`no title here`, ""},
		{`<title>  Whitespace  </title>`, "Whitespace"},
	}
	for _, tt := range tests {
		got := extractTitle(tt.input)
		if got != tt.want {
			t.Errorf("extractTitle(...) = %q, want %q", got, tt.want)
		}
	}
}
