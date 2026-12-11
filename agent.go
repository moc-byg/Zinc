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
	maxAgentFiles        = 24
	maxAgentFileBytes    = 16 * 1024
	maxAgentContextBytes = 32 * 1024
	maxAgentRetries      = 1
)

var skippedAgentDirs = map[string]bool{
	".git": true, ".zinc": true, "vendor": true, "node_modules": true,
	"dist": true, "build": true,
}

func collectProjectContext(root string) (string, error) {
	return collectProjectContextForTask(root, "")
}

func collectProjectContextForTask(root, task string) (string, error) {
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
	paths = prioritizeAgentFiles(paths, task)
	if taskExplicitlyTargetsReadme(task) {
		readmePaths := make([]string, 0, 1)
		for _, path := range paths {
			if strings.EqualFold(filepath.Base(path), "README.md") {
				readmePaths = append(readmePaths, path)
				break
			}
		}
		paths = readmePaths
		if len(paths) == 0 {
			return "", fmt.Errorf("README.md task requested, but no README.md file was found")
		}
	}

	var context strings.Builder
	total, count := 0, 0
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
					if strings.HasPrefix(candidate, "diff --git ") {
						return candidate + "\n"
					}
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

func validateAgentProposal(root, task, answer string) (string, string, error) {
	diff := extractUnifiedDiff(answer)
	if diff == "" {
		return "", "", fmt.Errorf("response contained no unified Git diff")
	}
	if taskRequiresReadme(task) && !diffTouchesReadme(diff) {
		return "", "", fmt.Errorf("proposal did not modify README.md for a README/documentation task")
	}
	if taskExplicitlyTargetsReadme(task) && !diffOnlyTouchesReadme(diff) {
		return "", "", fmt.Errorf("README.md-only task proposal touched another file; only README.md is allowed")
	}
	tmp, err := os.CreateTemp("", "zinc-validate-*.patch")
	if err != nil {
		return "", "", fmt.Errorf("create temporary patch: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := io.WriteString(tmp, diff); err != nil {
		tmp.Close()
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		return "", "", err
	}
	if _, _, err := readAndValidatePatch(tmpPath); err != nil {
		return "", "", fmt.Errorf("proposal failed patch safety validation: %w", err)
	}
	var preview strings.Builder
	if err := runPatchPreview(root, tmpPath, &preview); err != nil {
		return "", "", fmt.Errorf("proposal cannot be applied cleanly: %w", err)
	}
	return diff, preview.String(), nil
}

func runAgent(cfg Config, task string, output io.Writer) error {
	if strings.TrimSpace(task) == "" {
		return fmt.Errorf("usage: zinc agent <coding task>")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	fmt.Fprintln(output, "[1/4] Scanning project files...")
	project, err := collectProjectContextForTask(root, task)
	if err != nil {
		return err
	}
	fmt.Fprintln(output, "[2/4] Sending task and project context to Ollama...")
	messages := []chatMessage{
		{Role: "system", Content: "You are ZINC. Follow the task and use only the supplied file context. Return exactly one fenced diff block labelled diff with a minimal unified Git diff, or exactly NO_PATCH: <brief reason>. No explanations, tutorials, sample code, tests, or plans. Edit existing files only; never add, delete, rename, copy, or change file modes. Do not claim to apply changes."},
		{Role: "user", Content: "TASK: " + task + "\n\nOnly the following file context is available. Make the smallest relevant edit. For a README.md task, edit README.md only. Return a valid diff or NO_PATCH.\n\n" + project},
	}
	var lastReason string
	for attempt := 0; attempt <= maxAgentRetries; attempt++ {
		if attempt == 0 {
			fmt.Fprintln(output, "[3/4] Receiving model output (streaming)...")
		} else {
			fmt.Fprintf(output, "\n[retry %d/%d] Previous response rejected: %s\n", attempt, maxAgentRetries, lastReason)
			fmt.Fprintln(output, "[retry] Asking Ollama for one corrected diff...")
		}
		answer, err := sendChatStream(&http.Client{Timeout: 15 * time.Minute}, cfg, messages, output)
		if err != nil {
			lower := strings.ToLower(err.Error())
			if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded") {
				return fmt.Errorf("Ollama generation timed out after 15 minutes; try a smaller/faster model or reduce project context, then retry: %w", err)
			}
			return err
		}
		fmt.Fprintln(output, "[4/4] Processing response and validating patch...")
		diff, _, validationErr := validateAgentProposal(root, task, answer)
		if validationErr != nil {
			lastReason = validationErr.Error()
			if attempt < maxAgentRetries {
				messages = append(messages,
					chatMessage{Role: "user", Content: "Correction: the previous output was rejected because " + lastReason + ". Return only one small fenced diff block labelled diff. For this README.md task, edit README.md only. No prose, examples, tests, or other files. If unable, return NO_PATCH: <brief reason>."},
				)
				continue
			}
			fmt.Fprintf(output, "\n[zinc] Proposal rejected after %d attempt(s): %s. No files were changed.\n", attempt+1, lastReason)
			return nil
		}
		_, hash, err := validateDiffForHash(diff)
		if err != nil {
			return err
		}
		proposalDir := filepath.Join(root, ".zinc", "proposals")
		if err := os.MkdirAll(proposalDir, 0700); err != nil {
			return fmt.Errorf("create proposal directory: %w", err)
		}
		proposalPath := filepath.Join(proposalDir, hash+".patch")
		if err := os.WriteFile(proposalPath, []byte(diff), 0600); err != nil {
			return fmt.Errorf("save proposal: %w", err)
		}
		var preview strings.Builder
		if err := runPatchPreview(root, proposalPath, &preview); err != nil {
			_ = os.Remove(proposalPath)
			return fmt.Errorf("saved proposal failed final preview validation: %w", err)
		}
		fmt.Fprintln(output, "[preview] Showing colorized patch preview...")
		fmt.Fprint(output, preview.String())
		fmt.Fprintf(output, "\n[zinc] Proposal saved: %s\n", filepath.ToSlash(filepath.Join(".zinc", "proposals", hash+".patch")))
		fmt.Fprintln(output, "[zinc] Nothing has been applied. Review the diff, then approve its exact SHA-256 to apply.")
		return nil
	}
	return nil
}

func validateDiffForHash(diff string) ([]byte, string, error) {
	tmp, err := os.CreateTemp("", "zinc-agent-*.patch")
	if err != nil {
		return nil, "", err
	}
	path := tmp.Name()
	defer os.Remove(path)
	if _, err := io.WriteString(tmp, diff); err != nil {
		tmp.Close()
		return nil, "", err
	}
	if err := tmp.Close(); err != nil {
		return nil, "", err
	}
	return readAndValidatePatch(path)
}
