# ZINC

**A local, step-based and approval-gated coding assistant written in Go.**

ZINC connects to [Ollama](https://ollama.com/) to chat about code, plan project tasks, and carry out supported actions through its Go runtime. The agent shows its complete plan first, asks before starting, then validates and requests approval for each action individually. **It never executes an action without your approval.**

ZINC is designed to build and run in Android's Termux environment, as well as on other Go-supported platforms.

## What it can do

- Discover models already installed in your local Ollama instance.
- Chat with an Ollama model interactively or with a single prompt.
- Understand a task and create a structured execution plan without inventing unrelated work.
- Create directories and files, or replace existing text files with automatic backups, after individual approval.
- Inspect Git status, diffs, and recent commits, and run fixed Go test/build commands when --all-validated is enabled.
- Retry an invalid agent response once, then reject it safely if it is still invalid.
- Preview and interactively review patches, with insertions and deletions colorized in supported terminals.
- Require an exact SHA-256 fingerprint and a clean Git working tree before applying a legacy patch.
- Keep rollback checkpoints for patches applied through ZINC.

## Requirements

- Go 1.24 or newer (to build from source).
- Git (required for patch validation and application).
- An Ollama server reachable from the device or computer running ZINC.
- At least one model installed in Ollama.

ZINC's default Ollama address is `http://127.0.0.1:11434`. The Ollama server must be reachable at the configured address.

## Build on Android (Termux)

Install the build tools:

```sh
pkg update
pkg install golang git
```

Clone and build ZINC:

```sh
git clone https://github.com/moc-byg/Zinc.git
cd Zinc
go build -o zinc .
./zinc help
```

To make the command available from anywhere in Termux:

```sh
cp zinc "$PREFIX/bin/zinc"
chmod +x "$PREFIX/bin/zinc"
```

If you are on Linux or another Go-supported platform, install Go and Git for that platform, then run `go build -o zinc .` from the repository.

### Update an existing checkout

If you already cloned ZINC, switch to the latest `main` branch and pull the newest changes before rebuilding.

On Linux or Ubuntu, from inside the ZINC repository:

```sh
git switch main
git pull origin main
go build -o /usr/local/bin/zinc .
```

On Android (Termux), use the same Git commands, then build and install into Termux's executable directory:

```sh
git switch main
git pull origin main
go build -o zinc .
cp zinc "$PREFIX/bin/zinc"
chmod +x "$PREFIX/bin/zinc"
```

Check that the rebuilt CLI is the version you expect:

```sh
zinc version
zinc status
```

## First-time setup

Make sure Ollama is running and that it has at least one model installed. For example, if the Ollama command is available:

```sh
ollama list
# If needed, download a model with:
ollama pull <model-name>
```

Then use ZINC to detect and select an installed model:

```sh
zinc status
zinc models
zinc model <installed-model-name>
zinc status
```

The selected model is saved in ZINC's configuration. ZINC defaults to the Ollama API at `http://127.0.0.1:11434`.

Configuration is stored in `zinc/config.json` inside the operating system's user configuration directory. The settings include the provider, Ollama URL, and selected model.

Inspect the effective settings or restore the stored defaults with:

```sh
zinc config show
zinc config reset
zinc config set model llama3.2
zinc config export ./zinc-config.json
zinc config import ./zinc-config.json
```

Use `config set` with one of `provider`, `ollama-url`, or `model` to edit a stored value. Configuration files are versioned and older unversioned files receive current defaults when loaded. ZINC rejects unsupported future schema versions and invalid Ollama URLs with an actionable error. Environment variables override the stored values for a single process: `ZINC_PROVIDER`, `ZINC_OLLAMA_URL`, and `ZINC_MODEL`. Empty variables are ignored. `zinc config show` displays the effective values, including overrides; `set`, `export`, and `import` operate on stored values. Export writes a mode `0600` file and excludes environment overrides. `zinc config reset` resets the stored file, while any active environment overrides still apply.

## MCP connector

ZINC can expose a small set of read-only project tools through the official Go MCP SDK. An MCP client such as ChatGPT can provide the AI interface; ZINC remains the local workspace and project inspection layer. This connector does not add OpenAI as a model provider and does not depend on Ollama.

Build ZINC and start the server from the project directory:

```sh
go build -o zinc .
cd /path/to/project
/path/to/zinc mcp serve
```

The default endpoint is `http://127.0.0.1:8765/mcp`. Choose another project root or loopback port with:

```sh
zinc mcp serve --workspace /path/to/project --addr 127.0.0.1:9000
```

Configure an MCP-compatible client to use that Streamable HTTP endpoint and keep ZINC running while the client is connected. Client setup differs by product; use its Streamable HTTP or remote MCP server configuration and set the URL to the endpoint above. A local client on the same device can reach loopback directly.

The MCP URL is not a web page or a basic health-check URL. Opening it in a browser sends an ordinary GET, which is not an MCP initialization request. Streamable HTTP clients initialize and discover tools with JSON-RPC POST requests. The server's stateless mode does not offer a separate GET event stream; a GET without `Accept: text/event-stream` receives an HTTP 400, and a correctly negotiated GET receives HTTP 405. Use an MCP client to test the endpoint; the automated `go test ./...` suite includes a real SDK client initialization and tool discovery over HTTP.

The initial connector provides four tools:

- `project_info` reports the selected workspace root, its name, and Git status when available.
- `list_files` lists up to 500 non-hidden, non-sensitive workspace files.
- `read_file` reads a UTF-8 text file up to 1 MiB.
- `git_status` reports Git working-tree status without changing files.

The file tools stay inside the selected workspace, reject symbolic links and traversal, omit hidden/internal directories, and block common secret and key files. Git status is a fixed read-only command with untracked file names omitted. The server binds only to an explicit loopback IP; it does not accept public bind addresses or provide authentication, tunneling, file writes, patching, or command execution.

### ChatGPT compatibility

ChatGPT custom MCP connections depend on account and workspace permissions. OpenAI's current setup documentation lists ChatGPT Business and Enterprise/Edu workspaces for custom MCP connections; Business workspace admins/owners and Enterprise/Edu admins/owners or authorized members can create connections under workspace policy. Setup is on ChatGPT web and needs a reachable remote HTTPS MCP endpoint or a supported Secure MCP Tunnel for a server on a developer machine. This server is loopback-only, so ChatGPT's hosted service cannot connect to it directly. ZINC does not create a tunnel or expose itself publicly. Do not assume custom MCP connections work in the ChatGPT mobile app; OpenAI currently documents custom MCP connections as web-only. Check [OpenAI's current setup and availability requirements](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) for account, workspace, and client changes.

**Android ChatGPT:** the ChatGPT Android app cannot currently add a custom MCP server. A tunnel does not change that mobile-app limitation. For ChatGPT, use its supported web experience with an eligible account/workspace and an approved way to reach the server, such as OpenAI's Secure MCP Tunnel where available. ZINC's current milestone does not implement that tunnel connection, so do not expose its loopback server to the internet. For local Android testing today, use a separate Android MCP client that supports Streamable HTTP and connect it to `http://127.0.0.1:8765/mcp`; this does not connect the ChatGPT app to ZINC.

These tools only read project data, but their results are still sent to the connected MCP client and may be included in its AI context. Start ZINC only from a workspace you intend to share with that client. Review project files before connecting, keep credentials outside the workspace, and stop the server when it is no longer needed. The server does not log tool arguments or file contents.

## Commands

Run `zinc help` at any time to see the command list.

| Command | Purpose |
| --- | --- |
| `zinc status` | Show ZINC version, active provider, Ollama connection, and selected model. |
| `zinc models` | List models installed in Ollama; the selected model is marked with `*`. |
| `zinc model` | Show the selected model. |
| `zinc model <name>` | Select an installed Ollama model. |
| `zinc provider` | Show the active provider. |
| `zinc provider <name>` | Change the provider setting. |
| `zinc config show` | Show effective configuration values. |
| `zinc config reset` | Restore the default stored configuration. |
| `zinc config set <key> <value>` | Edit a stored provider, Ollama URL, or model setting. |
| `zinc config import <file>` | Validate and import a configuration file. |
| `zinc config export <file>` | Export stored configuration without environment overrides. |
| `zinc chat` | Start an interactive chat session. |
| `zinc chat "<prompt>"` | Send one prompt and exit. |
| `zinc agent "<task>"` | Plan the task and ask before each supported action. |
| `zinc agent` | Enter a multi-line task interactively; finish with `.done`. |
| `zinc agent --all-validated` | Enter a multi-line task with validated Git/Go actions enabled. |
| `zinc agent --all-validated "<task>"` | Also allow validated Git inspection and fixed Go test/build actions; approval is still required for every action. |
| `zinc agent --patch "<task>"` | Use the legacy read-only unified-diff proposer. |
| `zinc mcp serve` | Serve read-only project tools over loopback Streamable HTTP. |
| `zinc patch preview <file>` | Validate and display a patch and its fingerprint. |
| `zinc patch review <file>` | Open the interactive patch reviewer. |
| `zinc patch apply <file> --approve <sha256>` | Apply the exact reviewed patch. |
| `zinc patch revert <sha256>` | Revert a ZINC rollback checkpoint. |
| `zinc version` | Print the ZINC version. |

Changing the provider setting does not add support for another chat backend. **Ollama is currently the supported chat and agent provider.**

## Chat

Start a conversation:

```sh
zinc chat
```

Or send one prompt:

```sh
zinc chat "Explain what this Go function does"
```

Inside interactive chat:

- Type `/clear` to clear the conversation context.
- Type `/exit` or `/quit` to leave.

Conversation context is kept in memory for that chat session; it is not saved as chat history by ZINC.

## Coding agent

Run the agent from the root of the project it should work on:

~~~sh
cd /path/to/your/project
zinc agent "make a folder called ref"
~~~

For terminals or operating systems where entering a long quoted command is awkward, start the agent without a task argument:

~~~sh
zinc agent
~~~

Enter the task over multiple lines. Finish by typing `.done` on its own line; type `/cancel` to cancel. The same mode works with `zinc agent --all-validated`. Existing one-line task commands continue to work.

For example, a simple request such as `make a single hello.go file` uses a minimal Go Hello World starter template instead of asking what the file is for. ZINC still displays the exact file contents and requires the usual plan and per-action approvals.

The step-based agent:

1. Reads a bounded selection of supported project files (up to 24 files and 32 KiB total).
2. Asks the selected Ollama model to produce a structured plan for the exact task.
3. Requests clarification instead of inventing work when the task is ambiguous.
4. Displays the complete plan and asks whether to begin.
5. Validates each action, describes its exact target and effect, and asks for approval.
6. Executes only the approved action, verifies the result, then asks about the next action.
7. Stops the remaining plan if an action is rejected, fails, or no longer passes validation.

Supported default file actions are creating a directory, creating a new text file, and replacing an existing text file. Replaced files are backed up under .zinc/action-backups/. Paths must remain inside the project; hidden paths, Git metadata, ZINC internal data, symbolic links, and binary files are protected.

### All validated actions

Use the optional flag to enable additional fixed operations:

~~~sh
zinc agent --all-validated "inspect the Git changes and run the Go tests"
~~~

This enables Git status, Git diff, recent Git log, go test ./..., and go build ./.... These are predefined operations, not arbitrary shell commands. **The flag does not bypass approval:** ZINC still validates and asks before every individual action. There is no free-form shell execution.

### Legacy patch workflow

The original diff-proposal workflow remains available:

~~~sh
zinc agent --patch "suggest a small improvement to README.md"
~~~

It creates a validated patch proposal without applying it. Use the patch review/apply commands below to review and approve that exact diff.
## Review and apply a patch

You can review a proposal interactively:

```sh
zinc patch review .zinc/proposals/<sha256>.patch
```

The reviewer displays the changed files, addition/deletion counts, fingerprint, and diff. Controls:

| Key | Action |
| --- | --- |
| `v` | View the diff again. |
| `a` | Start approval and application. |
| `r` | Reject the proposal. |
| `q` | Quit without applying. |

To apply, enter the complete SHA-256 fingerprint when prompted. After application, enter `undo` to immediately revert, or press Enter to keep the changes.

You can also preview and apply a patch with separate commands:

```sh
zinc patch preview .zinc/proposals/<sha256>.patch
zinc patch apply .zinc/proposals/<sha256>.patch --approve <sha256>
```

The fingerprint must exactly match the patch being applied. ZINC also requires a clean Git working tree and rechecks that the patch applies before changing files.

ZINC currently rejects binary patches, file additions or deletions, renames, copies, mode changes, and unsafe paths. Applying a patch saves a rollback checkpoint under `.zinc/checkpoints/`. To revert it later, run:

```sh
zinc patch revert <sha256>
```

The checkpoint fingerprint is printed after a successful application.

## Troubleshooting

**Ollama is unavailable**

- Confirm the Ollama server is running.
- Confirm it is reachable at `http://127.0.0.1:11434`, ZINC's default address.
- Check `zinc status` again.

**No model is selected**

Run `zinc models`, then select one of the listed names with `zinc model <installed-model-name>`.

**The agent rejects a response**

Small models may return explanations or sample code instead of a valid unified diff. ZINC retries once and then rejects invalid output without applying it. Try a more specific, smaller task or a model better suited to coding.

**Patch application is blocked**

Check that you are in the intended Git project, that the working tree is clean, and that you are using the exact fingerprint printed for the current patch. Review the diff again before approving.

## Development

Run the Go tests and build locally:

```sh
go test ./...
go build ./...
```

## License

ZINC is licensed under the [GNU Affero General Public License v3.0](LICENSE).
