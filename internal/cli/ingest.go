package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/qry/osmotic/pkg/collector"
)

// RunIngest handles the `osmotic ingest` command.
func RunIngest(args []string) {
	params := parseFlags(args)
	filePath := params["file"]
	recursive := params["recursive"]

	if filePath == "" {
		fmt.Fprintln(os.Stderr, "Error: --file is required")
		fmt.Fprintln(os.Stderr, "Usage: osmotic ingest --file=document.pdf")
		fmt.Fprintln(os.Stderr, "       osmotic ingest --file=corpus/ --recursive")
		os.Exit(1)
	}

	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	// Resolve to absolute path
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving path: %v\n", err)
		os.Exit(1)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	recStr := "false"
	if recursive == "true" || recursive == "" && info.IsDir() {
		recStr = "true"
	}

	c, err := collector.Get("document")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()

	if info.IsDir() {
		fmt.Printf("Ingesting directory: %s\n", absPath)
	} else {
		fmt.Printf("Ingesting file: %s\n", absPath)
	}

	items, err := c.Collect(ctx, collector.CollectorConfig{
		Params: map[string]string{
			"path":      absPath,
			"recursive": recStr,
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(items) == 0 {
		fmt.Println("No files ingested.")
		return
	}

	n, err := s.SaveItems(ctx, items)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error saving items: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Ingested %d items\n", n)
}
