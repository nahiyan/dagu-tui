package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultURL = "http://127.0.0.1:8080"

type Config struct {
	URL             string        `json:"url"`
	AuthMode        string        `json:"auth_mode"`
	Username        string        `json:"username,omitempty"`
	Password        string        `json:"password,omitempty"`
	APIKey          string        `json:"api_key,omitempty"`
	RefreshInterval time.Duration `json:"-"`
	Refresh         string        `json:"refresh,omitempty"`
	HistoryLimit    int           `json:"history_limit,omitempty"`
	ConfigPath      string        `json:"-"`
}

func Load(args []string) (Config, error) {
	cfg := Config{URL: defaultURL, AuthMode: "auto", RefreshInterval: 2 * time.Second, HistoryLimit: 25}
	defaultPath, err := defaultConfigPath()
	if err != nil {
		return Config{}, err
	}

	cfg.ConfigPath = configPathFromArgs(args, defaultPath)
	if err := loadFile(&cfg, cfg.ConfigPath); err != nil {
		return Config{}, err
	}
	if err := applyEnv(&cfg); err != nil {
		return Config{}, err
	}

	fs := flag.NewFlagSet("dagu-tui", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&cfg.ConfigPath, "config", cfg.ConfigPath, "path to JSON configuration file")
	fs.StringVar(&cfg.URL, "url", cfg.URL, "Dagu server URL")
	fs.StringVar(&cfg.AuthMode, "auth-mode", cfg.AuthMode, "authentication mode: auto, none, basic, or builtin")
	fs.StringVar(&cfg.Username, "username", cfg.Username, "Dagu username")
	fs.StringVar(&cfg.Password, "password", cfg.Password, "Dagu password (prefer DAGU_TUI_PASSWORD)")
	fs.StringVar(&cfg.APIKey, "api-key", cfg.APIKey, "Dagu API key (prefer DAGU_TUI_API_KEY)")
	refresh := fs.Duration("refresh", cfg.RefreshInterval, "automatic refresh interval")
	fs.IntVar(&cfg.HistoryLimit, "history-limit", cfg.HistoryLimit, "number of recent runs to show")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	cfg.RefreshInterval = *refresh
	return validate(cfg)
}

func configPathFromArgs(args []string, fallback string) string {
	for i, arg := range args {
		if strings.HasPrefix(arg, "--config=") {
			return strings.TrimPrefix(arg, "--config=")
		}
		if arg == "--config" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return fallback
}

func defaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user config directory: %w", err)
	}
	return filepath.Join(dir, "dagu-tui", "config.json"), nil
}

func loadFile(cfg *Config, path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}
	if err := json.Unmarshal(b, cfg); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Refresh != "" {
		cfg.RefreshInterval, err = time.ParseDuration(cfg.Refresh)
		if err != nil {
			return fmt.Errorf("parse refresh duration: %w", err)
		}
	}
	return nil
}

func applyEnv(cfg *Config) error {
	setString(&cfg.URL, "DAGU_TUI_URL")
	setString(&cfg.AuthMode, "DAGU_TUI_AUTH_MODE")
	setString(&cfg.Username, "DAGU_TUI_USERNAME")
	setString(&cfg.Password, "DAGU_TUI_PASSWORD")
	setString(&cfg.APIKey, "DAGU_TUI_API_KEY")
	if v, ok := os.LookupEnv("DAGU_TUI_REFRESH"); ok {
		d, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("parse DAGU_TUI_REFRESH: %w", err)
		}
		cfg.RefreshInterval = d
	}
	if v, ok := os.LookupEnv("DAGU_TUI_HISTORY_LIMIT"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("parse DAGU_TUI_HISTORY_LIMIT: %w", err)
		}
		cfg.HistoryLimit = n
	}
	return nil
}

func setString(dst *string, key string) {
	if v, ok := os.LookupEnv(key); ok {
		*dst = v
	}
}

func validate(cfg Config) (Config, error) {
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	cfg.AuthMode = strings.ToLower(strings.TrimSpace(cfg.AuthMode))
	if cfg.URL == "" {
		return Config{}, errors.New("Dagu URL cannot be empty")
	}
	parsedURL, err := url.Parse(cfg.URL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return Config{}, fmt.Errorf("invalid Dagu URL %q: use an http or https URL", cfg.URL)
	}
	switch cfg.AuthMode {
	case "auto", "none", "basic", "builtin":
	default:
		return Config{}, fmt.Errorf("invalid auth mode %q", cfg.AuthMode)
	}
	if cfg.RefreshInterval < 500*time.Millisecond {
		return Config{}, errors.New("refresh interval must be at least 500ms")
	}
	if cfg.HistoryLimit < 1 || cfg.HistoryLimit > 500 {
		return Config{}, errors.New("history limit must be between 1 and 500")
	}
	return cfg, nil
}
