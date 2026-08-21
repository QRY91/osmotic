package collector

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/qry/osmotic/pkg/schema"
)

func init() {
	Register(&DocumentCollector{})
}

// DocumentCollector ingests local files (PDF, text, CSV, JSON, HTML, markdown)
// into the data lake.
type DocumentCollector struct{}

func (c *DocumentCollector) Name() string { return schema.SourceDocument }

func (c *DocumentCollector) Validate(config CollectorConfig) error {
	if config.Params["path"] == "" {
		return fmt.Errorf("document collector requires 'path' param")
	}
	return nil
}

func (c *DocumentCollector) Collect(ctx context.Context, config CollectorConfig) ([]schema.Item, error) {
	if err := c.Validate(config); err != nil {
		return nil, err
	}

	path := config.Params["path"]
	recursive := config.Params["recursive"] == "true"

	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("document: stat %s: %w", path, err)
	}

	if !info.IsDir() {
		item, err := c.processFile(ctx, path)
		if err != nil {
			return nil, err
		}
		return []schema.Item{*item}, nil
	}

	// Directory: walk and process each file
	var items []schema.Item
	walkFn := func(filePath string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip errors
		}
		if d.IsDir() {
			// Skip hidden directories
			if strings.HasPrefix(d.Name(), ".") && filePath != path {
				return filepath.SkipDir
			}
			if !recursive && filePath != path {
				return filepath.SkipDir
			}
			return nil
		}
		// Skip hidden files
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}

		if !isSupportedFile(d.Name()) {
			return nil
		}

		item, err := c.processFile(ctx, filePath)
		if err != nil {
			return nil // skip files that fail
		}
		items = append(items, *item)

		if config.MaxItems > 0 && len(items) >= config.MaxItems {
			return filepath.SkipAll
		}
		return nil
	}

	if err := filepath.WalkDir(path, walkFn); err != nil {
		return nil, fmt.Errorf("document: walking %s: %w", path, err)
	}

	return items, nil
}

func (c *DocumentCollector) processFile(ctx context.Context, path string) (*schema.Item, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}

	ext := strings.ToLower(filepath.Ext(absPath))
	var content string

	switch ext {
	case ".pdf":
		content, err = extractPDF(ctx, absPath)
	case ".txt", ".md", ".markdown":
		content, err = readTextFile(absPath)
	case ".csv":
		content, err = readCSV(absPath)
	case ".json":
		content, err = readJSONFile(absPath)
	case ".html", ".htm":
		content, err = readTextFile(absPath) // store raw HTML as content
	default:
		// Try reading as plain text
		content, err = readTextFile(absPath)
	}

	if err != nil {
		return nil, fmt.Errorf("processing %s: %w", absPath, err)
	}

	if content == "" {
		return nil, fmt.Errorf("no content extracted from %s", absPath)
	}

	// Deterministic source ID from file path hash
	sourceID := filePathHash(absPath)
	now := schema.NowISO()

	info, _ := os.Stat(absPath)
	publishedAt := now
	if info != nil {
		publishedAt = schema.TimeToISO(info.ModTime())
	}

	contentType := schema.ContentDocument
	title := filepath.Base(absPath)

	metadata := marshalJSON(map[string]any{
		"path":      absPath,
		"extension": ext,
		"size":      fileSize(absPath),
	})

	id := schema.GenerateID(schema.SourceDocument, sourceID)

	return &schema.Item{
		ID:          id,
		Source:      schema.SourceDocument,
		SourceID:    sourceID,
		SourceURL:   "file://" + absPath,
		Content:     content,
		ContentType: contentType,
		Title:       title,
		Metadata:    metadata,
		CollectedAt: now,
		PublishedAt: publishedAt,
		Checksum:    schema.ComputeChecksum(content),
	}, nil
}

// extractPDF tries pdftotext first, then falls back to tesseract OCR.
func extractPDF(ctx context.Context, path string) (string, error) {
	// Try pdftotext first
	if text, err := runCommand(ctx, "pdftotext", "-layout", path, "-"); err == nil && strings.TrimSpace(text) != "" {
		return text, nil
	}

	// Fall back to tesseract (for scanned PDFs)
	if text, err := runCommand(ctx, "tesseract", path, "stdout"); err == nil && strings.TrimSpace(text) != "" {
		return text, nil
	}

	return "", fmt.Errorf("pdf extraction failed — install pdftotext (poppler-utils) or tesseract")
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func readTextFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func readCSV(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	var lines []string
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		lines = append(lines, strings.Join(record, " | "))
	}
	return strings.Join(lines, "\n"), nil
}

func readJSONFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	// Pretty-print JSON for readability
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		// Not valid JSON — return raw
		return string(data), nil
	}

	pretty, err := json.MarshalIndent(parsed, "", "  ")
	if err != nil {
		return string(data), nil
	}
	return string(pretty), nil
}

func isSupportedFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".pdf", ".txt", ".md", ".markdown", ".csv", ".json", ".html", ".htm":
		return true
	}
	return false
}

func filePathHash(path string) string {
	h := sha256.Sum256([]byte(path))
	return fmt.Sprintf("%x", h[:8])
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}
