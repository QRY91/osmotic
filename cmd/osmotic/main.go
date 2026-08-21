package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/qry/osmotic/internal/cli"

	// Register collectors
	_ "github.com/qry/osmotic/pkg/collector"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelWarn,
	})))

	if len(os.Args) < 2 {
		printHelp()
		return
	}

	switch os.Args[1] {
	case "init":
		cli.RunInit()
	case "sources":
		cli.RunSources(os.Args[2:])
	case "collect":
		cli.RunCollect(os.Args[2:])
	case "ingest":
		cli.RunIngest(os.Args[2:])
	case "analyze":
		cli.RunAnalyze(os.Args[2:])
	case "entities":
		cli.RunEntities(os.Args[2:])
	case "deep":
		cli.RunDeep(os.Args[2:])
	case "publish":
		cli.RunPublish(os.Args[2:])
	case "export":
		cli.RunExport(os.Args[2:])
	case "archive":
		cli.RunArchive(os.Args[2:])
	case "status":
		cli.RunStatus(os.Args[2:])
	case "help", "-h", "--help":
		printHelp()
	case "version", "--version":
		fmt.Println("osmotic v0.5.0")
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printHelp()
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Println(`osmotic — local-first OSINT toolkit

Usage:
  osmotic init                          Create config and database
  osmotic sources list                  List configured sources
  osmotic sources add --type=rss --url=URL          Add RSS source
  osmotic sources add --type=hn --stories=topstories  Add HN source
  osmotic sources add --type=reddit --subreddit=NAME  Add Reddit source
  osmotic sources add --type=web --url=URL             Add web page monitor
  osmotic sources enable <id>           Enable a source
  osmotic sources disable <id>          Disable a source
  osmotic sources remove <id>           Remove a source
  osmotic collect [--source=X]          Collect from sources
  osmotic ingest --file=PATH            Ingest local files or directories
  osmotic analyze [--pass=X] [--source=X]  Run LLM analysis pipeline
  osmotic entities [--name=X] [--type=X] [--related=X]  Query entities
  osmotic deep --topic=X|--entity=X|--pattern=N  Focused analysis
  osmotic publish [--output=DIR] [--topic=X]  Generate static HTML site
  osmotic export --format=FMT --output=FILE  Export data (csv/json/sqlite/gephi)
  osmotic archive [--source=X] [--limit=N] [--wayback] [--status]  Archive web pages
  osmotic status [--source=X] [--days=N] [--secret-agent]  Status briefing
  osmotic help                          Show this help

Collect, analyze, publish. Stay informed without getting sucked in.`)
}
