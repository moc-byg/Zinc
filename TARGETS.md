# ZINC — Product Targets & Development Roadmap

This document is the living checklist for ZINC's intended capabilities and product direction.

ZINC is a local-first coding assistant written in **Go**. It should work well on Termux/Android and Linux first, while keeping the architecture portable to other platforms. Ollama is the default local model provider. The goal is a capable, trustworthy coding assistant with a polished, genuinely graphical interface—not just a collection of terminal messages.

Items are targets, not promises that a feature already exists. Check an item only when it is implemented, tested, documented, and usable.

## Product principles

- [ ] **Local-first:** prefer local inference and local project processing; make network use explicit and understandable.
- [ ] **Go throughout:** keep the application and its core components in Go.
- [ ] **Safe by default:** inspect proposed changes, explain actions, and require approval before modifying project files or running consequential commands.
- [ ] **Responsive UX:** provide clear progress, useful errors, cancellation, and recovery instead of hanging or dumping raw output.
- [ ] **Portable:** support Termux on Android and mainstream Linux environments, with a path to other desktop platforms.
- [ ] **Transparent:** show which model/provider is active, what context is being used, and what files/actions the agent intends to touch.

## 1. Foundation, installation, and configuration

- [ ] Reliable version reporting and consistent version numbers across the CLI, UI, build metadata, and releases.
- [ ] Predictable installation, upgrade, and uninstall instructions for Termux and Linux.
- [ ] One unambiguous `zinc` executable on the user's PATH; detect and explain duplicate/older installations.
- [ ] First-run setup and configuration wizard.
- [x] Config file validation, defaults, migration between config versions, and helpful error messages.
- [x] Commands to inspect, edit, reset, import, and export configuration.
- [x] Environment-variable overrides for automation and advanced users.
- [ ] Clear diagnostics for missing dependencies, permissions, disk space, and connectivity.
- [ ] Cross-compilation and reproducible release builds.
- [x] Automated tests, formatting, static checks, and CI for supported platforms.

## 2. Models and inference providers

- [ ] Ollama remains the default provider.
- [ ] Automatically discover installed Ollama models and refresh the model list.
- [ ] Select, inspect, and persist the exact model identifier chosen by the user.
- [ ] Ensure every chat and agent request uses the selected model—never silently substitute a hard-coded model.
- [ ] Validate model availability before starting a task and explain how to resolve a missing-model error.
- [ ] Show model metadata when available: family, size, context length, and capabilities.
- [ ] Provider connection tests, timeouts, retry policy, cancellation, and actionable error messages.
- [ ] Streaming responses with graceful handling of interrupted connections.
- [ ] Configurable generation settings with safe defaults.
- [ ] Provider interface that allows additional backends without coupling agent logic to one API.
- [ ] Optional support for other local or remote providers, only with clear configuration and privacy disclosure.
- [ ] Keep provider credentials out of logs, source control, and diagnostic reports.

## 3. Chat and agent experience

- [ ] Interactive chat and one-shot prompt mode.
- [ ] Multi-turn conversation context with clear/reset controls.
- [ ] Dedicated agent mode for completing coding tasks across multiple files.
- [ ] Task planning: break a request into understandable, ordered steps.
- [ ] Ask focused clarification questions only when essential information is missing.
- [ ] Show the plan before execution and allow the user to revise or reject it.
- [ ] Track task state, progress, current step, and completed work.
- [ ] Support cancellation and safe interruption at every long-running stage.
- [ ] Recover from malformed model output, transient provider errors, and partial failures.
- [ ] Keep a useful task summary and explain what remains unfinished.
- [ ] Task history with reopen, inspect, rename, and delete controls.
- [ ] Multiple independent conversations/tasks without mixing their context.
- [ ] Session export and import in a documented format.

## 4. Project understanding and context

