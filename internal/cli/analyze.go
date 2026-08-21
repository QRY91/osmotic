package cli

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/qry/osmotic/pkg/analysis"
	"github.com/qry/osmotic/pkg/ollama"
)

// RunAnalyze handles the `osmotic analyze` command.
func RunAnalyze(args []string) {
	params := parseFlags(args)
	passFilter := params["pass"]
	sourceFilter := params["source"]
	limit := parseIntFlag(params, "limit", 0)

	cfg, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	client := ollama.New(cfg.Ollama.BaseURL, cfg.Ollama.Model)

	entityPass := &analysis.EntityPass{Store: s}
	topicsPass := &analysis.TopicsPass{}
	correlationPass := &analysis.CorrelationPass{Store: s}
	confidencePass := &analysis.ConfidencePass{Store: s}

	pipeline := analysis.NewPipeline(s, client,
		entityPass, topicsPass, correlationPass, confidencePass)

	ctx := context.Background()
	start := time.Now()
	totalProcessed := 0

	progress := func(passName string, done, total int) {
		fmt.Fprintf(os.Stderr, "\r  pass: %s [%d/%d]", passName, done, total)
	}

	if passFilter != "" {
		fmt.Printf("Running %s pass...\n", passFilter)
		n, err := pipeline.RunPassWithProgress(ctx, passFilter, sourceFilter, limit, progress)
		if err != nil {
			fmt.Fprintf(os.Stderr, "\nError: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "\n")
		totalProcessed = n
		fmt.Printf("Analyzed %d items\n", n)
	} else {
		fmt.Println("Running analysis pipeline...")
		for _, name := range pipeline.PassNames() {
			n, err := pipeline.RunPassWithProgress(ctx, name, sourceFilter, limit, progress)
			if err != nil {
				fmt.Fprintf(os.Stderr, "\n  %s: error: %v\n", name, err)
				continue
			}
			fmt.Fprintf(os.Stderr, "\r")
			fmt.Printf("  pass: %s — %d items\n", name, n)
			totalProcessed += n
		}
	}

	elapsed := time.Since(start).Round(time.Second)
	fmt.Printf("\nDone. %d items analyzed in %v.\n", totalProcessed, elapsed)

	// Try to bark via beeep if doggowoof's dependency is available.
	// We shell out instead of importing to keep osmotic's deps clean.
	if totalProcessed > 0 {
		notifyDone(totalProcessed, elapsed)
	}
}

func notifyDone(items int, elapsed time.Duration) {
	// Use notify-send on Linux (no extra dependency needed)
	cmd := fmt.Sprintf("notify-send 'osmotic analyze' '%d items analyzed in %v' 2>/dev/null", items, elapsed)
	runShellQuiet(cmd)
}

func runShellQuiet(cmd string) {
	// Fire and forget — don't fail if notifications aren't available
	proc := &os.ProcAttr{
		Files: []*os.File{os.Stdin, nil, nil},
	}
	p, err := os.StartProcess("/bin/sh", []string{"sh", "-c", cmd}, proc)
	if err != nil {
		return
	}
	p.Release()
}
