package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Database.Path != "~/.local/share/osmotic/osmotic.sqlite" {
		t.Errorf("database path: %q", cfg.Database.Path)
	}
	if cfg.Ollama.BaseURL != "http://localhost:11434" {
		t.Errorf("ollama base_url: %q", cfg.Ollama.BaseURL)
	}
	if cfg.Collect.DefaultIntervalMinutes != 60 {
		t.Errorf("collect interval: %d", cfg.Collect.DefaultIntervalMinutes)
	}
}

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}

	tests := []struct {
		input, want string
	}{
		{"~/.config/osmotic", filepath.Join(home, ".config/osmotic")},
		{"/absolute/path", "/absolute/path"},
		{"relative/path", "relative/path"},
	}

	for _, tt := range tests {
		got := ExpandPath(tt.input)
		if got != tt.want {
			t.Errorf("ExpandPath(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestTOMLRoundtrip(t *testing.T) {
	cfg := DefaultConfig()

	// Encode
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := toml.NewEncoder(f).Encode(cfg); err != nil {
		t.Fatal(err)
	}
	f.Close()

	// Decode
	var loaded Config
	if _, err := toml.DecodeFile(path, &loaded); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if loaded.Database.Path != cfg.Database.Path {
		t.Errorf("database path: %q != %q", loaded.Database.Path, cfg.Database.Path)
	}
	if loaded.Ollama.Model != cfg.Ollama.Model {
		t.Errorf("ollama model: %q != %q", loaded.Ollama.Model, cfg.Ollama.Model)
	}
}
