package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	mcpMaxReadBytes = 1 << 20
	mcpDefaultFiles = 200
	mcpMaxFiles     = 500
	mcpMaxGitBytes  = 32 * 1024
)

var likelySecretContent = regexp.MustCompile(`(?i)(api[_-]?key|secret|password|access[_-]?token|private[_-]?key)\s*["']?\s*[:=]\s*["']?[A-Za-z0-9_./+=-]{8,}`)
var privateKeyHeader = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)

type mcpWorkspace struct {
	root string
	dir  *os.Root
}

type mcpToolInput map[string]any

func runMCPCommand(args []string) error {
	if len(args) < 2 || args[1] != "serve" {
		return errors.New("usage: zinc mcp serve [--workspace <path>] [--addr 127.0.0.1:8765]")
	}
	root, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find project workspace: %w", err)
	}
	addr := "127.0.0.1:8765"
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--workspace":
			if i+1 >= len(args) {
				return errors.New("--workspace requires a path")
			}
			i++
			root = args[i]
		case "--addr":
			if i+1 >= len(args) {
				return errors.New("--addr requires host:port")
			}
			i++
			addr = args[i]
		default:
			return fmt.Errorf("unknown mcp serve option %q", args[i])
		}
	}
	if err := requireLoopbackAddress(addr); err != nil {
		return err
	}
	workspace, err := newMCPWorkspace(root)
	if err != nil {
		return err
	}
	defer workspace.dir.Close()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("start MCP listener on %s: %w", addr, err)
	}
	defer listener.Close()
	handler := newMCPHandler(workspace)
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	fmt.Fprintf(os.Stderr, "ZINC MCP server listening at http://%s/mcp (workspace: %s)\n", listener.Addr(), workspace.root)
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("MCP server stopped: %w", err)
	}
	return nil
}

func requireLoopbackAddress(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid MCP listen address %q: expected host:port", addr)
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || !ip.IsLoopback() {
		return errors.New("MCP server only supports explicit loopback IP addresses (127.0.0.1 or [::1])")
	}
	return nil
}

func newMCPWorkspace(root string) (*mcpWorkspace, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	if isExcludedMCPDirectory(filepath.Base(resolved)) {
		return nil, errors.New("workspace cannot be a sensitive or internal directory")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("workspace must be an existing directory: %s", root)
	}
	resolved = filepath.Clean(resolved)
	dir, err := os.OpenRoot(resolved)
	if err != nil {
		return nil, fmt.Errorf("open project workspace: %w", err)
	}
	return &mcpWorkspace{root: resolved, dir: dir}, nil
}

func isExcludedMCPDirectory(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".zinc", ".ssh", ".aws", ".config", ".codex", ".agents", ".cache", "vendor", "node_modules":
		return true
	default:
		return false
	}
}

func newMCPHandler(workspace *mcpWorkspace) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "zinc", Version: version}, nil)
	registerMCPTools(server, workspace)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHTTPHost(r.Host) || !isLoopbackHTTPOrigin(r.Header.Get("Origin")) {
			http.Error(w, "MCP endpoint accepts loopback clients only", http.StatusForbidden)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func isLoopbackHTTPHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHTTPOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && isLoopbackHTTPHost(u.Host)
}

func registerMCPTools(server *mcp.Server, ws *mcpWorkspace) {
	falseSchema := &jsonschema.Schema{Not: &jsonschema.Schema{}}
	emptySchema := &jsonschema.Schema{Type: "object", AdditionalProperties: falseSchema}
	pathSchema := &jsonschema.Schema{Type: "object", Properties: map[string]*jsonschema.Schema{"path": {Type: "string", MinLength: intPtr(1)}}, Required: []string{"path"}, AdditionalProperties: falseSchema}
	minLimit, maxLimit := float64(1), float64(mcpMaxFiles)
	listSchema := &jsonschema.Schema{Type: "object", Properties: map[string]*jsonschema.Schema{"limit": {Type: "integer", Minimum: &minLimit, Maximum: &maxLimit}}, AdditionalProperties: falseSchema}
	add := func(name, description string, schema *jsonschema.Schema, call func(context.Context, mcpToolInput) (any, error)) {
		server.AddTool(&mcp.Tool{Name: name, Description: description, InputSchema: schema}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args := mcpToolInput{}
			if req.Params != nil && len(req.Params.Arguments) > 0 {
				if err := jsonUnmarshalStrictObject(req.Params.Arguments, &args); err != nil {
					return mcpError(err), nil
				}
			}
			for key := range args {
				if _, ok := schema.Properties[key]; !ok {
					return mcpError(fmt.Errorf("unknown argument %q", key)), nil
				}
			}
			out, err := call(ctx, args)
			if err != nil {
				return mcpError(err), nil
			}
			return mcpJSONResult(out), nil
		})
	}
	add("project_info", "Return basic information about the selected ZINC workspace and its Git state.", emptySchema, func(context.Context, mcpToolInput) (any, error) {
		status, available := ws.gitStatus()
		return map[string]any{"root": ws.root, "name": filepath.Base(ws.root), "git_available": available, "git_status": status}, nil
	})
	add("list_files", "List safe, non-hidden files in the selected workspace. Optional limit is 1-500.", listSchema, func(_ context.Context, args mcpToolInput) (any, error) {
		limit := mcpDefaultFiles
		if v, ok := args["limit"]; ok {
			n, valid := v.(float64)
			if !valid || n < 1 || n > mcpMaxFiles || n != float64(int(n)) {
				return nil, errors.New("limit must be an integer from 1 to 500")
			}
			limit = int(n)
		}
		files, truncated, err := ws.listFiles(limit)
		return map[string]any{"files": files, "truncated": truncated, "limit": limit}, err
	})
	add("read_file", "Read a safe UTF-8 text file within the selected workspace (maximum 1 MiB).", pathSchema, func(_ context.Context, args mcpToolInput) (any, error) {
		path, ok := args["path"].(string)
		if !ok || strings.TrimSpace(path) == "" {
			return nil, errors.New("path must be a non-empty workspace-relative string")
		}
		content, err := ws.readFile(path)
		return map[string]any{"path": filepath.ToSlash(path), "content": content}, err
	})
	add("git_status", "Return the current Git working-tree status without modifying the workspace.", emptySchema, func(context.Context, mcpToolInput) (any, error) {
		status, available := ws.gitStatus()
		return map[string]any{"available": available, "status": status}, nil
	})
}

