package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeTaskPlan(t *testing.T) {
	plan, err := decodeTaskPlan(`{"summary":"Create a folder","actions":[{"type":"create_directory","path":"ref","reason":"User requested it"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary != "Create a folder" || len(plan.Actions) != 1 {
		t.Fatalf("unexpected plan: %#v", plan)
	}
}

func TestDecodeTaskPlanClarification(t *testing.T) {
	plan, err := decodeTaskPlan(`{"needs_clarification":"What should change?","actions":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	if plan.NeedsClarification == "" {
		t.Fatal("expected clarification request")
	}
}

func TestDecodeTaskPlanRejectsUnsupportedAction(t *testing.T) {
	_, err := decodeTaskPlan(`{"summary":"Do something","actions":[{"type":"run_shell","reason":"test"}]}`)
	if err == nil || !strings.Contains(err.Error(), "unsupported action") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSafeTaskPathRejectsTraversalAndHiddenPaths(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"../outside", "/tmp/outside", ".git/config", ".zinc/state", "folder/.secret"} {
		if _, err := safeTaskPath(root, path); err == nil {
			t.Errorf("expected %q to be rejected", path)
		}
	}
}

func TestSafeTaskPathRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if _, err := safeTaskPath(root, "linked/file.txt"); err == nil {
		t.Fatal("expected symlink path rejection")
	}
}

func TestExecuteCreateDirectoryAndFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("context"), 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	dir := taskAction{Type: "create_directory", Path: "ref", Reason: "requested"}
	if err := validateTaskActionState(root, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := executeTaskAction(root, dir, &output); err != nil {
		t.Fatal(err)
	}
	file := taskAction{Type: "create_file", Path: "ref/notes.txt", Content: "hello\n", Reason: "requested"}
	if err := validateTaskActionState(root, file); err != nil {
		t.Fatal(err)
	}
	if _, err := executeTaskAction(root, file, &output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "ref", "notes.txt"))
	if err != nil || string(got) != "hello\n" {
		t.Fatalf("created content = %q, err=%v", got, err)
	}
}

func TestExecuteReplaceFileCreatesBackup(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "README.md")
	if err := os.WriteFile(path, []byte("before\n"), 0640); err != nil {
		t.Fatal(err)
	}
	action := taskAction{Type: "replace_file", Path: "README.md", Content: "after\n", Reason: "requested"}
	if err := validateTaskActionState(root, action); err != nil {
		t.Fatal(err)
	}
	result, err := executeTaskAction(root, action, &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, ".zinc/action-backups/") {
		t.Fatalf("backup not reported: %s", result)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "after\n" {
		t.Fatalf("updated content = %q, err=%v", got, err)
	}
	backups, err := filepath.Glob(filepath.Join(root, ".zinc", "action-backups", "*.bak"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("expected one backup, got %v, %v", backups, err)
	}
	old, err := os.ReadFile(backups[0])
	if err != nil || string(old) != "before\n" {
		t.Fatalf("backup = %q, err=%v", old, err)
	}
}

func TestRunTaskAgentRequiresPlanAndPerActionApproval(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("context"), 0600); err != nil {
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

	plan := taskPlan{Summary: "Create the requested reference folder and note", Actions: []taskAction{
		{Type: "create_directory", Path: "ref", Reason: "The user requested a folder named ref"},
		{Type: "create_file", Path: "ref/README.txt", Content: "Reference notes\n", Reason: "Add a short note inside the new folder"},
	}}
	encoded, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(mustJSONResponse(string(encoded)))
	}))
	defer server.Close()
	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	if err := runTaskAgent(cfg, "make a folder called ref and add a note", false, strings.NewReader("y\ny\ny\n"), &output); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "ref", "README.txt")); err != nil {
		t.Fatalf("approved actions did not complete: %v\n%s", err, output.String())
	}
	if strings.Count(output.String(), "Approve this exact action?") != 2 {
		t.Fatalf("expected per-action approval prompts: %s", output.String())
	}
}

