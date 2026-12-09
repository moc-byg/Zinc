package main

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxAgentFiles = 40
	maxAgentFileBytes = 16 * 1024
	maxAgentContextBytes = 64 * 1024
)

var skippedAgentDirs = map[string]bool{
	".git": true, ".zinc": true, "vendor": true, "node_modules": true,
	"dist": true, "build": true,
}

func collectProjectContext(root string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	var paths []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if skippedAgentDirs[name] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || strings.HasPrefix(name, ".") {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".go", ".mod", ".sum", ".md", ".txt", ".yaml", ".yml", ".toml", ".json", ".sh":
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("scan project: %w", err)
	}
	sort.Strings(paths)

	var context strings.Builder
	total := 0
	count := 0
	for _, path := range paths {
		if count >= maxAgentFiles || total >= maxAgentContextBytes {
			break
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() > maxAgentFileBytes {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || strings.IndexByte(string(data), 0) >= 0 {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			continue
		}
		block := fmt.Sprintf("\n--- FILE: %s ---\n%s\n", filepath.ToSlash(rel), data)
		if total+len(block) > maxAgentContextBytes {
			break
		}
		context.WriteString(block)
		total += len(block)
		count++
	}
	if count == 0 {
		return "", fmt.Errorf("no supported text source files found in %s", root)
	}
	return context.String(), nil
}

func extractUnifiedDiff(answer string) string {
	text := strings.TrimSpace(answer)
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
			lang := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), "```"))
			if lang != "" && lang != "diff" && lang != "patch" {
				continue
			}
			start := i + 1
			for j := start; j < len(lines); j++ {
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "```") {
					candidate := strings.TrimSpace(strings.Join(lines[start:j], "\n"))
					if strings.HasPrefix(candidate, "diff --git ") { return candidate + "\n" }
					break
				}
			}
		}
	}
	if index := strings.Index(text, "diff --git "); index >= 0 {
		return strings.TrimSpace(text[index:]) + "\n"
	}
	return ""
}

func runAgent(cfg Config, task string, output io.Writer) error {
	if strings.TrimSpace(task) == "" {
		return fmt.Errorf("usage: zinc agent <coding task>")
	}
	root, err := os.Getwd()
	if err != nil { return err }
	fmt.Fprintln(output, "[1/4] Scanning project files...")
	project, err := collectProjectContext(root)
	if err != nil { return err }
	fmt.Fprintln(output, "[2/4] Sending task and project context to Ollama...")
	messages := []chatMessage{
		{Role: "system", Content: "You are ZINC, a careful local-first coding assistant. Analyze the supplied project and the user's task. First explain a concise implementation plan, then provide a unified Git diff in a fenced diff block. Use only modifications to existing files; do not add, delete, rename, or change file modes. Never claim that files have been changed: this mode only proposes edits. Keep changes minimal, preserve conventions, and include tests. Do not propose destructive commands, secret extraction, or changes outside the project."},
		{Role: "user", Content: "CODING TASK:\n" + task + "\n\nPROJECT FILES (read-only context):\n" + project},
	}
	fmt.Fprintln(output, "[3/4] Receiving model output (streaming)...")
	answer, err := sendChatStream(&http.Client{Timeout: 10 * time.Minute}, cfg, messages, output)
	if err != nil { return err }
	fmt.Fprintln(output, "[4/4] Processing response and validating patch...")
	diff := extractUnifiedDiff(answer)
	if diff == "" {
		fmt.Fprintln(output, "\n[zinc] No unified diff was found. No files were changed.")
		return nil
	}
	proposalDir := filepath.Join(root, ".zinc", "proposals")
	if err := os.MkdirAll(proposalDir, 0700); err != nil { return fmt.Errorf("create proposal directory: %w", err) }
	tmp, err := os.CreateTemp(proposalDir, "proposal-*.patch")
	if err != nil { return fmt.Errorf("create proposal file: %w", err) }
	tmpPath := tmp.Name()
	if _, err := io.WriteString(tmp, diff); err != nil { tmp.Close(); os.Remove(tmpPath); return err }
	if err := tmp.Close(); err != nil { os.Remove(tmpPath); return err }
	defer os.Remove(tmpPath)
	_, hash, err := readAndValidatePatch(tmpPath)
	if err != nil { return fmt.Errorf("model output is not a supported patch: %w", err) }
	proposalPath := filepath.Join(proposalDir, hash+".patch")
	if err := os.WriteFile(proposalPath, []byte(diff), 0600); err != nil { return fmt.Errorf("save proposal: %w", err) }
	fmt.Fprintln(output, "[preview] Showing colorized patch preview...")
	var preview strings.Builder
	if err := runPatchPreview(root, proposalPath, &preview); err != nil {
		fmt.Fprintf(output, "\n[zinc] Proposal saved at %s, but it did not pass validation: %v\n", filepath.ToSlash(filepath.Join(".zinc", "proposals", hash+".patch")), err)
		fmt.Fprintln(output, "[zinc] No project files were modified.")
		return nil
	}
	fmt.Fprint(output, preview.String())
	fmt.Fprintf(output, "\n[zinc] Proposal saved: %s\n", filepath.ToSlash(filepath.Join(".zinc", "proposals", hash+".patch")))
	fmt.Fprintln(output, "[zinc] Nothing has been applied. Review the diff, then approve its exact SHA-256 to apply.")
	return nil
}
