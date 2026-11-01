# Dyad — Engineering Guide for Agents

Dyad is a local-first, TUI-first project tracker and operational ledger for humans and AI coding agents.

Product behavior is defined by `agent_native_project_tracker_specification.md`. `README.md` is the public overview. This file is the engineering contract for the repository. Follow it unless a task explicitly overrides it. If the code and this document disagree, fix both in the same change.

## Self-tracking

This repository is tracked by Dyad itself: the project is registered in the central XDG database and non-trivial work is recorded as Dyad tasks. Prefer the tool over ad-hoc notes.

- Use the MCP server (`dyad mcp`) when your client supports it; it exposes the task tools directly.
- Otherwise run the binary from source: `go run ./cmd/dyad task list`, `go run ./cmd/dyad task add ...`, and so on.
- Claim a task before starting it, and update its status as you work. Claim metadata is advisory and never an authorization gate.

## 1. Non-negotiables

- DO NOT COMMIT UNTRACKED FILES THAT ISN'T ORIGINATED FROM YOUR CHANGES.
- Keep persistent Dyad state in XDG paths (`~/.config/dyad/` or `$XDG_CONFIG_HOME/dyad/`). Never write databases or attachments into a repository.
- MCP stdout is protocol. Never print logs, debug output, or human text to stdout from `dyad mcp`.
- Never do disk, network, subprocess, or other blocking I/O in `tea.Update`. Use `tea.Cmd`.
- Business logic belongs in feature packages, not CLI, MCP, TUI, or SQLite adapters.
- Run `gofmt`, `go vet ./...`, and `go test ./...` before declaring work complete.
- Do not reformat or rewrite unrelated files in the same change.
- Do not add a dependency without a concrete reason and a note in the change description.

## 2. Commands

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
go run ./cmd/dyad
```

The module path is `github.com/albetnov/dyad`.

## 3. Repository architecture

The architecture is **feature-first domain packages with transport/storage adapters at the edge**. MCP, CLI, TUI, and SQLite are adapters, not features.

```text
cmd/dyad/main.go

internal/
  app/           # composition root: open DB, construct services, wire adapters
  config/        # XDG paths; config.toml later
  core/          # small shared kernel: IDs, Clock, sentinel errors
  project/       # feature: model, service, repository port
  task/          # feature: model, status machine, service, repository port
  store/
    sqlite/      # adapter: GORM row models, AutoMigrate, repository implementations
  cli/           # adapter: Cobra commands, plain/JSON output
  mcp/           # adapter: stdio MCP server and tool handlers
  tui/           # adapter: Bubble Tea root model and components (later)
```

Future features follow the same shape:

```text
internal/decision/     # architectural decision records
internal/question/     # contextual open questions
internal/release/      # milestones and release metadata
internal/attachment/   # attachment metadata and indexing
internal/search/       # FTS and cross-project search
```

Each feature owns:

- its domain types and invariants;
- its use-case service;
- the repository interface it needs.

Adapters are grouped by delivery mechanism:

- SQLite implementations live in `internal/store/sqlite`;
- CLI commands live in `internal/cli`;
- MCP tools live in `internal/mcp`;
- Bubble Tea models and views live in `internal/tui`.

### Dependency rule

```text
cmd/dyad
   └── internal/app
         ├── internal/cli
         ├── internal/mcp
         ├── internal/tui
         ├── internal/project ──> internal/core
         ├── internal/task ─────> internal/core
         └── internal/store/sqlite ──> internal/project, internal/task, internal/core
