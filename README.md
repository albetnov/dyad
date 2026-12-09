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
dyad setup --yes with project scope and dyad validate. Report the files and any
conflicts. Do not initialize coordination without confirming no prior worker
remains.
```

## Quick start

```bash
cd ~/projects/my-app
dyad setup
dyad validate
dyad coord init
dyad ready
dyad tui
```

`setup` interactively prepares `.dyad/`, agent instructions, and skills; it
defaults to project scope. Use `dyad setup --dry-run` to preview, or
`dyad setup --yes` for non-interactive project defaults. Review and commit the
project files that belong in the repository. Search indexes and local
coordination data use platform user cache and state directories.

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

From inside a registered Classic project, start with a dry run and a destination
outside all registered Classic project roots:

```bash
mkdir -p "$HOME/dyad-migration"
dyad migrate classic --destination "$HOME/dyad-migration"
```

Read the [migration guide](docs/migration-guide.md) before applying a plan.
The migration guide explains project selection, review, apply, validation,
and recovery.

## Skills

The repository includes `dyad-planning` and `dyad-migration` Agent Skills;
project setup can install them for agents.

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
