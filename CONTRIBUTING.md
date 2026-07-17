# Contributing

## Development Requirements
- Go 1.25+
- `golangci-lint` installed locally

## Project Layout Guidelines
- The single binary entry point is `main.go`; commands live in `internal/cli`.
- Keep non-exported server internals in `internal/...`.
- Keep reusable libraries for external consumers in `pkg/...` (plugin SDK, API client).
- New server capabilities should be plugins (`internal/plugins/<name>`) that talk to the
  NATS bus; see `pkg/plugin` for the SDK.
- Keep modules small and focused by responsibility.

## Coding Conventions
- Use the Go standard library first when possible.
- Return wrapped errors with context (for example: `fmt.Errorf("load config: %w", err)`).
- Keep functions short and clear; extract helpers when logic grows.
- Prefer constructor + option patterns for reusable packages.
- Avoid package-level mutable state unless strictly required.

## Quality Gates
Run these before opening a PR:

```sh
make verify
```

If `golangci-lint` is available, also run:

```sh
make lint
```

## Testing
- The repository enforces **100% statement coverage** (`make cover`); new code must ship
  with tests that keep the gate green.
- Co-locate tests with the package under test.
- Use `httptest` for HTTP boundaries and the embedded NATS server for bus boundaries.
- Favor table-driven tests for parser and router logic.
