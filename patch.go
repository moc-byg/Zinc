package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const maxPatchBytes = 1024 * 1024

var patchHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func validatePatchPath(raw string) error {
	if strings.HasPrefix(raw, "\"") || strings.Contains(raw, "\t") {
		return errors.New("quoted or timestamped patch paths are not supported")
	}
	clean := filepath.Clean(filepath.FromSlash(raw))
	if filepath.IsAbs(clean) || clean == "." || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("unsafe patch path %q", raw)
	}
	first := strings.Split(filepath.ToSlash(clean), "/")[0]
	if first == ".git" || first == ".zinc" {
		return fmt.Errorf("patches may not modify %s", first)
	}
	return nil
}

func readAndValidatePatch(path string) ([]byte, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("read patch: %w", err)
	}
	if len(data) == 0 || len(data) > maxPatchBytes {
		return nil, "", fmt.Errorf("patch must be between 1 byte and %d bytes", maxPatchBytes)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.ContainsRune(text, 0) || strings.Contains(text, "GIT binary patch") ||
		strings.Contains(text, "Binary files ") {
		return nil, "", errors.New("binary patches are not supported")
	}
	if !strings.Contains(text, "diff --git ") || !strings.Contains(text, "@@ ") {
		return nil, "", errors.New("not a supported unified Git diff")
	}
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			fields := strings.Fields(line)
			if len(fields) != 4 || !strings.HasPrefix(fields[2], "a/") || !strings.HasPrefix(fields[3], "b/") {
				return nil, "", errors.New("unsupported or malformed diff header")
			}
			if err := validatePatchPath(strings.TrimPrefix(fields[2], "a/")); err != nil {
				return nil, "", err
			}
			if err := validatePatchPath(strings.TrimPrefix(fields[3], "b/")); err != nil {
				return nil, "", err
			}
		case strings.HasPrefix(line, "new file mode "),
			strings.HasPrefix(line, "deleted file mode "),
			strings.HasPrefix(line, "old mode "),
			strings.HasPrefix(line, "new mode "),
			strings.HasPrefix(line, "rename from "),
			strings.HasPrefix(line, "rename to "),
			strings.HasPrefix(line, "copy from "),
			strings.HasPrefix(line, "copy to "):
			return nil, "", errors.New("file creation, deletion, rename, copy, and mode changes are not supported yet")
		case strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ "):
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "--- "), "+++ "))
			if raw == "/dev/null" {
				return nil, "", errors.New("new and deleted files are not supported yet")
			}
			raw = strings.TrimPrefix(raw, "a/")
			raw = strings.TrimPrefix(raw, "b/")
			if err := validatePatchPath(raw); err != nil {
				return nil, "", err
			}
		}
	}
	hash := sha256.Sum256(data)
	return data, hex.EncodeToString(hash[:]), nil
}

func gitCommand(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("git %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return out, nil
}

func ensureCleanGitTree(root string) error {
	out, err := gitCommand(root, "status", "--porcelain")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) != "" {
		return errors.New("working tree is not clean; commit or safely save existing changes before applying a patch")
	}
	return nil
}

func runPatchPreview(root, patchPath string, output *strings.Builder) error {
	data, hash, err := readAndValidatePatch(patchPath)
	if err != nil {
		return err
	}
	if _, err := gitCommand(root, "apply", "--check", patchPath); err != nil {
		return fmt.Errorf("patch validation failed: %w", err)
	}
	fmt.Fprintf(output, "Patch SHA-256: %s\n", hash)
	fmt.Fprintf(output, "Patch size: %d bytes\n", len(data))
	fmt.Fprintln(output, "Validation: passed (git apply --check)")
	fmt.Fprintln(output, "\n--- Reviewed diff ---")
	writeColorizedDiff(output, data)
	fmt.Fprintln(output, "\nTo apply this exact diff, run:")
	fmt.Fprintf(output, "  zinc patch apply %s --approve %s\n", patchPath, hash)
	return nil
}

func applyApprovedPatch(root, patchPath, approval string) (string, error) {
	data, hash, err := readAndValidatePatch(patchPath)
	if err != nil {
		return "", err
	}
	if !patchHashPattern.MatchString(approval) || approval != hash {
		return "", fmt.Errorf("approval fingerprint mismatch; review the patch and use its exact SHA-256: %s", hash)
	}
	if err := ensureCleanGitTree(root); err != nil {
		return "", err
	}
	if _, err := gitCommand(root, "apply", "--check", patchPath); err != nil {
		return "", fmt.Errorf("patch validation failed: %w", err)
	}
	checkpointDir := filepath.Join(root, ".zinc", "checkpoints")
	if err := os.MkdirAll(checkpointDir, 0700); err != nil {
		return "", fmt.Errorf("create checkpoint directory: %w", err)
	}
	checkpointPath := filepath.Join(checkpointDir, hash+".patch")
	if err := os.WriteFile(checkpointPath, data, 0600); err != nil {
		return "", fmt.Errorf("save rollback checkpoint: %w", err)
	}
	if _, err := gitCommand(root, "apply", patchPath); err != nil {
		_ = os.Remove(checkpointPath)
		return "", err
	}
	return hash, nil
}

func revertPatch(root, hash string) error {
	if !patchHashPattern.MatchString(hash) {
		return errors.New("invalid checkpoint fingerprint")
	}
	checkpointPath := filepath.Join(root, ".zinc", "checkpoints", hash+".patch")
	if _, _, err := readAndValidatePatch(checkpointPath); err != nil {
		return fmt.Errorf("load checkpoint: %w", err)
	}
	if _, err := gitCommand(root, "apply", "--reverse", "--check", checkpointPath); err != nil {
		return fmt.Errorf("cannot safely revert checkpoint: %w", err)
	}
	if _, err := gitCommand(root, "apply", "--reverse", checkpointPath); err != nil {
		return err
	}
	if err := os.Remove(checkpointPath); err != nil {
		return fmt.Errorf("patch reverted, but checkpoint cleanup failed: %w", err)
	}
	return nil
}

func writeColorizedDiff(output *strings.Builder, data []byte) {
	color := os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if line == "" {
			continue
		}
		if !color {
			output.WriteString(line)
			continue
		}
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			output.WriteString(line)
		case strings.HasPrefix(line, "+"):
			output.WriteString("\x1b[32m" + line + "\x1b[0m")
		case strings.HasPrefix(line, "-"):
			output.WriteString("\x1b[31m" + line + "\x1b[0m")
		default:
			output.WriteString(line)
		}
	}
}
