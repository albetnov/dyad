# Dyad

Dyad is a local-first coordination system for developers and AI coding agents.
Durable tasks, decisions, questions, and project context live as versioned
Markdown under `.dyad/`; indexes and local coordination state can be rebuilt
or kept outside the repository.

## Preview release

The first new-Dyad release is planned as `v1.0.0-preview.1`. It is experimental
and may include breaking changes before stable `v1.0.0`.

When the release is published, install its exact version with Go 1.27.3 or
newer, or download a matching archive from [GitHub Releases](https://github.com/albetnov/dyad/releases)
and verify it against `checksums.txt`. `go install` writes a binary named
`dyad`; preserve a Classic copy before installing over an existing executable.

```bash
go install github.com/albetnov/dyad/cmd/dyad@v1.0.0-preview.1
```

For a source checkout, run `scripts/install_local.sh`. It refuses to replace an
existing `dyad` binary unless `--replace-existing` is given; replacement keeps
the previous executable at `~/.local/bin/dyad.classic-backup` for rollback.
Alternatively, `go install ./cmd/dyad` from the checkout installs into `GOBIN`
or `GOPATH/bin` and does not make a backup.

Confirm the installed build:

```bash
dyad version
```

### Install with a coding agent

From a **new project**, paste this into an agent with shell access:

```text
Install the new-Dyad preview on this machine. When the v1.0.0-preview.1
release is available, install it using
`go install github.com/albetnov/dyad/cmd/dyad@v1.0.0-preview.1` or download the
matching archive from https://github.com/albetnov/dyad/releases and verify it
against checksums.txt. If the release is unavailable, use an existing source
checkout and its scripts/install_local.sh; ask me if neither is available.
Verify the installed dyad version and PATH.

In this new project, preview dyad setup --dry-run. If it succeeds, run
dyad setup --yes --confirm-no-prior-workers with project scope and
dyad validate. This confirms that no prior Dyad worker remains while setup
initializes local coordination. Report the files and any conflicts.
```

## Quick start

```bash
cd ~/projects/my-app
dyad setup
dyad validate
dyad ready
dyad tui
```

`setup` interactively prepares `.dyad/`, initializes local coordination,
installs agent instructions and skills, and configures the `dyad mcp` server
for supported coding agents; project scope is the default. First-time
coordinator bootstrap asks you to confirm no prior worker remains. Non-
interactive setup requires `--confirm-no-prior-workers`; `dyad init` and
`dyad coord init` remain available as separate operations.
The MCP catalog matches Classic: OMP, OpenCode, Claude Code, Codex, Pi,
Antigravity (`agy`), Cursor, GitHub Copilot CLI, and Zed. Antigravity and Zed
support user scope only. Use `dyad setup mcp --agent codex --dry-run` to preview
one client, or `dyad setup mcp --agent codex` to configure it. `--scope user`
explicitly selects user configuration. `dyad setup --dry-run` previews the
full setup; `dyad setup --yes` accepts detected-client defaults in project
scope. Dyad installs its server under the distinct `dyad_workspace` name, so a
Classic `dyad` entry can remain alongside it. Conflicting `dyad_workspace`
entries stop setup for review. Native CLI clients require their CLI to be
installed; previews report when registration cannot be verified. Review and
commit the project files that belong in the repository.
Search indexes and local coordination data use platform user cache and state
directories.

`dyad teardown [PATH]` previews removal of the project's authoritative `.dyad/`
documents and that worktree's disposable search index, then asks for explicit
confirmation. This destroys task, decision, release, migration, and local
attachment data under `.dyad/`. Use `--dry-run` for a write-free preview or
`--yes` to authorize noninteractive removal. `--remove-all` also previews and
removes setup-owned instructions and skills whose recorded content still
matches, plus exact `dyad_workspace` MCP entries for supported clients.
Teardown preserves `.dyad/ledger` legacy Classic data and any `.dyad/` directory
without a valid new-Dyad manifest; either condition blocks all changes.
Customized or unrecognized entries are reported as conflicts and preserved.
`--scope user` explicitly selects shared user settings and the preview reports
their cross-project impact. Local
coordination databases, claims, registries, and Git identity markers are
retained because linked worktrees can share them and claims can be active.

For a fresh agent, read `AGENTS.md` and `.dyad/CONTEXT.md`, then resolve its
assigned task:

```bash
dyad context resolve TASK_UUID
```

The result points to relevant files so agents can read context progressively.

## Classic preservation and migration

The `classic` branch and existing `v0.x` tags preserve Dyad Classic's source
history. The read-only migration command can copy selected Classic records
into new `.dyad/` workspaces. It leaves the Classic XDG database, attachments,
and source projects intact.

From inside a registered Classic project, start with a dry run:

```bash
dyad migrate classic
```

Read the [migration guide](docs/migration-guide.md) before applying a plan.
The migration guide explains project selection, review, apply, validation,
and recovery.

## Agent skill

Project setup installs the `dyad` Agent Skill, which provides five semantic
commands: `init`, `explore`, `plan`, `decide`, and `refine`. Use `plan` to
convert selected existing Markdown plans into Dyad records while preserving
the source and reporting conflicts. The skill complements the CLI; Classic
ledger migration remains the explicit `dyad migrate classic` command.

## Documentation

- [Install, update, rollback, and uninstall](docs/preview-guide.md)
- [Workspace protocol v1](docs/protocol/v1.md)
- [Classic migration guide](docs/migration-guide.md)
- [New Dyad product contract](docs/new-dyad.md)
- [New Dyad architecture](docs/architecture-new-dyad.md)
- [Classic specification](docs/specification.md)
- [Classic architecture reference](docs/architecture.md)
- [Engineering guide](AGENTS.md)

## Uninstall

Remove the `dyad` executable from its installation directory. Keep
`dyad.classic-backup` if you may need to restore the Classic executable. This
does not remove `.dyad/` documents, local index/coordinator data, or Classic
XDG data.

## License

Dyad is distributed under the AGPL-3.0 License. See [LICENSE](LICENSE).
