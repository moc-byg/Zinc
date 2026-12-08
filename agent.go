package main

import (
	"fmt"
	"io/fs"
	"os"\n\t"net/http"\n\t"io"\n\t"time"
	"path/filepath"
	"sort"
	"strings"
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

func runAgent(cfg Config, task string, output io.Writer) error {
	if strings.TrimSpace(task) == "" {
		return fmt.Errorf("usage: zinc agent <coding task>")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	project, err := collectProjectContext(root)
	if err != nil {
		return err
	}
	messages := []chatMessage{
		{Role: "system", Content: "You are ZINC, a careful local-first coding assistant. Analyze the supplied project and the user's task. First explain a concise implementation plan, then provide a unified diff proposal when appropriate. Never claim that files have been changed: this mode is read-only and does not apply edits. Keep changes minimal, preserve existing conventions, and include tests. Do not propose destructive commands, secret extraction, or changes outside the project. If the task is unclear or unsafe, explain why and ask for clarification."},
		{Role: "user", Content: "CODING TASK:\n" + task + "\n\nPROJECT FILES (read-only context):\n" + project},
	}
	answer, err := sendChat(&http.Client{Timeout: 10 * time.Minute}, cfg, messages)
	if err != nil {
		return err
	}
	fmt.Fprintln(output, answer)
	fmt.Fprintln(output, "\n[zinc] Proposal only; no project files were modified.")
	return nil
}
