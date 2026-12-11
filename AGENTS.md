# Dyad — Engineering Guide for Agents

Dyad is a local-first coordination system for developers and AI coding agents.
The product contract is [docs/new-dyad.md](docs/new-dyad.md), with its
architecture in [docs/architecture-new-dyad.md](docs/architecture-new-dyad.md).
The `classic` branch preserves Dyad Classic source and history;
[docs/specification.md](docs/specification.md) and
[docs/architecture.md](docs/architecture.md) describe that reference
implementation.

## Self-tracking

The repository's `.dyad/` documents are authoritative for engineering work.
Read [.dyad/CONTEXT.md](.dyad/CONTEXT.md) first. Use the `dyad` skill's
`init`, `explore`, `plan`, `decide`, and `refine` commands for semantic
workspace and planning work. `plan` also converts selected existing Markdown
plans. Classic ledger migration remains the explicit `dyad migrate classic`
CLI workflow; the skill does not migrate Classic data implicitly.

1. Search the workspace for relevant tasks, decisions, and open questions. For
   an assigned task, run `dyad context resolve TASK_UUID` and read the task and
   applicable context it identifies.
2. Follow the task's scope and acceptance criteria. Use `dyad ready` and
   `dyad task claim TASK_UUID` for guarded local ownership; retain the returned
   lease for lifecycle operations (same-worktree CLI commands also resolve
   the stored lease when `--lease` is omitted). Initialize or recover the coordinator only
   after the required operator acknowledgement that no prior worker remains.
3. Record questions that gate work and consequential architecture decisions as
   workspace documents. Record routine choices, progress, and deferrals in the
   task; link durable evidence when traceability warrants it.
4. Edit workspace documents through the filesystem and run `dyad validate`.
   Complete a claimed task with `dyad task complete TASK_UUID` (add
   `--lease LEASE` only when resolving outside the owning worktree) only when
   every acceptance criterion has evidence and no reachable work remains.
   If the completion reports a revision conflict because you flipped
   criteria in the task file, retry with `--accept-revision`.

## 1. Non-negotiables

- Do not commit untracked files that did not originate from your changes.
- Classic's authoritative database and attachments remain in XDG paths. New
  Dyad writes repository documents deliberately; its index and coordination
  state belong in platform cache/state paths.
- Never write a database or attachment store into the repository.
- The migration source adapter is read-only. Migration apply may write only to
  the explicitly selected destination and never edits or deletes Classic
  source data.
- The new MCP adapter uses workspace and coordination operations. Preserve
  stdout for command output and MCP protocol messages; diagnostics go to stderr.
- Never do blocking I/O in Bubble Tea `Update`; use `tea.Cmd`.
- Business logic belongs in domain packages, not CLI or TUI adapters.
- Run `gofmt`, `go vet ./...`, and `go test ./...` before declaring code work
  complete. Run `go test -race ./...` for changes to coordination or shared
  state.
- Do not reformat or rewrite unrelated files. Do not add dependencies without
  a concrete reason and a change note.

## 2. Commands and releases

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
go run ./cmd/dyad

# Local release verification; never hand-edit or commit dist/.
goreleaser check
goreleaser release --snapshot --clean
```

The first new-Dyad distribution is planned as experimental `v1.0.0-preview.1`.
The initial channels are GitHub Releases and the Go module; Homebrew is
deferred (DEC-121). Do not tag, push, publish, or run a release workflow without
explicit user authorization and a public repository. Before running the release
script, commit a planned `.dyad/releases/` document for the version; after the
release succeeds, update the document with the cut time and tag commit.

Supply-chain rules:

- Pin third-party actions to full commit SHAs with the release in a trailing
  comment. Change a SHA only as part of a deliberate upgrade.
- Install GoReleaser from its release archive after verifying a pinned
  SHA-256; do not add a GoReleaser action. Pin uv by version.
- Pull requests run on `pull_request`, with read-only permissions and no
  secrets. Never use `pull_request_target` or send write tokens to PR code.
- Grant permissions per job. Release publishing alone requests write and
  attestation permissions.
- Check out with `persist-credentials: false` outside the release job. Keep
  untrusted pull-request runs off shared caches.
- Release tags must satisfy `vX.Y.Z[-pre]` and point to a commit on `main`.
  Builds use `GOTOOLCHAIN=local` and `-mod=readonly`.

## 3. Repository architecture

Architecture is feature-first domain packages with CLI and TUI adapters at the
edge. `cmd/dyad` composes the new command surface with the explicit Classic
migration command.

```text
cmd/dyad/main.go
gui/                            # MyGo desktop companion app (dyad-gui binary)
skills/                         # Markdown Agent Skill sources
internal/
  document/                     # versioned Markdown/YAML protocol
  workspace/                   # discovery, safe init, scanning, validation
  contextresolve/               # bounded, path-aware context plans
  index/                        # disposable per-worktree search index
  index/sqlite/                 # XDG cache adapter
  coordination/                 # readiness, leases, guarded lifecycle
  coordination/sqlite/          # XDG state adapter
  setup/                        # workspace and agent onboarding
  app/                          # shared interactive backend (TUI + GUI)
  cli/                   # CLI adapter
  tui/                   # Bubble Tea UI adapter
  mcp/                   # new-Dyad MCP adapter
  classicmigration/             # one-way migration plan and apply rules
  classicmigration/cli/         # explicit migration command
  classicmigration/classic/     # read-only Classic source adapter
  project, task, decision,
  question, release, attachment/ Classic domain read services for migration
  store/sqlite/                 # Classic persistence adapter; read-only use
