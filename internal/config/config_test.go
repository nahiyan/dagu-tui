package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadPrecedence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"url":"http://file","auth_mode":"basic","username":"file-user","refresh":"5s","history_limit":10}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DAGU_TUI_URL", "http://env")
	t.Setenv("DAGU_TUI_USERNAME", "env-user")
	cfg, err := Load([]string{"--url", "http://flag", "--config", path, "--refresh", "3s"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "http://flag" {
		t.Fatalf("URL = %q", cfg.URL)
	}
	if cfg.Username != "env-user" {
		t.Fatalf("Username = %q", cfg.Username)
	}
	if cfg.AuthMode != "basic" {
		t.Fatalf("AuthMode = %q", cfg.AuthMode)
	}
	if cfg.RefreshInterval != 3*time.Second {
		t.Fatalf("RefreshInterval = %s", cfg.RefreshInterval)
	}
	if cfg.HistoryLimit != 10 {
		t.Fatalf("HistoryLimit = %d", cfg.HistoryLimit)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	_, err := Load([]string{"--config", filepath.Join(t.TempDir(), "missing"), "--auth-mode", "magic"})
	if err == nil {
		t.Fatal("expected invalid auth mode error")
	}
}

func TestLoadRejectsInvalidEnvironment(t *testing.T) {
	t.Setenv("DAGU_TUI_REFRESH", "quickly")
	_, err := Load([]string{"--config", filepath.Join(t.TempDir(), "missing")})
	if err == nil {
		t.Fatal("expected invalid refresh error")
	}
}
