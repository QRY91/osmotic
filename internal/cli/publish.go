package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/qry/osmotic/pkg/publish"
)

// RunPublish handles the `osmotic publish` command.
func RunPublish(args []string) {
	params := parseFlags(args)
	outputDir := params["output"]
	topic := params["topic"]

	cfg, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	siteCfg := publish.SiteConfig{
		OutputDir: cfg.Publish.OutputDir,
		SiteTitle: cfg.Publish.SiteTitle,
		Topic:     topic,
	}
	if outputDir != "" {
		siteCfg.OutputDir = outputDir
	}

	ctx := context.Background()

	fmt.Printf("Generating static site in %s...\n", siteCfg.OutputDir)
	if err := publish.GenerateSite(ctx, s, siteCfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Site generated: %s/index.html\n", siteCfg.OutputDir)
}
