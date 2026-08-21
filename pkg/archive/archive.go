package archive

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/qry/osmotic/pkg/schema"
)

// ArchiveResult holds the outcome of archiving an item.
type ArchiveResult struct {
	Path       string // relative path within archive dir (e.g. "2026/02/04/a1b2c3d4.html")
	ArchivedAt string // ISO 8601
	WaybackURL string // if submitted to Wayback Machine
}

// Archiver saves HTML snapshots to local flat files.
type Archiver struct {
	Dir    string       // base archive directory
	Client *http.Client // proxy-aware HTTP client
}

// New creates an Archiver with the given directory and HTTP client.
func New(dir string, client *http.Client) *Archiver {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &Archiver{Dir: dir, Client: client}
}

// Archive fetches the item's source URL and saves the HTML to disk.
// Returns the relative archive path. Skips items without a source URL.
func (a *Archiver) Archive(ctx context.Context, item schema.Item) (ArchiveResult, error) {
	if item.SourceURL == "" {
		return ArchiveResult{}, fmt.Errorf("item %s has no source URL", item.ID)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, item.SourceURL, nil)
	if err != nil {
		return ArchiveResult{}, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("User-Agent", "osmotic/1.0 (archiver)")

	resp, err := a.Client.Do(req)
	if err != nil {
		return ArchiveResult{}, fmt.Errorf("fetching %s: %w", item.SourceURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ArchiveResult{}, fmt.Errorf("HTTP %d for %s", resp.StatusCode, item.SourceURL)
	}

	// Read body with a 5MB limit
	body, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	if err != nil {
		return ArchiveResult{}, fmt.Errorf("reading body: %w", err)
	}

	now := time.Now().UTC()
	relPath := filepath.Join(
		fmt.Sprintf("%04d", now.Year()),
		fmt.Sprintf("%02d", now.Month()),
		fmt.Sprintf("%02d", now.Day()),
		item.ID+".html",
	)

	absPath := filepath.Join(a.Dir, relPath)
	if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
		return ArchiveResult{}, fmt.Errorf("creating archive dir: %w", err)
	}

	if err := os.WriteFile(absPath, body, 0644); err != nil {
		return ArchiveResult{}, fmt.Errorf("writing archive file: %w", err)
	}

	return ArchiveResult{
		Path:       relPath,
		ArchivedAt: schema.TimeToISO(now),
	}, nil
}

// SubmitWayback submits a URL to the Internet Archive's Save Page Now API.
// Returns the Wayback URL on success, or empty string on failure (non-fatal).
func (a *Archiver) SubmitWayback(ctx context.Context, url string) (string, error) {
	saveURL := "https://web.archive.org/save/" + url

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, saveURL, nil)
	if err != nil {
		return "", fmt.Errorf("creating wayback request: %w", err)
	}
	req.Header.Set("User-Agent", "osmotic/1.0 (wayback)")

	resp, err := a.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("wayback request failed: %w", err)
	}
	defer resp.Body.Close()

	// The Wayback Machine returns a Content-Location header with the archived URL
	loc := resp.Header.Get("Content-Location")
	if loc != "" {
		return "https://web.archive.org" + loc, nil
	}

	// Also check Location header (redirects)
	loc = resp.Header.Get("Location")
	if loc != "" {
		return loc, nil
	}

	// If no header, construct a plausible URL but note it may not be ready
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusFound {
		return saveURL, nil
	}

	return "", fmt.Errorf("wayback returned HTTP %d", resp.StatusCode)
}

// IsArchived checks if an item has already been archived by looking at its metadata.
func IsArchived(item schema.Item) bool {
	if item.Metadata == "" {
		return false
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(item.Metadata), &meta); err != nil {
		return false
	}
	_, ok := meta["archive_path"]
	return ok
}

// MergeArchiveMetadata merges archive result into existing item metadata JSON.
func MergeArchiveMetadata(existingMeta string, result ArchiveResult) (string, error) {
	meta := make(map[string]any)
	if existingMeta != "" {
		if err := json.Unmarshal([]byte(existingMeta), &meta); err != nil {
			// If metadata isn't valid JSON, start fresh
			meta = make(map[string]any)
		}
	}

	meta["archive_path"] = result.Path
	meta["archived_at"] = result.ArchivedAt
	if result.WaybackURL != "" {
		meta["wayback_url"] = result.WaybackURL
	}

	out, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// DiskUsage returns the total size in bytes of the archive directory.
func DiskUsage(dir string) (int64, error) {
	var total int64
	err := filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // skip errors
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// FileCount returns the number of HTML files in the archive directory.
func FileCount(dir string) (int, error) {
	var count int
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && filepath.Ext(path) == ".html" {
			count++
		}
		return nil
	})
	return count, err
}
