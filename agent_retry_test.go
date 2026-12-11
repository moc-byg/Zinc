package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunAgentRetriesRejectedResponseAndAcceptsValidPatch(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)

	responses := []string{
		"Here is an explanation and some sample Go code, but no patch.",
		"\x60\x60\x60diff\ndiff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -1 +1 @@\n-old\n+new\n\x60\x60\x60",
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var got chatRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if !got.Stream {
			t.Error("expected streaming request")
		}
		if requests == 2 {
			if len(got.Messages) != 3 || !strings.Contains(got.Messages[2].Content, "Correction:") ||
				!strings.Contains(got.Messages[2].Content, "previous output was rejected") {
				t.Errorf("retry did not include concise corrective feedback: %#v", got.Messages)
			}
			if strings.Contains(got.Messages[2].Content, "Here is an explanation") {
				t.Error("retry unexpectedly resent the previous long response")
			}
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = fmt.Fprintf(w, "{\"message\":{\"role\":\"assistant\",\"content\":%s},\"done\":true}\n", mustJSON(responses[requests-1]))
	}))
	defer server.Close()

	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	if err := runAgent(cfg, "Suggest a small improvement to README.md", &output); err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if !strings.Contains(output.String(), "[retry 1/1]") {
		t.Fatalf("retry status missing: %s", output.String())
	}
	if !strings.Contains(output.String(), "Proposal saved: .zinc/proposals/") {
		t.Fatalf("valid retry was not saved: %s", output.String())
	}
	if got, err := os.ReadFile(filepath.Join(root, "README.md")); err != nil || string(got) != "old\n" {
		t.Fatalf("agent modified project file: %q, %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".zinc", "proposals"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one saved proposal, entries=%v err=%v", entries, err)
	}
}

func TestRunAgentStopsAfterOneRejectedRetry(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("unchanged\n"), 0600); err != nil {
		t.Fatal(err)
	}
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte("{\"message\":{\"role\":\"assistant\",\"content\":\"No patch, just an explanation.\"},\"done\":true}\n"))
	}))
	defer server.Close()
	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	if err := runAgent(cfg, "Improve README.md", &output); err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want exactly 2", requests)
	}
	if !strings.Contains(output.String(), "Proposal rejected after 2 attempt(s)") {
		t.Fatalf("final rejection missing: %s", output.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".zinc", "proposals")); !os.IsNotExist(err) {
		t.Fatalf("unexpected proposal directory after rejection, err=%v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "README.md")); err != nil || string(got) != "unchanged\n" {
		t.Fatalf("README changed: %q, %v", got, err)
	}
}

func mustJSON(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