```

The ordinary CLI/TUI/GUI use document, workspace, context, index, and
coordination contracts, composed for the interactive front-ends by
`internal/app`. Classic feature and SQLite access is allowed only through
`internal/classicmigration/classic`. Keep the importer explicit; do not wire
Classic storage into ordinary commands.

The Classic feature and store packages remain because the importer uses their
read services. Runtime-only Classic surfaces—including its app composition,
CLI, MCP server, TUI, setup, and web server—are retired from `main`. The new
MCP adapter provides access to new-Dyad workspace and coordination operations.

## 4. Go conventions

- Follow standard Go style and keep imports grouped and minimal.
- Wrap errors with context and use `errors.Is`/`errors.As`, not string matching.
- Pass `context.Context` first for I/O and service methods.
- Return concrete types from constructors; accept narrow interfaces at
  boundaries.
- Inject dependencies explicitly. Avoid global services and mutable package
  state.
- Call `os.Exit` only from `cmd/`. Libraries return errors.
- Use `log/slog` for diagnostics on stderr or in a file.
- Add documentation comments to exported identifiers.
- Keep domain packages independent of command and UI adapters.

## 5. Bubble Tea v2

Use `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, and
`charm.land/bubbles/v2`.

- Keep one root model. Child components receive explicit messages and return
  commands; they do not import the root TUI package.
- `View()` returns `tea.View`; configure alt-screen and mouse behavior there.
- Use `tea.KeyPressMsg` and `key.Binding`, not Bubble Tea v1 message shapes.
- Do all I/O in `tea.Cmd` or a goroutine reporting through `program.Send`.
- Handle window sizing explicitly and render a loading frame before the first
  size arrives.
- Never write to stdout while the program runs. Use `tea.LogToFile`, a file
  logger, or stderr.
- Measure with `lipgloss.Width` and `lipgloss.Height`; in Lipgloss v2 they
  include border and padding.
- Define semantic style tokens in one place. Honor `NO_COLOR` and pair color
  with text or symbols.
- Keep global single-letter keys away from text entry and respect component
  focus.

## 6. Persistence and migration

- `.dyad/` Markdown is authoritative for durable project knowledge.
- The index is disposable and rebuildable. It stores no source-of-truth data.
- Local leases and operation journals are coordination metadata under user
  state directories; treat loss as requiring explicit recovery.
- The only new-product SQLite adapters are `internal/index/sqlite` and
  `internal/coordination/sqlite`.
- `internal/classicmigration/classic` opens Classic SQLite read-only and uses
  existing Classic read services. It must not migrate the schema or write
  Classic attachment caches.
- A dry run writes no destination files. Apply requires a complete,
  conflict-free plan and never overwrites existing targets. Preserve original
  Classic databases, attachments, and project files.

## 7. Testing

Test from the bottom up:

1. Document and lifecycle invariants.
2. Services with fake repository ports.
3. SQLite adapters with real temporary files where applicable.
4. CLI output, errors, and exit codes.
5. TUI `Update` transitions and fixed-size golden frames.
6. A small number of keyboard/PTY flows for integration behavior.

Use table-driven tests, `t.Helper`, `t.Cleanup`, and `t.TempDir`. Avoid sleeps
and wall-clock dependencies; inject a clock where time matters.

## 8. Change hygiene

- Update `docs/new-dyad.md` for product behavior and
  `docs/architecture-new-dyad.md` for architecture changes. Keep the Classic
  reference documents labeled as historical.
- Keep `README.md` to install, quick start, state layout, migration, uninstall,
  and license. Full command and key references belong in CLI help and the TUI
  `?` view.
- Keep `skills/` as the source for Agent Skill Markdown; validate its
  frontmatter and links with `scripts/validate_skills.py`.
- Never commit `dist/` or user-owned untracked files.
