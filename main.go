package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "0.8.0"

type Config struct {
	SchemaVersion int    `json:"schema_version"`
	Provider      string `json:"provider"`
	OllamaURL     string `json:"ollama_url"`
	Model         string `json:"model"`
}

type tagsResponse struct {
	Models []struct {
		Name string `json:"name"`
	} `json:"models"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string         `json:"model"`
	Messages []chatMessage  `json:"messages"`
	Stream   bool           `json:"stream"`
	Format   string         `json:"format,omitempty"`
	Options  map[string]int `json:"options,omitempty"`
}

type chatResponse struct {
	Message chatMessage `json:"message"`
	Error   string      `json:"error"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "zinc", "config.json"), nil
}

func loadConfig() (Config, error) {
	path, err := configPath()
	if err != nil {
		return Config{}, err
	}
	cfg, err := decodeConfigFile(path)
	if err != nil {
		return cfg, err
	}
	if value, ok := os.LookupEnv("ZINC_PROVIDER"); ok && strings.TrimSpace(value) != "" {
		cfg.Provider = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("ZINC_OLLAMA_URL"); ok && strings.TrimSpace(value) != "" {
		cfg.OllamaURL = strings.TrimSpace(value)
	}
	if value, ok := os.LookupEnv("ZINC_MODEL"); ok && strings.TrimSpace(value) != "" {
		cfg.Model = strings.TrimSpace(value)
	}
	if err := validateConfig(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func readConfigFile(path string) (Config, error) {
	if _, err := os.Stat(path); err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	return readStoredConfig(path)
}

func readStoredConfig(path string) (Config, error) {
	cfg, err := decodeConfigFile(path)
	if err != nil {
		return cfg, err
	}
	if err := validateConfig(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func decodeConfigFile(path string) (Config, error) {
	cfg := defaultConfig()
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
	if cfg.SchemaVersion > currentConfigSchemaVersion {
		return cfg, fmt.Errorf("config uses unsupported schema version %d (this version supports up to %d)", cfg.SchemaVersion, currentConfigSchemaVersion)
	}
	// A missing schema version identifies the original, unversioned config format.
	cfg.SchemaVersion = currentConfigSchemaVersion
	return cfg, nil
}

func validateConfig(cfg Config) error {
	if strings.TrimSpace(cfg.Provider) == "" {
		return errors.New("config provider cannot be empty")
	}
	parsedURL, err := url.ParseRequestURI(cfg.OllamaURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return fmt.Errorf("invalid Ollama URL %q: expected an http or https URL with a host", cfg.OllamaURL)
	}
	return nil
}

const currentConfigSchemaVersion = 1

func defaultConfig() Config {
	return Config{SchemaVersion: currentConfigSchemaVersion, Provider: "ollama", OllamaURL: "http://127.0.0.1:11434"}
}

func saveConfig(cfg Config) error {
	cfg.SchemaVersion = currentConfigSchemaVersion
	if err := validateConfig(cfg); err != nil {
		return err
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writeConfigFile(path, cfg)
}

func writeConfigFile(path string, cfg Config) error {
	cfg.SchemaVersion = currentConfigSchemaVersion
	if err := validateConfig(cfg); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".zinc-config-*")
	if err != nil {
		return err
	}
	tmpPath := file.Name()
	defer os.Remove(tmpPath)
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func runConfigCommand(args []string) error {
	usage := errors.New("usage: zinc config show | reset | set <provider|ollama-url|model> <value> | import <file> | export <file>")
	if len(args) < 2 {
		return usage
	}
	switch args[1] {
	case "show":
		if len(args) != 2 {
			return usage
		}
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		fmt.Printf("Config schema: %d\nProvider: %s\nOllama URL: %s\nModel: %s\n", cfg.SchemaVersion, cfg.Provider, cfg.OllamaURL, cfg.Model)
	case "reset":
		if len(args) != 2 {
			return usage
		}
		if err := saveConfig(defaultConfig()); err != nil {
			return err
		}
		fmt.Println("Configuration reset to defaults.")
	case "set":
		if len(args) < 4 {
			return usage
		}
		path, err := configPath()
		if err != nil {
			return err
		}
		cfg, err := readStoredConfig(path)
		if err != nil {
			return err
		}
		value := strings.Join(args[3:], " ")
		switch args[2] {
		case "provider":
			cfg.Provider = strings.TrimSpace(value)
		case "ollama-url":
			cfg.OllamaURL = strings.TrimSpace(value)
		case "model":
			cfg.Model = strings.TrimSpace(value)
		default:
			return usage
		}
		if err := saveConfig(cfg); err != nil {
			return fmt.Errorf("save config: %w", err)
		}
		fmt.Printf("Updated configuration: %s\n", args[2])
	case "import":
		if len(args) != 3 {
			return usage
		}
		cfg, err := readConfigFile(args[2])
		if err != nil {
			return fmt.Errorf("import config: %w", err)
		}
		if err := saveConfig(cfg); err != nil {
			return fmt.Errorf("import config: %w", err)
		}
		fmt.Println("Configuration imported.")
	case "export":
		if len(args) != 3 {
			return usage
		}
		configFile, err := configPath()
		if err != nil {
			return err
		}
		cfg, err := readStoredConfig(configFile)
		if err != nil {
			return fmt.Errorf("export config: %w", err)
		}
		if err := writeConfigFile(args[2], cfg); err != nil {
			return fmt.Errorf("export config: %w", err)
		}
		fmt.Printf("Configuration exported to %s.\n", args[2])
	default:
		return usage
	}
	return nil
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

func sendChat(client *http.Client, cfg Config, messages []chatMessage) (string, error) {
	return sendChatWithFormat(client, cfg, messages, "", nil)
}

func sendChatJSON(client *http.Client, cfg Config, messages []chatMessage) (string, error) {
	return sendChatWithFormat(client, cfg, messages, "json", map[string]int{
		"num_predict": 1024,
		"temperature": 0,
	})
}

func sendChatWithFormat(client *http.Client, cfg Config, messages []chatMessage, format string, options map[string]int) (string, error) {
	if cfg.Provider != "ollama" {
		return "", fmt.Errorf("chat is not supported for provider %q yet; switch back with 'zinc provider ollama'", cfg.Provider)
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return "", errors.New("no model selected; run 'zinc models' and then 'zinc model <name>'")
	}
	payload := chatRequest{Model: cfg.Model, Messages: messages, Stream: false, Format: format, Options: options}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode chat request: %w", err)
	}
	url := strings.TrimRight(cfg.OllamaURL, "/") + "/api/chat"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot reach Ollama at %s: %w", cfg.OllamaURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if len(detail) > 0 {
			var apiErr chatResponse
			if json.Unmarshal(detail, &apiErr) == nil && apiErr.Error != "" {
				return "", fmt.Errorf("Ollama: %s", apiErr.Error)
			}
			return "", fmt.Errorf("Ollama returned %s: %s", resp.Status, strings.TrimSpace(string(detail)))
		}
		return "", fmt.Errorf("Ollama returned %s", resp.Status)
	}
	var result chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode Ollama chat response: %w", err)
	}
	if result.Error != "" {
		return "", fmt.Errorf("Ollama: %s", result.Error)
	}
	if strings.TrimSpace(result.Message.Content) == "" {
		return "", errors.New("Ollama returned an empty response")
	}
	return result.Message.Content, nil
}

func sendChatStream(client *http.Client, cfg Config, messages []chatMessage, output io.Writer) (string, error) {
	if cfg.Provider != "ollama" {
		return "", fmt.Errorf("chat is not supported for provider %q yet", cfg.Provider)
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return "", errors.New("no model selected; run 'zinc models' and then 'zinc model <name>'")
	}
	payload := chatRequest{Model: cfg.Model, Messages: messages, Stream: true, Options: map[string]int{"num_predict": 768}}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode chat request: %w", err)
	}
	url := strings.TrimRight(cfg.OllamaURL, "/") + "/api/chat"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot reach Ollama at %s: %w", cfg.OllamaURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("Ollama returned %s: %s", resp.Status, strings.TrimSpace(string(detail)))
	}
	var answer strings.Builder
	decoder := json.NewDecoder(resp.Body)
	for {
		var chunk chatResponse
		err := decoder.Decode(&chunk)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return answer.String(), fmt.Errorf("decode Ollama stream: %w", err)
		}
		if chunk.Error != "" {
			return answer.String(), fmt.Errorf("Ollama: %s", chunk.Error)
		}
		if chunk.Message.Content != "" {
			answer.WriteString(chunk.Message.Content)
			if _, err := io.WriteString(output, chunk.Message.Content); err != nil {
				return answer.String(), err
			}
		}
	}
	if strings.TrimSpace(answer.String()) == "" {
		return "", errors.New("Ollama returned an empty response")
	}
	fmt.Fprintln(output)
	return answer.String(), nil
}

