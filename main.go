package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "0.1.0"

type Config struct {
	Provider  string `json:"provider"`
	OllamaURL string `json:"ollama_url"`
	Model     string `json:"model"`
}

type tagsResponse struct {
	Models []struct {
		Name string `json:"name"`
	} `json:"models"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "zinc", "config.json"), nil
}

func loadConfig() (Config, error) {
	cfg := Config{Provider: "ollama", OllamaURL: "http://127.0.0.1:11434"}
	path, err := configPath()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if cfg.Provider == "" {
		cfg.Provider = "ollama"
	}
	if cfg.OllamaURL == "" {
		cfg.OllamaURL = "http://127.0.0.1:11434"
	}
	return cfg, nil
}

func saveConfig(cfg Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}

func installedModels(cfg Config) ([]string, error) {
	if cfg.Provider != "ollama" {
		return nil, fmt.Errorf("model discovery is disabled because the active provider is %q", cfg.Provider)
	}
	url := strings.TrimRight(cfg.OllamaURL, "/") + "/api/tags"
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("cannot reach Ollama at %s: %w", cfg.OllamaURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ollama returned %s", resp.Status)
	}
	var result tagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode Ollama response: %w", err)
	}
	models := make([]string, 0, len(result.Models))
	for _, model := range result.Models {
		if model.Name != "" {
			models = append(models, model.Name)
		}
	}
	return models, nil
}

func run(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Printf("ZINC %s — local coding assistant foundation\n\n", version)
		fmt.Println("Usage:")
		fmt.Println("  zinc status             Show provider and Ollama availability")
		fmt.Println("  zinc models             Detect models installed in Ollama")
		fmt.Println("  zinc model              Show selected model")
		fmt.Println("  zinc model <name>       Select an installed Ollama model")
		fmt.Println("  zinc provider           Show active provider")
		fmt.Println("  zinc provider <name>    Change provider (Ollama discovery turns off)")
		fmt.Println("  zinc version            Print version")
		return nil
	}

	switch args[0] {
	case "version", "--version", "-v":
		fmt.Println(version)
	case "provider":
		if len(args) == 1 {
			fmt.Println(cfg.Provider)
			return nil
		}
		cfg.Provider = strings.TrimSpace(args[1])
		if cfg.Provider == "" {
			return errors.New("provider name cannot be empty")
		}
		if err := saveConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("Provider set to %s. Ollama model discovery is %s.\n", cfg.Provider, map[bool]string{true: "enabled", false: "disabled"}[cfg.Provider == "ollama"])
	case "model":
		if len(args) == 1 {
			if cfg.Model == "" {
				fmt.Println("No model selected.")
			} else {
				fmt.Println(cfg.Model)
			}
			return nil
		}
		models, err := installedModels(cfg)
		if err != nil {
			return err
		}
		wanted := strings.TrimSpace(args[1])
		for _, name := range models {
			if name == wanted {
				cfg.Model = wanted
				if err := saveConfig(cfg); err != nil {
					return err
				}
				fmt.Printf("Selected model: %s\n", wanted)
				return nil
			}
		}
		return fmt.Errorf("%q is not installed. Run 'zinc models' to see available models", wanted)
	case "models":
		models, err := installedModels(cfg)
		if err != nil {
			return err
		}
		if len(models) == 0 {
			fmt.Println("Ollama is reachable, but no models are installed.")
			return nil
		}
		for _, name := range models {
			mark := " "
			if name == cfg.Model {
				mark = "*"
			}
			fmt.Printf("%s %s\n", mark, name)
		}
	case "status":
		fmt.Printf("ZINC %s\nProvider: %s\n", version, cfg.Provider)
		if cfg.Provider == "ollama" {
			models, err := installedModels(cfg)
			if err != nil {
				fmt.Printf("Ollama: unavailable (%v)\n", err)
				return nil
			}
			fmt.Printf("Ollama: connected (%d installed model(s))\n", len(models))
			if cfg.Model != "" {
				fmt.Printf("Selected model: %s\n", cfg.Model)
			}
		} else {
			fmt.Println("Ollama discovery: disabled for the selected provider")
		}
	default:
		return fmt.Errorf("unknown command %q; run 'zinc help'", args[0])
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "zinc:", err)
		os.Exit(1)
	}
}
