package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrioritizeAgentFilesPutsReadmeFirstForDocsTask(t *testing.T) {
	paths := []string{"agent.go", "README.md", "patch_apply_test.go", "docs/guide.md"}
	got := prioritizeAgentFiles(paths, "Suggest a small improvement to README.md")
	if len(got) != len(paths) || got[0] != "README.md" {
		t.Fatalf("README should be first for README task, got %#v", got)
	}
}

func TestTaskRequiresReadme(t *testing.T) {
	for _, task := range []string{"Improve README.md", "Update the documentation", "Fix the docs"} {
		if !taskRequiresReadme(task) {
			t.Errorf("taskRequiresReadme(%q) = false", task)
		}
	}
	if taskRequiresReadme("Fix the model selection command") {
		t.Error("ordinary coding task should not be treated as a README task")
	}
}

func TestDiffTouchesReadme(t *testing.T) {
	diff := "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -1 +1 @@\n-old\n+new\n"
	if !diffTouchesReadme(diff) {
		t.Fatal("expected README diff to be recognized")
	}
	if diffTouchesReadme("diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n") {
		t.Fatal("unrelated diff should not count as README change")
	}
	if strings.Contains(diff, "agent.go") {
		t.Fatal("test fixture unexpectedly mentions agent.go")
	}
}

func TestExplicitReadmeTaskDetection(t *testing.T) {
	if !taskExplicitlyTargetsReadme("Suggest a small improvement to README.md") {
		t.Fatal("expected explicit README task")
	}
	if taskExplicitlyTargetsReadme("Improve the documentation") {
		t.Fatal("generic documentation task should not be classified as README-only")
	}
}

func TestReadmeOnlyContextAndDiffValidation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Project\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "agent.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	context, err := collectProjectContextForTask(root, "Suggest a small improvement to README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(context, "FILE: README.md") || strings.Contains(context, "agent.go") {
		t.Fatalf("README task received unrelated context: %s", context)
	}

	readmeDiff := "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -1 +1 @@\n-old\n+new\n"
	if !diffOnlyTouchesReadme(readmeDiff) {
		t.Fatal("README-only diff should pass")
	}
	mixedDiff := readmeDiff + "diff --git a/agent.go b/agent.go\n--- a/agent.go\n+++ b/agent.go\n@@ -1 +1 @@\n-old\n+new\n"
	if diffOnlyTouchesReadme(mixedDiff) {
		t.Fatal("mixed-file diff must be rejected")
	}
}