- [ ] Detect the project root and respect the user's chosen workspace.
- [ ] File tree and project overview.
- [ ] Respect `.gitignore` and configurable exclusion rules.
- [ ] Ignore generated, binary, oversized, and sensitive files by default.
- [ ] Build relevant context from project files instead of blindly sending the whole repository.
- [ ] Search files and symbols, with results linked to their locations.
- [ ] Understand common project metadata, languages, build systems, and test commands.
- [ ] Track context size and explain which files were included or omitted.
- [ ] Refresh context after edits and external file changes.
- [ ] Avoid leaking secrets from environment files, credentials, and private keys into prompts or logs.
- [ ] Allow users to inspect and control the context supplied to a model.

## 5. Code changes, patches, and review

- [ ] Generate structured file actions and patches rather than relying on ambiguous free-form instructions.
- [ ] Validate paths and reject traversal outside the selected workspace.
- [ ] Preview changes with readable, syntax-aware diffs.
- [ ] Show additions, deletions, and affected files before approval.
- [ ] Require explicit approval before applying each proposed change or clearly defined batch.
- [ ] Apply patches atomically where practical and preserve file permissions.
- [ ] Detect stale patches and concurrent file modifications.
- [ ] Support accepting, rejecting, or editing individual proposed changes.
- [ ] Provide undo/rollback for changes made by ZINC.
- [ ] Run formatting and relevant tests only with user authorization and clear command previews.
- [ ] Verify the resulting files and report test/build outcomes accurately.
- [ ] Never claim a patch or test succeeded unless the result was actually verified.
- [ ] Git-aware review: show working-tree state and avoid overwriting uncommitted user work.
- [ ] Optional Git branch/commit helpers with explicit confirmation before writes.

## 6. Actual graphical UI — major product target

**The goal is a real graphical application interface, not merely prettier terminal output or an elaborate TUI.** The interface should be modern, polished, and responsive, while preserving a usable CLI for scripting and headless workflows.

- [ ] Choose and document the graphical delivery approach (for example, a local web UI served by the Go application, with a path to a native desktop shell if justified).
- [ ] Launch the UI locally and open it in the user's browser; do not require a hosted account or cloud service for local workflows.
- [ ] Modern application shell with clear navigation, visual hierarchy, spacing, typography, icons, and consistent components.
- [ ] Dashboard showing workspace, active model/provider, recent tasks, and system/connection status.
- [ ] Chat workspace with readable message bubbles, code blocks, syntax highlighting, and copy controls.
- [ ] Streaming output that updates smoothly without flicker or layout jumps.
- [ ] Agent task view with plan, step progress, activity, and clear completion/failure states.
- [ ] File explorer and file preview.
- [ ] Diff/patch review screen with side-by-side and unified views.
- [ ] Approval controls that make pending file changes and commands unmistakable.
- [ ] Settings screens for provider, model, generation options, appearance, and workspace preferences.
- [ ] Task/session history with search and useful empty states.
- [ ] Toasts, inline validation, loading skeletons, confirmation dialogs, and helpful error screens.
- [ ] Keyboard navigation and shortcuts, with discoverable shortcut help.
- [ ] Light and dark themes, plus respect for system appearance where supported.
- [ ] Accessible contrast, focus indicators, semantic controls, and screen-reader-friendly labels.
- [ ] Avoid relying on color alone to communicate success, warnings, or errors.
- [ ] Keep the CLI fully functional; the graphical UI must complement rather than break terminal usage.

### Responsive design requirements

- [ ] Mobile-first layout that works on narrow Android phone screens.
- [ ] Adapt gracefully to tablets, laptops, and wide desktop displays.
- [ ] Navigation collapses appropriately on small screens without hiding essential actions.
- [ ] Touch-friendly controls and comfortable tap targets.
- [ ] No horizontal overflow in chat, diffs, settings, or file views.
- [ ] Code and diff panels remain readable on small screens, with deliberate horizontal scrolling where unavoidable.
- [ ] Handle portrait/landscape changes and browser resizing.
- [ ] Preserve task state and unsent input when navigating or resizing.
- [ ] Test on mobile browsers commonly used on Android as well as desktop browsers.
- [ ] Optimize rendering and memory use for lower-powered phones.

## 7. UI/backend architecture

