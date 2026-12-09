# ZINC

A Go-based local coding assistant designed to build and run on Android through Termux.

## Requirements

- Go 1.22 or newer
- [Ollama](https://ollama.com/) running locally

## Build on Termux

```sh
pkg update
pkg install golang git
git clone https://github.com/moc-byg/Zinc.git
cd Zinc
go build -o zinc .
./zinc help
```

## First run

Ollama is the default provider. ZINC checks `http://127.0.0.1:11434/api/tags` and discovers models already installed in Ollama.

```sh
zinc status
zinc models
zinc model <installed-model-name>
zinc chat
```

You can also send a single prompt:

```sh
zinc chat "Explain what this Go function does"
zinc agent "Add input validation to the configuration loader"
```

In interactive chat, type `/clear` to reset the conversation context or `/exit` to leave. The conversation is held in memory for that chat session only.\n\n## Coding agent (preview)\n\nRun `zinc agent "<task>"` from a project directory. ZINC selects task-relevant files first (up to 24 files and 32 KiB total context), prioritizing README.md for documentation tasks, then sends that context and your task to the selected Ollama model. Agent output is limited to 768 generated tokens for small local models. Explicit README.md tasks receive only README.md as project-file context, and the validator rejects proposals that touch any other file. The corrective retry does not resend the model's previous long response, keeping the second attempt focused and smaller. It requires a fenced unified diff, validates patch safety and whether the diff applies cleanly, and retries once with corrective feedback if the model returns prose, an invalid patch, or an unrelated README-task diff. If the retry also fails, ZINC reports the reason and makes no project changes. It shows progress stages, extracts a unified diff, checks that README tasks actually target README.md, saves valid proposals under `.zinc/proposals/`, validates them, and opens a colorized preview automatically. Ollama generation has a 15-minute request limit with a specific timeout hint. Insertions appear green and deletions red when ANSI color is enabled. Hidden directories (including `.git`), build output, dependency folders, and hidden files are excluded.\n\n**The agent remains approval-gated:** generating and previewing a proposal never changes project files or executes commands. Review the displayed diff, then apply only after approving its exact SHA-256 fingerprint. For a saved proposal, use the printed path with `zinc patch apply <path> --approve <sha256>`.

## Interactive patch review

Open a Codex-style terminal review for a saved proposal:

```sh
zinc patch review .zinc/proposals/<sha256>.patch
```

The review shows changed files, addition/deletion counts, the exact SHA-256 fingerprint, and a colorized diff. Use `v` to view the diff again, `a` to approve and apply, `r` to reject, or `q` to quit. Applying requires typing the complete fingerprint and still enforces a clean Git working tree. After applying, type `undo` to immediately roll back, or press Enter to keep the changes. A rollback checkpoint is retained and can also be reverted later with `zinc patch revert <sha256>`.

## Reviewed patch workflow

Save a proposed unified diff as a patch file, then inspect it:

```sh
zinc patch preview change.patch
# or open the interactive review
zinc patch review change.patch
```

Preview checks the patch with `git apply --check`, displays the exact diff, and prints its SHA-256 fingerprint. Applying requires that exact fingerprint:

```sh
zinc patch apply change.patch --approve <sha256>
```

Application requires a clean Git working tree. Binary changes, file additions/deletions, renames, copies, mode changes, and unsafe paths are rejected. ZINC saves a rollback patch under `.zinc/checkpoints/`.

Revert an applied patch with:

```sh
zinc patch revert <sha256>
```

Approval applies the reviewed patch only; ZINC does not execute commands suggested by the model.

## Other commands

```sh
zinc model                 # Show selected model
zinc provider              # Show active provider
zinc provider <name>       # Change provider
zinc provider ollama       # Re-enable Ollama discovery and chat
zinc version
```

Changing the provider away from `ollama` disables Ollama model discovery. Chat currently works with Ollama only; other providers are not implemented yet.

Configuration is stored in the platform's user config directory, under `zinc/config.json`.

## Current scope

ZINC currently provides configuration, provider selection, Ollama connectivity checks, installed-model discovery, and interactive/single-prompt Ollama chat, and a read-only coding-agent preview that gathers bounded project context and proposes changes. Validated patch application with explicit approval, interactive review, and rollback checkpoints is available.

## Tests

Run the Go test suite and build with:

```sh
go test ./...
go build ./...
```

## License

AGPL-3.0. See [LICENSE](LICENSE).
