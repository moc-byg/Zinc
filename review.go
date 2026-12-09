package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type patchSummary struct {
	Files     []string
	Additions int
	Deletions int
}

func summarizePatch(data []byte) patchSummary {
	var summary patchSummary
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			fields := strings.Fields(line)
			if len(fields) == 4 {
				name := strings.TrimPrefix(fields[3], "b/")
				if !seen[name] {
					seen[name] = true
					summary.Files = append(summary.Files, name)
				}
			}
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			continue
		case strings.HasPrefix(line, "+"):
			summary.Additions++
		case strings.HasPrefix(line, "-"):
			summary.Deletions++
		}
	}
	return summary
}

func readReviewLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func runInteractivePatchReview(root, patchPath string, input io.Reader, output io.Writer) error {
	data, hash, err := readAndValidatePatch(patchPath)
	if err != nil {
		return err
	}
	if _, err := gitCommand(root, "apply", "--check", patchPath); err != nil {
		return fmt.Errorf("patch validation failed: %w", err)
	}

	summary := summarizePatch(data)
	reader := bufio.NewReader(input)
	fmt.Fprintln(output, "╭─ ZINC · PATCH REVIEW ─────────────────────────────────────╮")
	fmt.Fprintf(output, "│ Proposal  %-48s│\n", filepath.Base(patchPath))
	fmt.Fprintf(output, "│ Changes   %-4d file(s)   +%-5d additions   -%-5d deletions│\n",
		len(summary.Files), summary.Additions, summary.Deletions)
	fmt.Fprintln(output, "╰───────────────────────────────────────────────────────────╯")
	fmt.Fprintln(output, "Files:")
	for _, name := range summary.Files {
		fmt.Fprintf(output, "  • %s\n", name)
	}
	fmt.Fprintf(output, "\nFingerprint: %s\n", hash)
	fmt.Fprintln(output, "\n── Diff ─────────────────────────────────────────────────────")
	var colored strings.Builder
	writeColorizedDiff(&colored, data)
	_, _ = io.WriteString(output, colored.String())
	fmt.Fprintln(output, "\n── Review controls ─────────────────────────────────────────")
	fmt.Fprintln(output, "  [v] View diff again   [a] Approve and apply   [r] Reject   [q] Quit")

	for {
		fmt.Fprint(output, "\nzinc-review> ")
		action, readErr := readReviewLine(reader)
		if readErr != nil {
			if readErr == io.EOF {
				fmt.Fprintln(output, "\nReview closed. No files were changed.")
				return nil
			}
			return readErr
		}
		switch strings.ToLower(action) {
		case "v", "view":
			fmt.Fprintln(output, "\n── Diff ─────────────────────────────────────────────────────")
			colored.Reset()
			writeColorizedDiff(&colored, data)
			_, _ = io.WriteString(output, colored.String())
		case "r", "reject":
			fmt.Fprintln(output, "Proposal rejected. No files were changed.")
			return nil
		case "q", "quit":
			fmt.Fprintln(output, "Review closed. No files were changed.")
			return nil
		case "a", "apply":
			fmt.Fprintln(output, "To approve, enter the complete SHA-256 fingerprint shown above.")
			fmt.Fprint(output, "Fingerprint> ")
			approval, approvalErr := readReviewLine(reader)
			if approvalErr != nil {
				if approvalErr == io.EOF {
					fmt.Fprintln(output, "\nReview closed. No files were changed.")
					return nil
				}
				return approvalErr
			}
			checkpoint, applyErr := applyApprovedPatch(root, patchPath, approval)
			if applyErr != nil {
				fmt.Fprintf(output, "Not applied: %v\n", applyErr)
				continue
			}
			fmt.Fprintf(output, "\n✓ Patch applied. Rollback checkpoint: %s\n", checkpoint)
			fmt.Fprintf(output, "To revert later: zinc patch revert %s\n", checkpoint)
			fmt.Fprint(output, "Type 'undo' to revert it now, or press Enter to keep the changes: ")
			choice, undoErr := readReviewLine(reader)
			if undoErr != nil && undoErr != io.EOF {
				return undoErr
			}
			if strings.EqualFold(choice, "undo") {
				if err := revertPatch(root, checkpoint); err != nil {
					return fmt.Errorf("patch applied, but immediate rollback failed: %w", err)
				}
				fmt.Fprintln(output, "Patch reverted. Project files are back to their previous contents.")
				return nil
			}
			fmt.Fprintln(output, "Changes kept. Review complete.")
			return nil
		case "":
			continue
		default:
			fmt.Fprintln(output, "Choose v, a, r, or q.")
		}
	}
}

var _ = os.Stdin
