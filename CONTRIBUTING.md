# Contributing to Astonish

Thank you for your interest in contributing to Astonish! This document provides the information you need to get started.

## Development Setup

### Prerequisites

- **Go 1.26+** (the version required by `go.mod`)
- **Node.js 24+** with npm
- **Make** (for build automation)
- **golangci-lint v2.12.x** (must match CI — see `.golangci-version` / `.github/workflows/lint.yml`)

### Getting Started

```bash
# Clone the repository
git clone https://github.com/SAP/astonish.git
cd astonish

# Build everything (UI + Go binary) — also installs git hooks
make build-all

# Or build components separately:
make setup-hooks # Point git at .githooks (golangci-lint required on commit)
make build-ui    # React frontend only
make build       # Go binary only
```

Install the same golangci-lint minor version as CI (`.golangci-version`):

```bash
brew install golangci-lint   # or pin via the official install script to v2.12.2
golangci-lint version        # expect 2.12.x
make lint                    # config verify + full lint (same as CI)
```

### Running Locally

```bash
# Run the CLI
go run .

# Run Astonish (production mode — serves built Studio UI)
make daemon

# Run in dev mode (live UI reload on http://localhost:5173)
make daemon-dev
```

## Project Structure

See [AGENTS.md](AGENTS.md) for a detailed breakdown. Key directories:

| Directory | Description |
|-----------|-------------|
| `cmd/astonish/` | CLI entry points |
| `pkg/agent/` | Agent execution logic |
| `pkg/api/` | HTTP handlers (REST API) |
| `pkg/config/` | YAML config loading |
| `pkg/launcher/` | Console/Studio launchers |
| `pkg/mcp/` | MCP server management |
| `pkg/provider/` | AI provider integrations |
| `pkg/tools/` | Built-in tools |
| `pkg/ui/` | TUI components |
| `web/src/` | React frontend |

## Testing

```bash
# Run all Go tests and the frontend Vitest suite
make test

# Run all Go tests
go test ./...

# Run a specific package
go test ./pkg/tools

# Run a specific test
go test ./pkg/tools -run TestFileTree

# Verbose output
go test -v ./pkg/tools -run TestFileTree

# With race detector
go test -race ./pkg/tools

# Lint the Go code (config verify + run; version must match .golangci-version)
make lint

# Frontend tests, type check, and lint
cd web && npm test
cd web && npm run typecheck
cd web && npm run lint
```

See [AGENTS.md](AGENTS.md) and [docs/architecture/testing.md](docs/architecture/testing.md) for the test tiers (pull-request, controlled integration, and E2E suites).

Pre-commit runs the same golangci-lint checks when Go or lint-config files are staged. Commits fail if golangci-lint is missing or the wrong minor version is installed (use `git commit --no-verify` only when necessary).

### Testing Guidelines

- Write tests for non-trivial functions
- Focus on core business logic (agent execution, tools, config)
- Use table-driven tests where appropriate
- Test files: `*_test.go` in the same package
- Use `t.TempDir()` (or a temporary directory removed with `t.Cleanup`) for temporary files
- Add or update Vitest coverage for frontend behavior changes

## Code Style

Subsystem-specific rules live in nested `AGENTS.md` files (for example [pkg/store/AGENTS.md](pkg/store/AGENTS.md)). Read the closest one before changing a subsystem; it overrides the general guidance here.

### Go

- **Imports**: stdlib, then external, then internal — separated by blank lines
- **Naming**: `PascalCase` exports, `camelCase` private, lowercase packages
- **Tags**: `yaml` and `json` with `omitempty` for optional fields
- **Errors**: return as last value, check immediately, wrap with `fmt.Errorf`
- **Comments**: avoid unless complex or non-obvious
- **Linting**: `golangci-lint run` (runs automatically via pre-commit hook)

### React/TypeScript

- New UI files are `.tsx`; legacy `.jsx` files remain but should not be copied as a starting point
- Functional components with hooks; one main component per file, default-exported
- Tailwind CSS v4 semantic tokens and the local primitives in `web/src/components/ui/` (see [docs/architecture/studio-ui-system.md](docs/architecture/studio-ui-system.md))
- ESLint config in `web/lint-tool/eslint.config.js` (re-exported by `web/eslint.config.js`)

## Pull Request Process

1. Create a feature branch from `main`
2. Make your changes with clear, focused commits
3. Ensure all tests pass: `make test` (Go and frontend)
4. Ensure lint and types are clean: `make lint`, `cd web && npm run lint`, and `cd web && npm run typecheck`
5. Write a descriptive PR title and summary
6. Request review

### Before Submitting

```bash
# Full validation
make build-all
make test
make lint
cd web && npm run lint && npm run typecheck
```

## Adding New Components

### New Tool

1. Create a file in `pkg/tools/` (e.g., `my_tool.go`)
2. Implement `Run(ctx tool.Context, args any) (map[string]any, error)`
3. Implement `Declaration() *genai.FunctionDeclaration` for the function schema
4. Register the tool in the agent setup
5. Write tests in `my_tool_test.go`

### New Provider

1. Create a package in `pkg/provider/` (e.g., `pkg/provider/mycloud/`)
2. Implement the `model.LLM` interface
3. Register in `pkg/provider/registry.go`
4. Add config support in `pkg/config/`

### New Channel

1. Create a package in `pkg/channels/` (e.g., `pkg/channels/slack/`)
2. Implement message handling and the channel interface
3. Add config support and register in the channel manager

## Reporting Issues

Please open an issue on GitHub with:
- A clear description of the problem or feature request
- Steps to reproduce (for bugs)
- Expected vs actual behavior
- Go version, OS, and relevant config (with secrets redacted)