func TestRunTaskAgentStopsWhenPlanDeclined(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("context"), 0600); err != nil {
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
	plan := `{"summary":"Create a folder","actions":[{"type":"create_directory","path":"ref","reason":"requested"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(mustJSONResponse(plan))
	}))
	defer server.Close()
	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	if err := runTaskAgent(cfg, "make a folder called ref", false, strings.NewReader("n\n"), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "ref")); !os.IsNotExist(err) {
		t.Fatalf("declined plan created directory, err=%v", err)
	}
}

func TestAllValidatedActionsAreExplicit(t *testing.T) {
	action := taskAction{Type: "git_status", Reason: "inspect project state"}
	if !taskActionNeedsAllValidated(action) {
		t.Fatal("git_status should require --all-validated")
	}
	if taskActionNeedsAllValidated(taskAction{Type: "create_file", Path: "x", Reason: "create"}) {
		t.Fatal("file creation should be available by default")
	}
}

func TestGitReadActionUsesFixedArguments(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("git", "init", root).Run(); err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	action := taskAction{Type: "git_status", Reason: "inspect status"}
	var output strings.Builder
	result, err := executeTaskAction(root, action, &output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "git status --short completed successfully") {
		t.Fatalf("unexpected result: %s", result)
	}
}

func mustJSONResponse(content string) []byte {
	data, err := json.Marshal(chatResponse{Message: chatMessage{Role: "assistant", Content: content}})
	if err != nil {
		panic(err)
	}
	return data
}

func TestValidateTaskActionShapeRejectsUnexpectedAndBinaryContent(t *testing.T) {
	cases := []taskAction{
		{Type: "create_directory", Path: "ref", Content: "ignored", Reason: "create folder"},
		{Type: "create_file", Path: "binary.dat", Content: "bad\x00data", Reason: "create file"},
	}
	for _, action := range cases {
		if err := validateTaskActionShape(action); err == nil {
			t.Errorf("expected action to be rejected: %#v", action)
		}
	}
}

func TestTaskActionStateFingerprintChangesWhenTargetChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "README.md")
	if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	action := taskAction{Type: "replace_file", Path: "README.md", Content: "after", Reason: "update"}
	first, err := taskActionStateFingerprint(root, action)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed externally"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := taskActionStateFingerprint(root, action)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("expected file-state fingerprint to change")
	}
}

func TestSendChatJSONRequestsJSONMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request chatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if request.Format != "json" {
			t.Errorf("format = %q, want json", request.Format)
		}
		if request.Options["num_predict"] != 1024 {
			t.Errorf("num_predict = %d, want 1024", request.Options["num_predict"])
		}
		if request.Options["temperature"] != 0 {
			t.Errorf("temperature = %d, want 0", request.Options["temperature"])
		}
		_, _ = w.Write(mustJSONResponse(`{"summary":"Create a file","actions":[{"type":"create_file","path":"hello_world.go","content":"package main\n","reason":"requested"}]}`))
	}))
	defer server.Close()

	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	answer, err := sendChatJSON(server.Client(), cfg, []chatMessage{{Role: "user", Content: "create a file"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeTaskPlan(answer); err != nil {
		t.Fatalf("JSON-mode response was not a valid plan: %v", err)
	}
}

func TestRunTaskAgentRetriesInvalidPlannerResponse(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("test project"), 0600); err != nil {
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
		if requests == 1 {
			_, _ = w.Write(mustJSONResponse("I will create the requested file now."))
			return
		}
		_, _ = w.Write(mustJSONResponse(`{"summary":"Create hello_world.go","actions":[{"type":"create_file","path":"hello_world.go","content":"package main\n","reason":"The user requested this file"}]}`))
	}))
	defer server.Close()

	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	if err := runTaskAgent(cfg, "make a simple hello_world.go file with package main", false, strings.NewReader("y\ny\n"), &output); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("planner requests = %d, want 2; output: %s", requests, output.String())
	}
	if _, err := os.Stat(filepath.Join(root, "hello_world.go")); err != nil {
		t.Fatalf("corrected plan did not create approved file: %v\n%s", err, output.String())
	}
	if !strings.Contains(output.String(), "Requesting one correction") {
		t.Fatalf("expected correction message, got: %s", output.String())
	}
}

func TestTaskNeedsExistingFileContext(t *testing.T) {
	cases := []struct {
		task string
		want bool
	}{
		{task: "make a simple hello_world.go file", want: false},
		{task: "make a folder called ref", want: false},
		{task: "update README.md with build instructions", want: true},
		{task: "fix the bug in main.go", want: true},
		{task: "add a test to runtime_test.go", want: true},
	}
	for _, test := range cases {
		if got := taskNeedsExistingFileContext(test.task); got != test.want {
			t.Errorf("taskNeedsExistingFileContext(%q) = %v, want %v", test.task, got, test.want)
		}
	}
}

func TestReadMultilineAgentTaskPreservesLinesAndBlankLines(t *testing.T) {
	input := bufio.NewReader(strings.NewReader("Create a Go file.\nName it hello.go.\n\nInclude a main function.\n.done\ny\n"))
	var output strings.Builder
	task, err := readMultilineAgentTask(input, &output)
	if err != nil {
		t.Fatal(err)
	}
	want := "Create a Go file.\nName it hello.go.\n\nInclude a main function."
	if task != want {
		t.Fatalf("task = %q, want %q", task, want)
	}
	remaining, err := input.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if remaining != "y\n" {
		t.Fatalf("buffered reader lost subsequent approval input: %q", remaining)
	}
}

func TestReadMultilineAgentTaskCancelAndEmpty(t *testing.T) {
	if _, err := readMultilineAgentTask(bufio.NewReader(strings.NewReader("/cancel\n")), &strings.Builder{}); err == nil {
		t.Fatal("expected cancellation error")
	}
	if _, err := readMultilineAgentTask(bufio.NewReader(strings.NewReader(".done\n")), &strings.Builder{}); err == nil {
		t.Fatal("expected empty task error")
	}
}

func TestSimpleGoFileCreationPlan(t *testing.T) {
	plan, ok := simpleGoFileCreationPlan("make a single hello.go file")
	if !ok {
		t.Fatal("expected simple Go file request to produce a default plan")
	}
	if len(plan.Actions) != 1 {
		t.Fatalf("got %d actions, want 1", len(plan.Actions))
	}
	action := plan.Actions[0]
	if action.Type != "create_file" || action.Path != "hello.go" {
		t.Fatalf("unexpected action: %#v", action)
	}
	if !strings.Contains(action.Content, "package main") || !strings.Contains(action.Content, "Hello, world!") {
		t.Fatalf("unexpected starter content: %q", action.Content)
	}
}

func TestSimpleGoFileCreationPlanDoesNotHandleEditsOrMissingFilename(t *testing.T) {
	cases := []string{
		"edit hello.go",
		"update hello.go",
		"make a Go file",
		"create a folder named hello.go and then update it",
		"make a folder called hello.go",
	}
	for _, task := range cases {
		if _, ok := simpleGoFileCreationPlan(task); ok {
			t.Errorf("unexpected fallback for task %q", task)
		}
	}
}

func TestRunTaskAgentCreatesSimpleGoFileWithoutModelCall(t *testing.T) {
	root := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)

	cfg := Config{Provider: "ollama", OllamaURL: "http://127.0.0.1:1"}
	var output strings.Builder
	if err := runTaskAgent(cfg, "make a single hello.go file", true, strings.NewReader("y\ny\n"), &output); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "hello.go"))
	if err != nil {
		t.Fatalf("expected hello.go to be created: %v\n%s", err, output.String())
	}
	if !strings.Contains(string(data), "fmt.Println(\"Hello, world!\")") {
		t.Fatalf("unexpected file content: %s", data)
	}
	if !strings.Contains(output.String(), "Approve this exact action?") || !strings.Contains(output.String(), "Verified:") {
		t.Fatalf("expected normal approval and verification flow, got: %s", output.String())
	}
}

func TestRunTaskAgentReconsidersUnnecessaryProjectContextClarification(t *testing.T) {
	root := t.TempDir()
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
		var content string
		switch requests {
		case 1:
			content = `{"needs_clarification":"Please provide project context","actions":[]}`
		case 2:
			plan := taskPlan{
				Summary: "Create a C Hello World program",
				Actions: []taskAction{{
					Type:    "create_file",
					Path:    "hello.c",
					Content: "#include <stdio.h>\n\nint main(void) {\n    printf(\"Hello, world!\\n\");\n    return 0;\n}\n",
					Reason:  "The user requested a new C program that displays Hello World in the terminal.",
				}},
			}
			data, marshalErr := json.Marshal(plan)
			if marshalErr != nil {
				t.Errorf("marshal test plan: %v", marshalErr)
			}
			content = string(data)
		default:
			t.Errorf("unexpected planner request %d", requests)
			content = `{}`
		}
		_, _ = w.Write(mustJSONResponse(content))
	}))
	defer server.Close()

	cfg := Config{Provider: "ollama", OllamaURL: server.URL, Model: "test-model"}
	var output strings.Builder
	task := "create a file and name it hello.c\nprogram it to display hello world in terminal"
	if err := runTaskAgent(cfg, task, false, strings.NewReader("y\ny\n"), &output); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("planner requests = %d, want 2; output: %s", requests, output.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "hello.c"))
	if err != nil {
		t.Fatalf("reconsidered plan did not create approved file: %v\\n%s", err, output.String())
	}
	if !strings.Contains(string(data), "printf") || !strings.Contains(string(data), "Hello, world!") {
		t.Fatalf("unexpected generated C source: %s", data)
	}
	if !strings.Contains(output.String(), "Checking whether clarification is actually necessary") ||
		!strings.Contains(output.String(), "Approve this exact action?") ||
		!strings.Contains(output.String(), "Verified:") {
		t.Fatalf("expected reconsideration, approval, and verification flow: %s", output.String())
	}
}
