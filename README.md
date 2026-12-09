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

In interactive chat, type `/clear` to reset the conversation context or `/exit` to leave. The conversation is held in memory for that chat session only.\n\n## Coding agent (preview)\n\nRun `zinc agent "<task>"` from a project directory. ZINC reads a bounded set of supported text files (up to 40 files and 64 KiB total context), sends that context and your task to the selected Ollama model, and asks it for an implementation plan and unified-diff proposal. Hidden directories (including `.git`), build output, dependency folders, and hidden files are excluded.\n\n**This preview is read-only:** it displays a proposal but does not edit files or execute commands. Review any suggested patch before applying it yourself. Use `zinc patch preview`, then apply only after reviewing the displayed diff and approving its exact SHA-256 fingerprint.

## Reviewed patch workflow

Save a proposed unified diff as a patch file, then inspect it:

```sh
zinc patch preview change.patch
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

ZINC currently provides configuration, provider selection, Ollama connectivity checks, installed-model discovery, and interactive/single-prompt Ollama chat, and a read-only coding-agent preview that gathers bounded project context and proposes changes. Validated patch application with explicit approval and rollback checkpoints is available.

## Tests

Run the Go test suite and build with:

```sh
go test ./...
go build ./...
```

## License

AGPL-3.0. See [LICENSE](LICENSE).
