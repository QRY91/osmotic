package cli

import (
	"fmt"
	"os"

	"github.com/qry/osmotic/internal/config"
)

// RunInit creates the initial config file and database directory.
func RunInit() {
	if err := config.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
