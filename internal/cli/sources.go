package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/qry/osmotic/pkg/schema"
)

// RunSources handles the `osmotic sources` subcommands.
func RunSources(args []string) {
	if len(args) == 0 {
		runSourcesList()
		return
	}

	switch args[0] {
	case "list":
		runSourcesList()
	case "add":
		runSourcesAdd(args[1:])
	case "enable":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: osmotic sources enable <id>")
			os.Exit(1)
		}
		runSourcesSetEnabled(args[1], true)
	case "disable":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: osmotic sources disable <id>")
			os.Exit(1)
		}
		runSourcesSetEnabled(args[1], false)
	case "remove":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: osmotic sources remove <id>")
			os.Exit(1)
		}
		runSourcesRemove(args[1])
	default:
		fmt.Fprintf(os.Stderr, "Unknown sources command: %s\n", args[0])
		fmt.Fprintln(os.Stderr, "Usage: osmotic sources [list|add|enable|disable|remove]")
		os.Exit(1)
	}
}

func runSourcesList() {
	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	sources, err := s.ListSources(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listing sources: %v\n", err)
		os.Exit(1)
	}

	if len(sources) == 0 {
		fmt.Println("No sources configured.")
		fmt.Println()
		fmt.Println("Add sources with:")
		fmt.Println("  osmotic sources add --type=rss --url=https://hnrss.org/frontpage")
		fmt.Println("  osmotic sources add --type=hn --stories=topstories")
		return
	}

	fmt.Println("Sources:")
	for _, src := range sources {
		status := "enabled"
		if !src.Enabled {
			status = "disabled"
		}

		// Parse config for display
		var cfg map[string]string
		json.Unmarshal([]byte(src.Config), &cfg)

		detail := ""
		switch src.SourceType {
		case schema.SourceRSS:
			detail = cfg["url"]
		case schema.SourceHN:
			detail = cfg["stories"]
			if detail == "" {
				detail = "topstories"
			}
		case schema.SourceReddit:
			detail = "r/" + cfg["subreddit"]
			if s := cfg["sort"]; s != "" && s != "hot" {
				detail += " (" + s + ")"
			}
		case schema.SourceWeb:
			detail = cfg["url"]
			if sel := cfg["selector"]; sel != "" {
				detail += " [" + sel + "]"
			}
		default:
			detail = src.Config
		}

		fmt.Printf("  [%d] %s: %s (%s)\n", src.ID, src.SourceType, detail, status)
		if src.LastCollected != "" {
			t, err := ParseISO(src.LastCollected)
			if err == nil {
				fmt.Printf("      last collected: %s\n", FormatTimeAgo(t))
			}
		}
	}
}

func runSourcesAdd(args []string) {
	params := parseFlags(args)

	sourceType := params["type"]
	if sourceType == "" {
		fmt.Fprintln(os.Stderr, "Error: --type is required")
		fmt.Fprintln(os.Stderr, "Usage: osmotic sources add --type=rss --url=https://...")
		fmt.Fprintln(os.Stderr, "       osmotic sources add --type=hn --stories=topstories")
		os.Exit(1)
	}

	// Build config JSON from remaining params
	configMap := make(map[string]string)
	for k, v := range params {
		if k == "type" {
			continue
		}
		configMap[k] = v
	}

	// Validate required params per source type
	switch sourceType {
	case schema.SourceRSS:
		if configMap["url"] == "" {
			fmt.Fprintln(os.Stderr, "Error: --url is required for rss sources")
			os.Exit(1)
		}
	case schema.SourceHN:
		if configMap["stories"] == "" {
			configMap["stories"] = "topstories"
		}
	case schema.SourceReddit:
		if configMap["subreddit"] == "" {
			fmt.Fprintln(os.Stderr, "Error: --subreddit is required for reddit sources")
			os.Exit(1)
		}
		if configMap["sort"] == "" {
			configMap["sort"] = "hot"
		}
	case schema.SourceWeb:
		if configMap["url"] == "" {
			fmt.Fprintln(os.Stderr, "Error: --url is required for web sources")
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "Error: unknown source type %q\n", sourceType)
		fmt.Fprintln(os.Stderr, "Supported types: rss, hn, reddit, web")
		os.Exit(1)
	}

	configJSON, _ := json.Marshal(configMap)

	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	src := &schema.Source{
		SourceType:             sourceType,
		Config:                 string(configJSON),
		Enabled:                true,
		CollectIntervalMinutes: 60,
	}

	id, err := s.SaveSource(context.Background(), src)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error adding source: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Added %s source (id=%d)\n", sourceType, id)
}

func runSourcesSetEnabled(idStr string, enabled bool) {
	id, err := strconv.Atoi(idStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid source ID %q\n", idStr)
		os.Exit(1)
	}

	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	if err := s.UpdateSourceEnabled(context.Background(), id, enabled); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	action := "enabled"
	if !enabled {
		action = "disabled"
	}
	fmt.Printf("Source %d %s\n", id, action)
}

func runSourcesRemove(idStr string) {
	id, err := strconv.Atoi(idStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid source ID %q\n", idStr)
		os.Exit(1)
	}

	_, s, err := LoadConfigAndStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	if err := s.DeleteSource(context.Background(), id); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Source %d removed\n", id)
}

// parseFlags parses --key=value arguments into a map.
func parseFlags(args []string) map[string]string {
	flags := make(map[string]string)
	for _, arg := range args {
		if len(arg) > 2 && arg[:2] == "--" {
			kv := arg[2:]
			if idx := indexOf(kv, '='); idx >= 0 {
				flags[kv[:idx]] = kv[idx+1:]
			} else {
				flags[kv] = "true"
			}
		}
	}
	return flags
}

func indexOf(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}