func runChat(cfg Config, input io.Reader, output io.Writer, initialPrompt string) error {
	client := &http.Client{Timeout: 10 * time.Minute}
	messages := make([]chatMessage, 0, 8)
	if initialPrompt != "" {
		messages = append(messages, chatMessage{Role: "user", Content: initialPrompt})
		answer, err := sendChat(client, cfg, messages)
		if err != nil {
			return err
		}
		fmt.Fprintln(output, answer)
		return nil
	}

	fmt.Fprintf(output, "ZINC chat · %s · type /exit to leave, /clear to reset context\n", cfg.Model)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for {
		fmt.Fprint(output, "\nYou> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		switch line {
		case "/exit", "/quit":
			return nil
		case "/clear":
			messages = messages[:0]
			fmt.Fprintln(output, "Conversation context cleared.")
			continue
		}
		messages = append(messages, chatMessage{Role: "user", Content: line})
		answer, err := sendChat(client, cfg, messages)
		if err != nil {
			messages = messages[:len(messages)-1]
			fmt.Fprintf(output, "zinc: %v\n", err)
			continue
		}
		messages = append(messages, chatMessage{Role: "assistant", Content: answer})
		fmt.Fprintf(output, "\nZINC> %s\n", answer)
	}
	return scanner.Err()
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "mcp" {
		return runMCPCommand(args)
	}
	if len(args) > 0 && args[0] == "config" {
		return runConfigCommand(args)
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Printf("ZINC %s — local coding assistant\n\n", version)
		fmt.Println("Usage:")
		fmt.Println("  zinc chat                Start an interactive chat")
		fmt.Println("  zinc chat <prompt>       Send one prompt and exit")
		fmt.Println("  zinc agent [--all-validated] [task]  Plan and execute approved actions one at a time")
		fmt.Println("  zinc agent                   Enter a multi-line task; finish with .done")
		fmt.Println("  zinc agent --patch <task>  Use the legacy read-only patch proposer")
		fmt.Println("  zinc mcp serve            Serve read-only project tools over loopback HTTP")
		fmt.Println("  zinc patch preview <file> Validate and fingerprint a unified diff")
		fmt.Println("  zinc patch review <file>  Open interactive patch review")
		fmt.Println("  zinc patch apply <file> --approve <sha256>  Apply the exact reviewed diff")
		fmt.Println("  zinc patch revert <sha256> Revert a ZINC checkpoint")
		fmt.Println("  zinc status              Show provider and Ollama availability")
		fmt.Println("  zinc models              Detect models installed in Ollama")
		fmt.Println("  zinc model               Show selected model")
		fmt.Println("  zinc model <name>        Select an installed Ollama model")
		fmt.Println("  zinc provider            Show active provider")
		fmt.Println("  zinc provider <name>     Change provider")
		fmt.Println("  zinc config show         Show effective configuration")
		fmt.Println("  zinc config reset        Restore default configuration")
		fmt.Println("  zinc config set <key> <value>  Edit a configuration value")
		fmt.Println("  zinc config import <file>  Import configuration")
		fmt.Println("  zinc config export <file>  Export stored configuration")
		fmt.Println("  zinc version             Print version")
		return nil
	}
	if args[0] == "version" || args[0] == "--version" || args[0] == "-v" {
		fmt.Println(version)
		return nil
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	switch args[0] {
	case "chat":
		prompt := strings.TrimSpace(strings.Join(args[1:], " "))
		return runChat(cfg, os.Stdin, os.Stdout, prompt)
	case "agent":
		agentArgs := args[1:]
		if len(agentArgs) > 0 && agentArgs[0] == "--patch" {
			task := strings.TrimSpace(strings.Join(agentArgs[1:], " "))
			return runAgent(cfg, task, os.Stdout)
		}
		allValidated := false
		if len(agentArgs) > 0 && agentArgs[0] == "--all-validated" {
			allValidated = true
			agentArgs = agentArgs[1:]
		}
		task := strings.TrimSpace(strings.Join(agentArgs, " "))
		if task == "" {
			reader := bufio.NewReader(os.Stdin)
			task, err = readMultilineAgentTask(reader, os.Stdout)
			if err != nil {
				return err
			}
			return runTaskAgent(cfg, task, allValidated, reader, os.Stdout)
		}
		return runTaskAgent(cfg, task, allValidated, os.Stdin, os.Stdout)
	case "patch":
		root, err := os.Getwd()
		if err != nil {
			return err
		}
		if len(args) < 2 {
			return errors.New("usage: zinc patch preview <file> | review <file> | apply <file> --approve <sha256> | revert <sha256>")
		}
		switch args[1] {
		case "review":
			if len(args) != 3 {
				return errors.New("usage: zinc patch review <file>")
			}
			return runInteractivePatchReview(root, args[2], os.Stdin, os.Stdout)
		case "preview":
			if len(args) != 3 {
				return errors.New("usage: zinc patch preview <file>")
			}
			var output strings.Builder
			if err := runPatchPreview(root, args[2], &output); err != nil {
				return err
			}
			fmt.Print(output.String())
		case "apply":
			if len(args) != 5 || args[3] != "--approve" {
				return errors.New("usage: zinc patch apply <file> --approve <sha256>")
			}
			hash, err := applyApprovedPatch(root, args[2], args[4])
			if err != nil {
				return err
			}
			fmt.Printf("Patch applied. Rollback checkpoint: %s\n", hash)
			fmt.Printf("To revert: zinc patch revert %s\n", hash)
		case "revert":
			if len(args) != 3 {
				return errors.New("usage: zinc patch revert <sha256>")
			}
			if err := revertPatch(root, args[2]); err != nil {
				return err
			}
			fmt.Println("Patch reverted and checkpoint removed.")
		default:
			return errors.New("unknown patch action; use preview, apply, or revert")
		}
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
		state := "disabled"
		if cfg.Provider == "ollama" {
			state = "enabled"
		}
		fmt.Printf("Provider set to %s. Ollama model discovery is %s.\n", cfg.Provider, state)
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
		wanted := strings.TrimSpace(strings.Join(args[1:], " "))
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