func (ws *mcpWorkspace) safePath(relative string) (string, error) {
	if strings.TrimSpace(relative) == "" || filepath.IsAbs(relative) || filepath.VolumeName(relative) != "" || strings.ContainsRune(relative, 0) {
		return "", errors.New("path must be a non-empty workspace-relative path")
	}
	for _, part := range strings.FieldsFunc(relative, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return "", errors.New("path traversal is not allowed")
		}
	}
	clean := path.Clean(filepath.ToSlash(relative))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("path escapes the workspace")
	}
	for _, part := range strings.Split(clean, "/") {
		if part == "" || strings.HasPrefix(part, ".") || part == "vendor" || part == "node_modules" {
			return "", errors.New("hidden or internal paths are not accessible")
		}
	}
	current := ""
	for _, part := range strings.Split(clean, "/") {
		if current == "" {
			current = part
		} else {
			current = filepath.Join(current, part)
		}
		info, err := ws.dir.Lstat(current)
		if err != nil {
			return "", fmt.Errorf("access workspace path: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symbolic links are not accessible")
		}
	}
	return filepath.FromSlash(clean), nil
}

func isSensitiveMCPFile(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	if strings.HasPrefix(base, ".env") || strings.Contains(base, "secret") || strings.Contains(base, "credential") || strings.Contains(base, "password") || strings.Contains(base, "token") {
		return true
	}
	if base == "id_rsa" || base == "id_ed25519" || base == "id_ecdsa" || base == "authorized_keys" || base == "known_hosts" {
		return true
	}
	switch strings.ToLower(filepath.Ext(base)) {
	case ".pem", ".key", ".p12", ".pfx", ".keystore", ".kdb", ".jks":
		return true
	}
	return false
}

func (ws *mcpWorkspace) readFile(relative string) (string, error) {
	if isSensitiveMCPFile(relative) {
		return "", errors.New("sensitive files are not accessible")
	}
	target, err := ws.safePath(relative)
	if err != nil {
		return "", err
	}
	info, err := ws.dir.Stat(target)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("only regular text files are accessible")
	}
	if info.Size() > mcpMaxReadBytes {
		return "", errors.New("file exceeds the 1 MiB read limit")
	}
	file, err := ws.dir.Open(target)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, mcpMaxReadBytes+1))
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	if len(data) > mcpMaxReadBytes || !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return "", errors.New("file is binary or exceeds the 1 MiB read limit")
	}
	if privateKeyHeader.Match(data) || likelySecretContent.Match(data) {
		return "", errors.New("file appears to contain a secret and is not accessible")
	}
	return string(data), nil
}

func (ws *mcpWorkspace) listFiles(limit int) ([]string, bool, error) {
	files := make([]string, 0, limit)
	truncated := false
	err := fs.WalkDir(ws.dir.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "." {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if strings.HasPrefix(name, ".") || isExcludedMCPDirectory(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() || strings.HasPrefix(name, ".") || isSensitiveMCPFile(name) {
			return nil
		}
		files = append(files, strings.TrimPrefix(path, "./"))
		if len(files) > limit {
			truncated = true
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("list workspace files: %w", err)
	}
	sort.Strings(files)
	if len(files) > limit {
		files = files[:limit]
	}
	return files, truncated, nil
}

func (ws *mcpWorkspace) gitStatus() (string, bool) {
	path, err := exec.LookPath("git")
	if err != nil {
		return "Git is unavailable", false
	}
	cmd := exec.Command(path, "-c", "core.fsmonitor=false", "status", "--short", "--branch", "--untracked-files=no")
	cmd.Dir = ws.root
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_OPTIONAL_LOCKS=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if systemRoot := os.Getenv("SystemRoot"); systemRoot != "" {
		cmd.Env = append(cmd.Env, "SystemRoot="+systemRoot)
	}
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	err = cmd.Run()
	if err != nil {
		return "Git repository unavailable", false
	}
	status := strings.TrimSpace(out.String())
	if out.truncated {
		status += "\n[status truncated at 32 KiB]"
	}
	return status, true
}

type limitedBuffer struct {
	bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.limit == 0 {
		b.limit = mcpMaxGitBytes
	}
	remaining := b.limit - b.Len()
	if remaining <= 0 {
		b.truncated = true
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = b.Buffer.Write(p[:remaining])
		b.truncated = true
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

func mcpError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

func mcpJSONResult(value any) *mcp.CallToolResult {
	data, _ := json.Marshal(value)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}
}

func jsonUnmarshalStrictObject(data json.RawMessage, target *mcpToolInput) error {
	if len(data) == 0 || string(data) == "null" {
		return errors.New("tool arguments must be a JSON object")
	}
	if err := json.Unmarshal(data, target); err != nil {
		return errors.New("tool arguments must be a JSON object")
	}
	if *target == nil {
		return errors.New("tool arguments must be a JSON object")
	}
	return nil
}

func intPtr(v int) *int { return &v }
