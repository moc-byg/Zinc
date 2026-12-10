package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func useTempConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("ZINC_PROVIDER", "")
	t.Setenv("ZINC_OLLAMA_URL", "")
	t.Setenv("ZINC_MODEL", "")
	return dir
}

func TestLoadConfigMigratesUnversionedConfig(t *testing.T) {
	dir := useTempConfigDir(t)
	path := filepath.Join(dir, "zinc", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"provider":"ollama","model":"legacy-model"}`), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SchemaVersion != currentConfigSchemaVersion || cfg.OllamaURL != "http://127.0.0.1:11434" || cfg.Model != "legacy-model" {
		t.Fatalf("legacy config did not receive defaults and migration: %#v", cfg)
	}
}

func TestLoadConfigAppliesEnvironmentOverrides(t *testing.T) {
	useTempConfigDir(t)
	if err := saveConfig(Config{Provider: "ollama", OllamaURL: "http://stored.example:11434", Model: "stored-model"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZINC_OLLAMA_URL", "http://127.0.0.1:12345/")
	t.Setenv("ZINC_MODEL", "override-model")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OllamaURL != "http://127.0.0.1:12345/" || cfg.Model != "override-model" {
		t.Fatalf("environment overrides not applied: %#v", cfg)
	}
}

func TestLoadConfigRejectsInvalidURLAndFutureSchema(t *testing.T) {
	dir := useTempConfigDir(t)
	path := filepath.Join(dir, "zinc", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		data string
		want string
	}{
		{name: "invalid URL", data: `{"ollama_url":"file:///tmp/model"}`, want: "invalid Ollama URL"},
		{name: "future schema", data: `{"schema_version":999}`, want: "unsupported schema version"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := loadConfig()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("loadConfig() error = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestSaveConfigWritesCurrentSchema(t *testing.T) {
	dir := useTempConfigDir(t)
	if err := saveConfig(defaultConfig()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "zinc", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored Config
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.SchemaVersion != currentConfigSchemaVersion {
		t.Fatalf("schema_version = %d, want %d", stored.SchemaVersion, currentConfigSchemaVersion)
	}
}

func TestConfigResetRecoversFromInvalidStoredConfig(t *testing.T) {
	dir := useTempConfigDir(t)
	path := filepath.Join(dir, "zinc", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"schema_version":999}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"config", "reset"}); err != nil {
		t.Fatalf("config reset could not recover: %v", err)
	}
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SchemaVersion != currentConfigSchemaVersion || cfg.Provider != "ollama" {
		t.Fatalf("reset did not restore defaults: %#v", cfg)
	}
}

func TestVersionDoesNotRequireValidConfig(t *testing.T) {
	dir := useTempConfigDir(t)
	path := filepath.Join(dir, "zinc", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"schema_version":999}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"version"}); err != nil {
		t.Fatalf("version command failed with invalid config: %v", err)
	}
}