- [ ] Keep agent, provider, project, patch, and task logic independent from the presentation layer.
- [ ] Define a stable internal API between the Go backend and graphical frontend.
- [ ] Use a documented local API and a reliable real-time channel for streaming events.
- [ ] Bind the local server to loopback by default; require deliberate configuration and safeguards before exposing it to a network.
- [ ] Protect local sessions and state-changing endpoints against unauthorized access from other origins.
- [ ] Validate all API inputs and return structured, actionable errors.
- [ ] Handle reconnects, interrupted streams, and stale UI state.
- [ ] Keep frontend assets versioned and packaged so normal installation does not depend on an internet connection.
- [ ] Add API and UI integration tests, including mobile viewport tests.

## 8. Terminal CLI and developer ergonomics

- [ ] Keep concise, consistent CLI commands for status, models, model selection, chat, agent, config, and version.
- [ ] Add `--help` and command-specific usage examples.
- [ ] Support quiet, verbose, and machine-readable output modes.
- [ ] Use terminal colors only when supported; respect no-color environments.
- [ ] Detect terminal width and avoid broken wrapping.
- [ ] Provide clear progress indicators without flooding logs.
- [ ] Ensure non-interactive commands work in scripts and CI.
- [ ] Keep terminal output useful even when the graphical UI is unavailable.

## 9. Security, privacy, and reliability

- [ ] Treat model output as untrusted input.
- [ ] Never execute model-generated shell commands automatically.
- [ ] Require explicit approval for file writes, command execution, network access, and other consequential actions.
- [ ] Restrict file operations to the selected workspace unless the user explicitly authorizes otherwise.
- [ ] Prevent path traversal, symlink escapes, and unsafe archive/file handling.
- [ ] Redact secrets and sensitive data from logs and diagnostics.
- [ ] Use conservative local server defaults and document network exposure risks.
- [ ] Set sensible limits for request size, response size, file size, and execution time.
- [ ] Handle crashes and interrupted operations without corrupting project files.
- [ ] Add security-focused tests for patch application, path handling, API access, and approval boundaries.
- [ ] Document exactly what data leaves the device for any remote provider.

## 10. Testing, documentation, and release quality

- [ ] Unit tests for configuration, provider clients, context selection, planning, patch validation, and task state.
- [ ] Integration tests using mock providers and temporary project directories.
- [ ] End-to-end tests for chat, planning, approval, patch application, and verification.
- [ ] Regression tests for every fixed bug.
- [ ] UI tests for mobile, tablet, and desktop layouts.
- [ ] Test low-resource environments and slow/interrupted model responses.
- [ ] Document installation, first-run setup, commands, configuration, providers, and troubleshooting.
- [ ] Maintain screenshots or short demos of the graphical UI as it evolves.
- [ ] Maintain a changelog and clear release notes.
- [ ] Publish checksums and versioned binaries for supported platforms.
- [ ] Keep a known-limitations section so users understand what is and is not supported.

## Suggested implementation order

1. **Reliability first:** configuration, model selection, provider errors, tests, and executable/version consistency.
2. **Agent foundations:** project context, planning, task state, structured actions, approval, patch review, and verification.
3. **Backend/UI boundary:** stable API, local server security, streaming events, and frontend packaging.
4. **Graphical UI MVP:** responsive mobile-first dashboard, chat, task progress, file explorer, and patch approval.
5. **Polish and accessibility:** themes, keyboard/touch interaction, responsive diffs, loading/error states, and performance.
6. **Expansion:** additional providers, richer project intelligence, Git helpers, session portability, and broader platform support.

## Definition of done

A feature is complete only when:

- [ ] It has a clear user-facing behavior and documented limitations.
- [ ] It is implemented in Go where it belongs in the application/backend.
- [ ] It has appropriate automated tests and regression coverage.
- [ ] Errors, cancellation, and partial failure are handled.
- [ ] It respects workspace boundaries and approval requirements.
- [ ] It works on the supported Termux/Linux environments.
- [ ] Any UI feature is tested at mobile and desktop sizes.
- [ ] Documentation is updated and the feature has been reviewed before merging.

---

This roadmap should evolve with the project. Add newly discovered requirements here, keep completed items checked, and split large targets into focused pull requests.
