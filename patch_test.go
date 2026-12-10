package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAndValidatePatch(t *testing.T) {
	patch := "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n"
	path := filepath.Join(t.TempDir(), "change.patch")
	if err := os.WriteFile(path, []byte(patch), 0600); err != nil {
		t.Fatal(err)
	}
	data, hash, err := readAndValidatePatch(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || len(hash) != 64 {
		t.Fatalf("unexpected result: %d bytes, hash %q", len(data), hash)
	}
}

func TestReadAndValidatePatchRejectsUnsafePath(t *testing.T) {
	patch := "diff --git a/../outside b/../outside\n--- a/../outside\n+++ b/../outside\n@@ -1 +1 @@\n-old\n+new\n"
	path := filepath.Join(t.TempDir(), "unsafe.patch")
	if err := os.WriteFile(path, []byte(patch), 0600); err != nil {
		t.Fatal(err)
	}
	_, _, err := readAndValidatePatch(path)
	if err == nil || !strings.Contains(err.Error(), "unsafe patch path") {
		t.Fatalf("expected unsafe path error, got %v", err)
	}
}

func TestReadAndValidatePatchRejectsBinaryAndDeletion(t *testing.T) {
	for name, patch := range map[string]string{
		"binary": "diff --git a/a b/a\nGIT binary patch\n",
		"delete": "diff --git a/a b/a\ndeleted file mode 100644\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.patch")
			if err := os.WriteFile(path, []byte(patch), 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := readAndValidatePatch(path); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestWriteColorizedDiff(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	var output strings.Builder
	writeColorizedDiff(&output, []byte("--- a/main.go\n+++ b/main.go\n-old\n+new\n context\n"))
	got := output.String()
	if !strings.Contains(got, "\x1b[31m-old") || !strings.Contains(got, "\x1b[32m+new") {
		t.Fatalf("expected red deletion and green insertion, got %q", got)
	}
	if strings.Contains(got, "\x1b[31m---") || strings.Contains(got, "\x1b[32m+++") {
		t.Fatalf("diff headers should not be colored as changed lines: %q", got)
	}
}

func TestWriteColorizedDiffHonorsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "xterm")
	var output strings.Builder
	writeColorizedDiff(&output, []byte("-old\n+new\n"))
	if strings.Contains(output.String(), "\x1b[") {
		t.Fatalf("unexpected ANSI escape with NO_COLOR set: %q", output.String())
	}
}
