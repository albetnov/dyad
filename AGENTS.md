# Dyad — Engineering Guide for Agents

Dyad is a local-first coordination ledger for developers and AI coding agents. It preserves shared work state, architectural decisions, open questions, and execution context across sessions.

`main` is the development line for **Dyad**. The `classic` branch preserves the pre-rewrite **Dyad Classic** implementation and history; Classic is not a second public product line. The retained [docs/specification.md](docs/specification.md) and [docs/architecture.md](docs/architecture.md) document Classic for reference. The new product contract is [docs/new-dyad.md](docs/new-dyad.md), with its accepted architecture in [docs/architecture-new-dyad.md](docs/architecture-new-dyad.md). The existing `cmd/dyad` and feature packages are legacy implementation being replaced in phases; `cmd/dyad-preview`, `internal/previewcli`, `internal/previewtui`, `internal/document`, `internal/workspace`, `internal/index`, and `internal/coordination` follow the new Dyad contract through Phase 4. This file is the engineering contract for the transition; keep the product and persistence boundaries explicit.

## Self-tracking

Engineering tasks and decisions remain in the central XDG ledger during the rewrite until new Dyad can self-track from repository documents. That is a temporary development arrangement. The new preview does not read or write the Classic ledger, and this does not change the new product's filesystem authority contract.

Dyad MCP uses the current contract. Run `dyad mcp`; setup-generated agent configurations use this command without a version selector.

### The agent loop

Record meaningful work as tasks with clear acceptance criteria. Create additional tasks only for independent ownership, persistent visibility, or a separate completion contract; use parent relationships when helpful. Implementation steps may stay in the agent's own plan. The `dyad-planning` skill installed by `dyad setup` is the full playbook. The `dyad-migration` skill ports existing Markdown specs, task lists, flow docs, and decision logs into the ledger, attaching each source and citing it as ATT-n.

1. **Orient with search first.** Run `search` (MCP) or `dyad search` before designing anything. Prior accepted decisions and open questions in other tasks and projects are binding context, not suggestions.
2. **Start the task.** Call `start_task` to claim the task and use its returned execution bundle directly. The bundle includes the task, parent, children, path scopes, acceptance criteria, relevant open questions, and attachments. Retrieve additional context only when needed; use `get_task_execution_bundle` to refresh the bundle. Decisions remain in the project log; search or list decisions separately when their context matters. CLI users can run `dyad task claim TSK-n` and `dyad task bundle TSK-n`. Claims are advisory and never authorize other operations; replacing another claimant requires explicit takeover.
3. **Resolve ambiguity before coding.** A missing requirement, competing design, or unclear contract becomes `raise_open_question` (or `dyad question add`). Anchor it to the task or path scopes and set priority. Move the task to `blocked` when the answer gates the work.
4. **Record consequential architectural decisions.** Use `record_decision` for decisions such as a project-wide persistence strategy or a new architectural constraint. Include context, options, consequences, and path scopes; supersede stale constraints when appropriate. Routine implementation choices and deferrals do not require ADRs.
5. **Attach the evidence.** Use `attach_file` (or `dyad attachment add`) for specs, schemas, transcripts, and mockups. Text files are indexed automatically; images are searchable only by the caption you supply, so always caption visual assets.
6. **Work, then report.** Update status with a summary as work moves. For partial delivery, summarize remaining work and use `completion_ratio` between 0.1 and 0.9 when useful. A related accepted decision may be linked; terminal statuses clear partial tracking.
7. **Close only when complete.** Satisfy and mark every acceptance criterion. The final summary names any decisions recorded, the verification run, and any deferred scope. Do not mark a task done while reachable work remains.
8. **Leave reusable context.** If the change creates a new constraint, supersede or reject stale decisions instead of silently contradicting them. Record follow-up work as tasks, not comments.

### Ledger hygiene

- Record unresolved product requirements as open questions, and consequential architectural decisions as ADRs. Track remaining work in task summaries or tasks when independent visibility is needed.
- Use `list_decisions`, `get_decision`, `list_questions`, and `get_question` to review prior records. Use `search` when the project or task is unknown.
- Put path scopes on tasks, decisions, and questions that depend on the filesystem. Scope matching is how bundles find relevant context; unscoped decisions apply project-wide.
- Keep claim metadata and summaries honest. They are self-reported audit data; never treat them as authorization.
- Never write the database or attachment store into the repository. An explicitly enabled `dyad sync` mirror is the only repository-local ledger state: it is derived from XDG and never read back.

## 1. Non-negotiables

