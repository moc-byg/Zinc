package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeReviewPatch(t *testing.T) (string, string) {
	t.Helper()
	patch := "diff --git a/sample.txt b/sample.txt\n--- a/sample.txt\n+++ b/sample.txt\n@@ -1 +1 @@\n-before\n+after\n"
	path := filepath.Join(t.TempDir(), "review.patch")
	if err := os.WriteFile(path, []byte(patch), 0600); err != nil {
		t.Fatal(err)
	}
	_, hash, err := readAndValidatePatch(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, hash
}

func TestSummarizePatch(t *testing.T) {
	data := []byte("diff --git a/one.go b/one.go\n--- a/one.go\n+++ b/one.go\n@@ -1,2 +1,3 @@\n-old\n+new\n+extra\n context\ndiff --git a/two.go b/two.go\n--- a/two.go\n+++ b/two.go\n@@ -1 +1 @@\n-x\n+y\n")
	got := summarizePatch(data)
	if len(got.Files) != 2 || got.Additions != 3 || got.Deletions != 2 {
		t.Fatalf("unexpected summary: %#v", got)
	}
}

func TestInteractiveReviewRejectLeavesFilesUnchanged(t *testing.T) {
	root := initTestGitRepo(t)
	patchPath, _ := writeReviewPatch(t)
	var output strings.Builder
	if err := runInteractivePatchReview(root, patchPath, strings.NewReader("r\n"), &output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "sample.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "before\n" {
		t.Fatalf("rejected review changed file: %q", got)
	}
	if !strings.Contains(output.String(), "Proposal rejected") {
		t.Fatalf("missing rejection message: %s", output.String())
	}
}

func TestInteractiveReviewApprovalAndKeep(t *testing.T) {
	root := initTestGitRepo(t)
	patchPath, hash := writeReviewPatch(t)
	input := strings.NewReader("a\n" + hash + "\n\n")
	var output strings.Builder
	if err := runInteractivePatchReview(root, patchPath, input, &output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "sample.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "after\n" {
		t.Fatalf("approved review did not apply patch: %q", got)
	}
	if !strings.Contains(output.String(), "Changes kept") {
		t.Fatalf("missing completion message: %s", output.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".zinc", "checkpoints", hash+".patch")); err != nil {
		t.Fatalf("rollback checkpoint missing: %v", err)
	}
}

func TestInteractiveReviewCanUndoImmediately(t *testing.T) {
	root := initTestGitRepo(t)
	patchPath, hash := writeReviewPatch(t)
	input := strings.NewReader("a\n" + hash + "\nundo\n")
	var output strings.Builder
	if err := runInteractivePatchReview(root, patchPath, input, &output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "sample.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "before\n" {
		t.Fatalf("immediate undo did not restore file: %q", got)
	}
	if !strings.Contains(output.String(), "Patch reverted") {
		t.Fatalf("missing undo message: %s", output.String())
	}
}
