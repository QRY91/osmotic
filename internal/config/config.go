package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config is the top-level configuration for osmotic.
type Config struct {
	Database DatabaseConfig `toml:"database"`
	Ollama   OllamaConfig   `toml:"ollama"`
	Collect  CollectConfig  `toml:"collect"`
	Publish  PublishConfig  `toml:"publish"`
	Proxy    ProxyConfig    `toml:"proxy"`
	Archive  ArchiveConfig  `toml:"archive"`
}

// DatabaseConfig holds the path to the SQLite database.
type DatabaseConfig struct {
	Path string `toml:"path"`
}

// OllamaConfig holds LLM connection settings (Phase 2).
type OllamaConfig struct {
	BaseURL   string `toml:"base_url"`
	Model     string `toml:"model"`
	ModelFast string `toml:"model_fast,omitempty"`
	ModelDeep string `toml:"model_deep,omitempty"`
}

// CollectConfig holds collection defaults.
type CollectConfig struct {
	DefaultIntervalMinutes int `toml:"default_interval_minutes"`
}

// PublishConfig holds static site output settings (Phase 4).
type PublishConfig struct {
	OutputDir string `toml:"output_dir"`
	SiteTitle string `toml:"site_title"`
}

// ProxyConfig holds optional SOCKS5 proxy settings.
type ProxyConfig struct {
	SOCKS5 string `toml:"socks5,omitempty"`
}

// ArchiveConfig holds web archiving settings.
type ArchiveConfig struct {
	Enabled bool   `toml:"enabled"`
	Dir     string `toml:"dir"`
	Wayback bool   `toml:"wayback"`
}

// DefaultConfig returns the default configuration.
func DefaultConfig() *Config {
	return &Config{
		Database: DatabaseConfig{
			Path: "~/.local/share/osmotic/osmotic.sqlite",
		},
		Ollama: OllamaConfig{
			BaseURL: "http://localhost:11434",
			Model:   "mistral:7b",
		},
		Collect: CollectConfig{
			DefaultIntervalMinutes: 60,
		},
		Publish: PublishConfig{
			OutputDir: "./site",
			SiteTitle: "Osmotic Archive",
		},
		Archive: ArchiveConfig{
			Enabled: false,
			Dir:     "~/.local/share/osmotic/archive",
			Wayback: false,
		},
	}
}

// ConfigDir returns the osmotic config directory path.
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "osmotic"), nil
}

// ConfigPath returns the config file path.
func ConfigPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

// ExpandPath replaces a leading ~ with the user's home directory.
func ExpandPath(path string) string {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[1:])
	}
	return path
}

// Load reads and parses the config file, applying defaults for missing values.
func Load() (*Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}

	cfg := DefaultConfig()

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("config not found at %s — run 'osmotic init'", path)
	}

	if _, err := toml.DecodeFile(path, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	// Expand paths
	cfg.Database.Path = ExpandPath(cfg.Database.Path)
	cfg.Archive.Dir = ExpandPath(cfg.Archive.Dir)

	return cfg, nil
}

// Init creates the default config file and database directory.
func Init() error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("config already exists at %s", path)
	}

	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}

	cfg := DefaultConfig()

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating config file: %w", err)
	}
	defer f.Close()

	enc := toml.NewEncoder(f)
	if err := enc.Encode(cfg); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	// Also create the database directory
	dbDir := filepath.Dir(ExpandPath(cfg.Database.Path))
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return fmt.Errorf("creating database dir: %w", err)
	}

	fmt.Printf("Config created at %s\n", path)
	fmt.Printf("Database directory at %s\n", dbDir)
	fmt.Println()
	fmt.Println("Add sources with:")
	fmt.Println("  osmotic sources add --type=rss --url=https://hnrss.org/frontpage")
	fmt.Println("  osmotic sources add --type=hn --stories=topstories")

	return nil
}