- DO NOT COMMIT UNTRACKED FILES THAT ISN'T ORIGINATED FROM YOUR CHANGES.
- For Classic, keep its authoritative ledger database and attachments in XDG paths (`~/.config/dyad/` or `$XDG_CONFIG_HOME/dyad/`); the optional `dyad sync` mirror remains derived. Phase 1's new Dyad writes only deliberate repository documents and no database. Do not put the Classic database or a new Dyad index/coordination database in a repository; later new-Dyad indexes and operational state belong in XDG cache/state paths.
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

# Release: validate the config, build every artifact locally, then tag.
goreleaser check
goreleaser release --snapshot --clean
scripts/release.sh v0.3.0
```

The module path is `github.com/albetnov/dyad`.

### Continuous integration and releases

`.github/workflows/verify.yml` is the shared verification suite: gofmt, `go vet`, `go test -race`, and the skills validator run for every caller; cross-builds for linux/arm64, darwin/arm64, and windows/amd64 run only for version-tag releases. `ci.yml` runs the suite for pushes to `main` and pull requests.

`release.yml` runs the same suite for a `v*` tag and then publishes with GoReleaser. `.goreleaser.yaml` builds CGO-free linux, darwin, and windows binaries for amd64 and arm64, stamps `internal/version` with the tag, short commit, and commit date, and publishes archives plus `checksums.txt`. The release job needs `contents: write`, which the workflow declares. `scripts/release.sh` runs local checks, declares the milestone in the ledger, pushes an annotated tag, and prints the `dyad release cut` command to run after the workflow succeeds.

Supply-chain rules:

- Pin every third-party action to a full commit SHA, with the release in a trailing comment. Change the SHA only as part of a deliberate upgrade.
- Install GoReleaser from its release archive after verifying a pinned SHA-256; do not introduce a GoReleaser action. Pin uv by version as `setup-uv` does.
- Pull requests run on `pull_request`, never `pull_request_target`, with a read-only token and no secrets. Never enable "send write tokens to workflows from pull requests", never add secrets to `verify.yml`, and never check out pull request code in a workflow that has them.
- Grant permissions per job. `release.yml` starts from `permissions: {}`; only the publish job requests `contents: write`, `id-token: write`, and `attestations: write`.
- Check out with `persist-credentials: false` outside the release job, keep pull request runs off the Go and uv caches, and run untrusted code only on GitHub-hosted runners.
- The release job accepts only a `vX.Y.Z[-pre]` tag whose commit is on `main`, builds with `GOTOOLCHAIN=local` and `-mod=readonly`, and attaches build provenance attestations for public repositories. `scripts/release.sh` checks ancestry against `origin/main` before pushing.

Homebrew tap publishing is deferred until the repository and a tap are public (DEC-77). Never hand-edit or commit `dist/`.


## 3. Repository architecture

The architecture is **feature-first domain packages with transport/storage adapters at the edge**. MCP, CLI, TUI, and SQLite are adapters, not features.

```text
cmd/dyad/main.go                 # existing Classic implementation, being replaced on main
cmd/dyad-preview/main.go        # isolated new-Dyad preview executable

skills/          # Agent Skill sources: one SKILL.md per skill, embedded by package skills
  dyad-planning/SKILL.md
  dyad-migration/SKILL.md

internal/
  document/      # new Dyad: versioned Markdown/YAML document protocol; no Classic imports
  workspace/     # new Dyad: discovery, safe init, scanning, validation, guarded task file writes
  contextresolve/ # new Dyad: bounded, path-aware context discovery plans
  index/         # new Dyad: disposable per-worktree search and relationship index
  coordination/  # new Dyad: readiness, leases, guarded lifecycle, and operation-journal rules
  coordination/sqlite/ # adapter: local XDG coordinator, identity registry, lease and journal persistence
  classicmigration/ # isolated one-way migration planner and read-only Classic source adapter
  classicmigration/cli/ # edge Cobra adapter for the explicit Classic export command
  classicmigration/classic/ # read-only Classic service and SQLite adapter; the only preview path into Classic
  previewcli/    # new Dyad: CLI adapter for workspace, index, and coordination services
  previewtui/    # new Dyad: Bubble Tea adapter over document, workspace, index, and coordination ports
  app/           # composition root: open DB, construct services, wire adapters
  config/        # XDG paths; config.toml later
  core/          # small shared kernel: IDs, Clock, sentinel errors
  project/       # feature: model, service, repository port
  task/          # feature: model, status machine, service, repository port
  decision/      # feature: ADR model, lifecycle, service, repository port
  question/       # feature: open question model, resolution, service, repository port
  release/        # feature: release milestones, guarded cut, passive Git metadata
  attachment/     # feature: central file storage, revision chains, guarded content reads, metadata, and text indexing
  glance/         # feature: Glance queues, intake tally, and status band
  pathcomplete/   # feature: lazy filesystem path completion with ignore rules
  search/        # feature: FTS cross-project queries
  export/        # feature: .dyadpack snapshots, import strategies, path anchoring, raw ledger directories
  ledgersync/    # feature: raw-ledger mirror settings and automatic exports
  workflow/      # feature: transactional MCP compound writes and durable replay
  setup/         # feature: repository registration, agent MCP config, AGENTS.md section
  store/
    sqlite/      # adapter: GORM row models, AutoMigrate, repository implementations
  cli/           # adapter: Cobra commands, plain/JSON output
  mcp/           # adapter: stdio MCP server and tool handlers
  tui/           # adapter: Bubble Tea root model and routed page components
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

