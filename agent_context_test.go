package main

import (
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
