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
```

In interactive chat, type `/clear` to reset the conversation context or `/exit` to leave. The conversation is held in memory for that chat session only.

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

ZINC currently provides configuration, provider selection, Ollama connectivity checks, installed-model discovery, and interactive/single-prompt Ollama chat. Project context, safe code-editing tools, checkpoints, and a richer terminal UI are planned follow-on features.

## Tests

Run the Go test suite and build with:

```sh
go test ./...
go build ./...
```

## License

AGPL-3.0. See [LICENSE](LICENSE).
