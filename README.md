# ZINC

A Go-based local coding assistant foundation, designed to build and run on Android through Termux.

## Requirements

- Go 1.22 or newer
- [Ollama](https://ollama.com/) running locally for automatic model discovery

## Build on Termux

```sh
pkg update
pkg install golang git
git clone https://github.com/moc-byg/Zinc.git
cd Zinc
go build -o zinc .
./zinc help
```

## Commands

```sh
zinc status
zinc models
zinc model
zinc model <installed-model-name>
zinc provider
zinc provider <provider-name>
zinc version
```

Ollama is the default provider. ZINC checks the local Ollama API at `http://127.0.0.1:11434` and reads `/api/tags` to find models already installed on the device. The selected model is saved in the user config directory.

Changing the provider with `zinc provider <name>` disables Ollama model discovery. Set it back with `zinc provider ollama`.

Configuration is stored in the platform's user config directory, under `zinc/config.json`.

## Current scope

This first repository foundation provides configuration, provider selection, Ollama connectivity checks, and installed-model discovery. Chat, code-editing tools, project context, checkpoints, and the terminal UI are planned follow-on features.

## License

AGPL-3.0. See [LICENSE](LICENSE).
