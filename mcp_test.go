package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPStreamableHTTPInitializationDiscoveryAndTools(t *testing.T) {
	root := t.TempDir()
	writeMCPFile(t, root, "README.md", "hello\n")
	writeMCPFile(t, root, ".env", "secret-value")
	writeMCPFile(t, root, "private.pem", "private-key")
	writeMCPFile(t, root, ".zinc/state", "internal")
	writeMCPFile(t, root, ".git/config", "internal")
	ws := newTestMCPWorkspace(t, root)
	server := httptest.NewServer(newMCPHandler(ws))
	defer server.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatalf("initialize MCP session: %v", err)
	}
	defer session.Close()
	listed, err := session.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("discover tools: %v", err)
	}
	want := map[string]bool{"project_info": false, "list_files": false, "read_file": false, "git_status": false}
	for _, tool := range listed.Tools {
		if _, ok := want[tool.Name]; ok {
			want[tool.Name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("tool %q not discovered", name)
		}
	}
	info := callMCPTool(t, session, "project_info", map[string]any{})
	if !strings.Contains(info, ws.root) {
		t.Errorf("project_info lacks root: %s", info)
	}
	files := callMCPTool(t, session, "list_files", map[string]any{"limit": 10})
	if !strings.Contains(files, "README.md") || strings.Contains(files, ".env") || strings.Contains(files, ".git") || strings.Contains(files, ".zinc") || strings.Contains(files, "private.pem") {
		t.Errorf("unsafe or incomplete file list: %s", files)
	}
	read := callMCPTool(t, session, "read_file", map[string]any{"path": "README.md"})
	if !strings.Contains(read, "hello") {
		t.Errorf("unexpected read_file output: %s", read)
	}
	status := callMCPTool(t, session, "git_status", map[string]any{})
	if !strings.Contains(status, `"available":`) {
		t.Errorf("unexpected git_status result: %s", status)
	}
}

func TestMCPReadFileRejectsInvalidAndSensitivePaths(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeMCPFile(t, root, "ok.txt", "safe")
	writeMCPFile(t, root, ".env.local", "secret")
	writeMCPFile(t, root, "credentials.json", "secret")
	writeMCPFile(t, outside, "escape.txt", "outside")
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	ws := newTestMCPWorkspace(t, root)
	for _, path := range []string{"../outside", filepath.Join(outside, "escape.txt"), ".env.local", "credentials.json", "link/escape.txt", "missing.txt"} {
		if _, err := ws.readFile(path); err == nil {
			t.Errorf("read_file accepted %q", path)
		}
	}
	if _, err := ws.readFile("ok.txt"); err != nil {
		t.Errorf("read_file rejected allowed file: %v", err)
	}
}

func TestMCPWorkspaceRejectsInternalRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".git")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := newMCPWorkspace(root); err == nil {
		t.Fatal("accepted a Git metadata directory as workspace")
	}
}

func TestMCPRejectsInvalidArguments(t *testing.T) {
	root := t.TempDir()
	ws := newTestMCPWorkspace(t, root)
	httpServer := httptest.NewServer(newMCPHandler(ws))
	defer httpServer.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"read_file", map[string]any{}},
		{"read_file", map[string]any{"path": "../x"}},
		{"read_file", map[string]any{"path": 7}},
		{"read_file", map[string]any{"path": "x", "extra": true}},
		{"list_files", map[string]any{"limit": 501}},
		{"list_files", map[string]any{"limit": "many"}},
		{"git_status", map[string]any{"path": "x"}},
	} {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err == nil && (result == nil || !result.IsError) {
			t.Errorf("%s accepted invalid arguments %#v", tc.name, tc.args)
		}
	}
}

func TestMCPArgumentParserRejectsNonObjects(t *testing.T) {
	for _, input := range []string{"null", `"text"`, "[]", "not-json"} {
		var args mcpToolInput
		if err := jsonUnmarshalStrictObject(json.RawMessage(input), &args); err == nil {
			t.Errorf("accepted arguments %s", input)
		}
	}
	var args mcpToolInput
	if err := jsonUnmarshalStrictObject(json.RawMessage(`{"path":"a"}`), &args); err != nil {
		t.Fatalf("rejected object arguments: %v", err)
	}
}

func TestMCPListLimitAndBinarySizeRestrictions(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 4; i++ {
		writeMCPFile(t, root, filepath.Join("dir", string(rune('a'+i))+".txt"), "x")
	}
	writeMCPFile(t, root, "binary.dat", "a\x00b")
	writeMCPFile(t, root, "large.txt", strings.Repeat("x", mcpMaxReadBytes+1))
	ws := newTestMCPWorkspace(t, root)
	files, truncated, err := ws.listFiles(2)
	if err != nil || len(files) != 2 || !truncated {
		t.Fatalf("list limit: files=%v truncated=%v err=%v", files, truncated, err)
	}
	for _, name := range []string{"binary.dat", "large.txt"} {
		if _, err := ws.readFile(name); err == nil {
			t.Errorf("read_file accepted %s", name)
		}
	}
}

func TestMCPGitUnavailableBehavior(t *testing.T) {
	root := t.TempDir()
	ws := newTestMCPWorkspace(t, root)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git executable unavailable in test environment")
	}
	_ = git
	t.Setenv("PATH", t.TempDir())
	status, available := ws.gitStatus()
	if available || status != "Git is unavailable" {
		t.Fatalf("got status %q, available=%v", status, available)
	}
}

func TestMCPAddressMustBeLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:8080", "localhost:8080", ":8080", "bad"} {
		if err := requireLoopbackAddress(addr); err == nil {
			t.Errorf("accepted non-explicit loopback address %q", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:8765", "[::1]:8765"} {
		if err := requireLoopbackAddress(addr); err != nil {
			t.Errorf("rejected %s: %v", addr, err)
		}
	}
}

func TestMCPHTTPRejectsNonLoopbackHostsAndOrigins(t *testing.T) {
	ws := newTestMCPWorkspace(t, t.TempDir())
	server := httptest.NewServer(newMCPHandler(ws))
	defer server.Close()
	for _, tc := range []struct{ host, origin string }{
		{"attacker.example", ""},
		{"127.0.0.1", "https://attacker.example"},
	} {
		req, err := http.NewRequest(http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("host=%q origin=%q: status %d", tc.host, tc.origin, resp.StatusCode)
		}
	}
}

func callMCPTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	if result.IsError {
		t.Fatalf("call %s returned an error: %v", name, result.Content)
	}
	return result.Content[0].(*mcp.TextContent).Text
}

func writeMCPFile(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func newTestMCPWorkspace(t *testing.T, root string) *mcpWorkspace {
	t.Helper()
	ws, err := newMCPWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.dir.Close() })
	return ws
}