```

- `internal/core` imports only the standard library.
- Feature packages import `internal/core` and the standard library. They never import `cli`, `mcp`, `tui`, or `store`.
- Adapters import feature packages and `core`; they never import each other.
- `internal/app` is the only place that wires concrete implementations.
- Interfaces are defined by the consumer and kept small.
- Do not create `utils`, `common`, or `helpers` packages. If code is shared, give it a real domain name.
- Do not create empty placeholder packages. Add a package when its first real implementation lands.

### Adding a feature

1. Create `internal/<feature>/` with the model, service, and repository port.
2. Add the SQLite implementation in `internal/store/sqlite/`.
3. Add the CLI surface in `internal/cli/`.
4. Add the MCP tool handlers in `internal/mcp/`.
5. Add the TUI view in `internal/tui/` when the feature is visible there.
6. Test the domain and service without a terminal, database server, or MCP client.

## 4. Go conventions

Follow standard Go practice and the Go Code Review Comments. In particular:

- Format with `gofmt`. Keep imports grouped and minimal.
- Wrap errors with context: `fmt.Errorf("load task %s: %w", id, err)`.
- Use sentinel errors with `errors.Is` and `errors.As`. Never match error strings.
- Pass `context.Context` as the first parameter for I/O, services, and repository methods.
- Return concrete types from constructors; accept narrow interfaces at boundaries.
- Inject dependencies explicitly. No package-level database handles, global services, or mutable globals.
- Avoid `init()` for wiring. Use `internal/app`.
- Call `os.Exit` only from `cmd/`. Library and feature code returns errors.
- Do not panic for expected failures. Reserve panics for programmer errors.
- Use `log/slog` for structured logs. Logs go to stderr or a file, never stdout.
- Put exported documentation comments on exported identifiers.
- Prefer small, focused files over one giant package file.
- Use typed IDs rather than raw integers/strings across boundaries.
- Make time testable with an injected clock; do not call `time.Now()` deep in business logic.

## 5. Bubble Tea v2 conventions

Use the Charm v2 modules:

```go
charm.land/bubbletea/v2
charm.land/lipgloss/v2
charm.land/bubbles/v2
```

Do not copy v1 examples from `github.com/charmbracelet/*`.

- Keep one root model. Child components receive explicit messages and return commands.
- `View()` returns `tea.View`; declare alt-screen and mouse behavior on the view.
- Use `tea.KeyPressMsg` and `key.Binding` for key handling. Do not type-switch on the old `tea.KeyMsg` shape.
- All I/O happens in `tea.Cmd` or a background goroutine that reports through `program.Send`. Never block `Update`.
- Handle `tea.WindowSizeMsg` explicitly and forward sizes to every child. Return a loading frame until the first size arrives.
- Never write to stdout while the program runs. Use `tea.LogToFile`, a file logger, or stderr.
- Use `lipgloss.Width` and `lipgloss.Height` for measurements. Do not use `len(string)` for display width.
- In Lipgloss v2, `Width` and `Height` include border and padding. Do not subtract border widths twice.
- Define semantic style tokens in one place. Do not scatter color literals through views.
- Honor `NO_COLOR` and preserve meaning without color. Pair color with text or symbols.
- Inside a running program, request the background with `tea.RequestBackgroundColor`; do not call `lipgloss.HasDarkBackground`.
- Keep global single-letter keys away from text entry. Respect list/filter focus before handling `q`, `/`, and similar keys.
- Do not call `os.Exit` from `Update`. Return `tea.Quit` or `tea.Interrupt`.

### Component layout

`internal/tui` is the shell; each UI region is an Elm-style component in its
own subpackage:

- `tree/` — task rows, selection, collapse, search filter, idle rail;
- `inspector/` — selected record detail and eased scrolling;
- `editor/` — task forms and the parent/scope pickers;
- `drawer/` — decision and question drawers;
- `keys/`, `theme/`, `render/` — shared bindings, tokens, rendering.

Components receive explicit messages, return `tea.Cmd`, and never import the
root `tui` package. The root owns I/O, layout, focus, and composition.

TUI testing:

- Unit-test `Update` as a pure state transition.
- Golden-test rendered frames at 80x24, 60 columns, and the declared minimum size.
- Pin the terminal size and color profile so goldens do not depend on CI environment.
- Use `github.com/charmbracelet/x/exp/teatest/v2` only for lifecycle and keyboard integration flows.

## 6. MCP conventions

- Use the official Go SDK for the Model Context Protocol.
- `dyad mcp` is a stdio server. Stdout is reserved for protocol frames.
- Send all diagnostics to stderr or a file. Do not use `fmt.Println`, `log.Print`, or Cobra help output on stdout while serving MCP.
- MCP tool handlers stay thin: validate input, call a feature service, format the result.
- Translate domain errors into structured MCP errors. Do not leak SQL or internal paths.
- Keep tool names and schemas stable. Document breaking changes in the spec and README.
- Resolve the project from `$PWD` at startup or per tool call. Never create repository-local state.

## 7. SQLite and GORM conventions

- Use `github.com/libtnb/sqlite`, which wraps `modernc.org/sqlite`, with `gorm.io/gorm` v1.31+. Builds stay CGO-free.
- Keep GORM row structs in `internal/store/sqlite`. Feature packages stay GORM-free; map rows to domain types at the adapter boundary.
- Use `gorm.G[T](db)` for repository reads and creates. For atomic multi-column writes, use `UpdateColumns` on the same `*gorm.DB` because the generics API does not expose it.
- AutoMigrate is not part of the generics API; call `db.AutoMigrate(&projectRow{}, &taskRow{})` at boot.
- AutoMigrate owns additive schema changes. It does not drop or rename columns; make those changes with explicit SQL through GORM at boot when they become necessary.
- AutoMigrate does not manage FTS5 virtual tables. Create those with explicit SQL.
- Enable `journal_mode=WAL`, a busy timeout, `foreign_keys=ON`, and `synchronous=NORMAL` through the DSN. Limit the process connection pool to one connection.
- Configure GORM's logger to stderr or a file. Never let it write to stdout, especially under `dyad mcp`.
- Set GORM's `NowFunc` from `core.Clock` and enable `TranslateError`.
- Treat claim fields (`claimed_by`, harness/model/session, claim time) as self-reported audit metadata. They must never authorize or block an update.
- Claims are advisory. A duplicate claim updates the metadata instead of failing. A claim may move `unassigned` to `in_progress`; finished tasks remain unclaimable.
- Status updates never check the claimant. Only the status transition rules protect task state.

- Store timestamps as UTC.
- Test repositories against a real SQLite file in `t.TempDir()`. Do not mock SQL behavior.
- Never make the repository the place where business rules live. It persists state; the feature service decides what is allowed.

## 8. Testing

Test from the bottom up:

1. Domain invariants and status transitions.
2. Feature services with fake repository ports.
3. SQLite repositories with a temporary real database.
4. CLI commands: stdout, stderr, and exit codes. Use `--json` for automation.
5. TUI `Update` transitions and golden frames.
6. One or two teatest/PTY flows for lifecycle and real-keyboard integration.

Use table-driven tests, `t.Helper`, `t.Cleanup`, and `t.TempDir`. Avoid sleeps and wall-clock dependencies. Use a fake clock where time matters.

## 9. Change hygiene

- Preserve the untracked-files rule at the top of this document.
- Keep changes focused. Do not mix refactors, formatting, and behavior changes without a reason.
- Update this guide when an architecture rule changes.
- Update the specification when product behavior changes.
- Track non-trivial work as Dyad tasks instead of ad-hoc notes; see [Self-tracking](#self-tracking).
