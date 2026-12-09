package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectProjectContextIncludesSourceAndSkipsPrivateDirs(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main"), 0600); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(root, ".git")
	if err := os.MkdirAll(hidden, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "config.json"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := collectProjectContext(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "FILE: main.go") || !strings.Contains(got, "package main") {
		t.Fatalf("source file missing from context: %q", got)
	}
	if strings.Contains(got, "secret") {
		t.Fatalf("hidden directory content leaked into context: %q", got)
	}
}

func TestCollectProjectContextRejectsEmptyProject(t *testing.T) {
	_, err := collectProjectContext(t.TempDir())
	if err == nil {
		t.Fatal("expected an error for a project with no supported text files")
	}
}

func TestRunAgentRequiresTask(t *testing.T) {
	err := runAgent(Config{}, "  ", &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "usage: zinc agent") {
		t.Fatalf("expected usage error, got %v", err)
	}
}


func TestExtractUnifiedDiffFromFence(t *testing.T) {
	answer := "Plan first.\n\n```diff\ndiff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n```"
	got := extractUnifiedDiff(answer)
	if !strings.HasPrefix(got, "diff --git a/main.go b/main.go") || !strings.Contains(got, "-old") || !strings.Contains(got, "+new") {
		t.Fatalf("unexpected extracted diff: %q", got)
	}
}

func TestExtractUnifiedDiffMissing(t *testing.T) {
	if got := extractUnifiedDiff("Only a plan, no patch."); got != "" {
		t.Fatalf("expected no diff, got %q", got)
	}
}
