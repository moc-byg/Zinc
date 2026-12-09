package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendChatUsesSelectedModelAndMessages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var got chatRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if got.Model != "test-model" {
			t.Errorf("model = %q, want test-model", got.Model)
		}
		if got.Stream {
			t.Error("expected non-streaming response")
		}
		if len(got.Messages) != 2 || got.Messages[0].Content != "hello" || got.Messages[1].Content != "hi" {
			t.Errorf("unexpected messages: %#v", got.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"Hello from test"}}`))
	}))
	defer server.Close()

	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	messages := []chatMessage{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "hi"},
	}
	answer, err := sendChat(server.Client(), cfg, messages)
	if err != nil {
		t.Fatalf("sendChat returned error: %v", err)
	}
	if answer != "Hello from test" {
		t.Fatalf("answer = %q", answer)
	}
}

func TestSendChatRequiresSelectedModel(t *testing.T) {
	cfg := Config{Provider: "ollama", OllamaURL: "http://127.0.0.1:11434"}
	_, err := sendChat(http.DefaultClient, cfg, []chatMessage{{Role: "user", Content: "hello"}})
	if err == nil || !strings.Contains(err.Error(), "no model selected") {
		t.Fatalf("expected missing-model error, got %v", err)
	}
}

func TestRunChatOneShot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"Test reply"}}`))
	}))
	defer server.Close()

	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	if err := runChat(cfg, strings.NewReader(""), &output, "Say hello"); err != nil {
		t.Fatalf("runChat returned error: %v", err)
	}
	if strings.TrimSpace(output.String()) != "Test reply" {
		t.Fatalf("unexpected output: %q", output.String())
	}
}


func TestSendChatStreamPrintsIncrementalChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got chatRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil { t.Fatalf("decode request: %v", err) }
		if !got.Stream { t.Error("expected streaming request") }
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte("{\\"message\\":{\\"role\\":\\"assistant\\",\\"content\\":\\"hello \\"},\\"done\\":false}\n"))
		_, _ = w.Write([]byte("{\\"message\\":{\\"role\\":\\"assistant\\",\\"content\\":\\"world\\"},\\"done\\":true}\n"))
	}))
	defer server.Close()
	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	answer, err := sendChatStream(server.Client(), cfg, []chatMessage{{Role:"user", Content:"hi"}}, &output)
	if err != nil { t.Fatalf("sendChatStream: %v", err) }
	if answer != "hello world" { t.Fatalf("answer = %q", answer) }
	if !strings.Contains(output.String(), "hello world") { t.Fatalf("stream not displayed: %q", output.String()) }
}func TestSendChatStreamPrintsIncrementalChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got chatRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil { t.Fatalf("decode request: %v", err) }
		if !got.Stream { t.Error("expected streaming request") }
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"hello "},"done":false}` + "\n"))
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"world"},"done":true}` + "\n"))
	}))
	defer server.Close()
	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	answer, err := sendChatStream(server.Client(), cfg, []chatMessage{{Role: "user", Content: "hi"}}, &output)
	if err != nil { t.Fatalf("sendChatStream: %v", err) }
	if answer != "hello world" { t.Fatalf("answer = %q", answer) }
	if !strings.Contains(output.String(), "hello world") { t.Fatalf("stream not displayed: %q", output.String()) }
}