The new-Dyad preview uses a separate composition root. `cmd/dyad-preview` composes `internal/previewcli` with the isolated `internal/classicmigration/cli` edge. The ordinary preview CLI wires only `internal/document`, `internal/workspace`, `internal/contextresolve`, `internal/index`, and `internal/coordination`; it does not import Classic feature or storage packages. The migration command uses `internal/classicmigration` and its `internal/classicmigration/classic` source adapter to read Classic through existing domain services and `store/sqlite.OpenReadOnly`; it never runs Classic migrations or writes Classic attachment caches. This migration adapter is the sole exception that may import Classic packages. `internal/previewtui` depends on current document, workspace, index, and coordination contracts through its backend port; `internal/previewcli` implements that port and supplies the services. The CLI adapter wires `internal/index/sqlite` and `internal/coordination/sqlite`; the coordination domain depends on current workspace and document contracts, never on SQLite directly. The `cmd/dyad` tree is the pre-rewrite implementation while the main development line replaces it in phases; the `classic` branch preserves that baseline.

```text
cmd/dyad-preview
  ├── internal/previewcli
  │     ├── internal/previewtui ──> internal/document, internal/workspace, internal/index, internal/coordination
  │     ├── internal/document
  │     ├── internal/workspace
  │     ├── internal/contextresolve ──> internal/document, internal/pathscope, internal/workspace
  │     ├── internal/index ──> internal/document, internal/workspace
  │     ├── internal/index/sqlite ──> internal/index
  │     ├── internal/coordination ──> internal/document, internal/workspace
  │     └── internal/coordination/sqlite ──> internal/coordination
  └── internal/classicmigration/cli
        └── internal/classicmigration
              └── internal/classicmigration/classic
                    ├── Classic feature read services
                    └── internal/store/sqlite.OpenReadOnly
```

```text
cmd/dyad
   └── internal/app
         ├── internal/cli
         ├── internal/mcp
         ├── internal/tui
         ├── internal/project ──> internal/core
         ├── internal/task ─────> internal/core, internal/decision, internal/release
         ├── internal/question ──> internal/task, internal/release, internal/core
         ├── internal/release ──> internal/core
         ├── internal/attachment ──> internal/task, internal/core
         ├── internal/bundle ───> internal/task, internal/question, internal/attachment, internal/core
         ├── internal/glance ───> internal/task, internal/question, internal/release, internal/attachment, internal/core
         ├── internal/pathcomplete ───> standard library, github.com/gobwas/glob
         ├── internal/search ───> internal/core
         ├── internal/export ───> internal/project, internal/task, internal/decision, internal/question, internal/release, internal/attachment, internal/core
         ├── internal/ledgersync ───> internal/export, internal/project, internal/core
         ├── internal/workflow ───> internal/task, internal/decision, internal/bundle, internal/core
         ├── internal/setup ───> internal/project, internal/core, skills
         └── internal/store/sqlite ──> internal/project, internal/task, internal/decision, internal/question, internal/release, internal/attachment, internal/search, internal/export, internal/ledgersync, internal/workflow, internal/core

skills (root package) ──> standard library, go:embed
```

`skills/` is the single source of the Agent Skills `dyad setup` installs: one directory per skill holding its `SKILL.md`, embedded by the root `skills` package and written verbatim by `internal/setup`. Skill text never lives in Go source, and a skill added to the directory must be added to the package catalog; the package test fails otherwise.

