package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initTestGitRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{{"init"}, {"config", "user.email", "zinc-test@example.invalid"}, {"config", "user.name", "ZINC Test"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "sample.txt"), []byte("before\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "sample.txt"}, {"commit", "-m", "initial"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
	}
	return root
}

func TestApplyApprovedPatchRequiresExactFingerprintAndCanRevert(t *testing.T) {
	root := initTestGitRepo(t)
	patch := "diff --git a/sample.txt b/sample.txt\n--- a/sample.txt\n+++ b/sample.txt\n@@ -1 +1 @@\n-before\n+after\n"
	patchPath := filepath.Join(t.TempDir(), "change.patch")
	if err := os.WriteFile(patchPath, []byte(patch), 0600); err != nil {
		t.Fatal(err)
	}
	_, hash, err := readAndValidatePatch(patchPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := applyApprovedPatch(root, patchPath, strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected fingerprint mismatch")
	}
	if _, err := applyApprovedPatch(root, patchPath, hash); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "sample.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "after\n" {
		t.Fatalf("file after apply = %q", got)
	}
	if err := revertPatch(root, hash); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(filepath.Join(root, "sample.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "before\n" {
		t.Fatalf("file after revert = %q", got)
	}
}
