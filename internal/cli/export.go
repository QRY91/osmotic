package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/qry/osmotic/pkg/export"
)

// RunExport handles the `osmotic export` command.
func RunExport(args []string) {
	params := parseFlags(args)
	format := params["format"]
	output := params["output"]
	source := params["source"]

	if format == "" {
		fmt.Fprintln(os.Stderr, "Error: --format is required")
		fmt.Fprintln(os.Stderr, "Usage: osmotic export --format=csv --output=data.csv")
		fmt.Fprintln(os.Stderr, "Formats: csv, json, sqlite, gephi")
		os.Exit(1)
	}
	if output == "" {
		fmt.Fprintln(os.Stderr, "Error: --output is required")
		os.Exit(1)
	}

	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	ctx := context.Background()

	cfg := export.Config{
		Format: export.Format(format),
		Output: output,
		Source: source,
	}

	fmt.Printf("Exporting %s to %s...\n", format, output)
	if err := export.Run(ctx, s, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Export complete.")
}