- Feature services expose `core.ChangeHook`; `internal/app` subscribes it to `ledgersync` after a successful ledger mutation. Hook failures never fail the write.

- `internal/core` imports only the standard library.
- Feature packages import `internal/core`, the feature packages they compose, and the standard library. They never import `cli`, `mcp`, `tui`, or `store`.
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

### Routed pages

The shell has three pages: `Glance` (initial), `Docket` (task tree and case
file), and `Releases` (register and milestone detail). `1` and `2` switch
between Glance and the Docket; `R` opens Releases and `Esc` returns to the
origin page. Page switches close overlays and preserve the docket's selection.
`Glance` and `Releases` are components with their own focus, tab, and selection
state; the root owns routing, geometry, and I/O ports.

`internal/glance` is a pure read model (ranking, the fourteen-day intake
window, the status band). `internal/pathcomplete` reads one directory at a
time and never builds a repository-wide index; typed paths resolve literally
and ignores only filter suggestions.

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

- `glance/` — the routed cover sheet, intake tally, ranked ledger queues,
  tab strip, and project profile modals;
- `releases/` — the release register and milestone detail with the guarded cut;
- `tree/` — task rows, selection, collapse, search filter, idle rail;
- `inspector/` — selected record detail and eased scrolling;
- `editor/` — task forms and the parent/scope pickers;
- `drawer/` — decision, question, and attachment drawers;
- `finder/` — cross-project FIND card, query, ranked results, and match detail;
- `keys/`, `theme/`, `render/` — shared bindings, tokens, rendering;
- `termimage/` — Kitty graphics protocol encoding, placeholder cells, and
  terminal capability detection.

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
- Keep tool names and schemas stable. Document breaking changes in the repository specification and in the tool description itself.
- Resolve the project from `$PWD` at startup or per tool call. Never create repository-local state beyond an explicitly enabled `dyad sync` mirror.

## 7. SQLite and GORM conventions

- Use `github.com/libtnb/sqlite`, which wraps `modernc.org/sqlite`, with `gorm.io/gorm` v1.31+. Builds stay CGO-free.
- Keep GORM row structs in `internal/store/sqlite`. Feature packages stay GORM-free; map rows to domain types at the adapter boundary.
- Use `gorm.G[T](db)` for repository reads and creates. For atomic multi-column writes, use `UpdateColumns` on the same `*gorm.DB` because the generics API does not expose it.
- AutoMigrate is not part of the generics API; call `db.AutoMigrate(&projectRow{}, &taskRow{})` at boot.
- AutoMigrate owns additive schema changes. It does not drop or rename columns; make those changes with explicit SQL through GORM at boot when they become necessary.
- AutoMigrate does not manage FTS5 virtual tables. Create those with explicit SQL.
- The relationship migration checks existing references before atomically rebuilding tables with deferred foreign keys; preserve same-project ownership and transaction-end graph imports (DEC-94).
- Enable `journal_mode=WAL`, a busy timeout, `foreign_keys=ON`, and `synchronous=NORMAL` through the DSN. Limit the process connection pool to one connection.
- Configure GORM's logger to stderr or a file. Never let it write to stdout, especially under `dyad mcp`.
- Set GORM's `NowFunc` from `core.Clock` and enable `TranslateError`.
- Treat claim fields (`claimed_by`, harness/model/session, claim time) as self-reported audit metadata. They must never authorize or block other task updates.
- Attachments may be project-owned: `task_id` is nullable and nil means the project. SQLite cannot relax `NOT NULL` in place, so the boot migration rebuilds the attachments table; keep it tested against a legacy database.
- `sync_settings` stores one absolute mirror path per project. It configures the derived `dyad sync` mirror and never becomes a second source of truth.
- Claims are advisory. Replacing another claimant requires explicit takeover; matching claimants can refresh their metadata. A claim may move `unassigned` to `in_progress`; finished tasks remain unclaimable.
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
- Update `docs/specification.md` when product behavior changes and `docs/architecture.md` when architecture changes. Attach a snapshot when traceability warrants it; record consequential architectural decisions as ADRs.
- Keep `README.md` a user overview: what Dyad is, install, quickstart, agent setup, state layout, a short command list, uninstall, and license. Contracts and internals belong in the repository specification and architecture, UI grammar in `DESIGN.md`, and the full command and key surfaces in `dyad --help` and the dashboard's `?` reference (DEC-100).
- Track non-trivial work as Dyad tasks instead of ad-hoc notes; see [Self-tracking](#self-tracking).
- Record consequential architectural decisions as ADRs in the same change that establishes them.
