# Dyad

Dyad is a local-first coordination system for developers and AI coding agents.
The new Dyad preview keeps durable project knowledge in version-controlled
Markdown, rebuilds its search index from those files, and stores local agent
leases outside the repository.

## Preview status

The first public build is `v1.0.0-preview.1`. It is experimental; command and
workflow changes may happen before stable `v1.0.0`. Dyad Classic remains
available as the separate `dyad` executable while the new product is released
as `dyad-preview`.

## Install

With Go 1.27.3 or newer:

```bash
go install github.com/albetnov/dyad/cmd/dyad-preview@v1.0.0-preview.1
```

Or download the matching Linux, macOS, or Windows archive (amd64 or arm64) from
[GitHub Releases](https://github.com/albetnov/dyad/releases). Verify the
archive using the release's `checksums.txt` before installing the
`dyad-preview` executable. Full install, update, rollback, and uninstall steps
are in the [preview guide](docs/preview-guide.md).

Confirm the installed build:

```bash
dyad-preview version
```

## Quick start

```bash
cd ~/projects/my-app
dyad-preview init
dyad-preview validate
dyad-preview coord init
dyad-preview ready
dyad-preview tui
```

`init` creates `.dyad/` without overwriting existing content. Review and
commit the workspace documents that belong in the repository. The coordinator
asks for confirmation before creating a local ownership domain; scripts must
pass `--confirm-no-prior-workers` only after confirming no old worker remains.

For a fresh agent, read `AGENTS.md` and `.dyad/CONTEXT.md`, then run:

```bash
dyad-preview context resolve TASK_UUID
```

The result points to relevant files and preserves progressive reading instead
of injecting all project history into one prompt.

## Agent playbooks

The repository includes two optional Agent Skills. An agent can read the
selected `SKILL.md` from this checkout; `dyad-preview` does not install agent
settings or skills.

| Skill | Purpose |
| --- | --- |
| [`dyad-planning`](skills/dyad-planning/SKILL.md) | Track meaningful work with tasks and acceptance criteria. |
| [`dyad-migration`](skills/dyad-migration/SKILL.md) | Port existing Markdown specifications, task lists, and decision logs. |

## Classic coexistence and migration

Classic remains `dyad`, with its existing XDG database and attachment store.
The new product is `dyad-preview`; it does not replace that command or write to
the Classic ledger. New workspace documents live in `.dyad/`. The preview's
index and local coordination data use platform user cache/state directories.

Classic migration is read-only by default and writes only when explicitly run
with `--apply` after a complete, valid dry run:

```bash
dyad-preview migrate classic --destination "$HOME/dyad-migration"
```

Read the [migration guide](docs/migration-guide.md) before applying a plan.
The Classic source database and attachments remain available after migration.

## Common commands

```text
dyad-preview init [PATH]                 create a workspace safely
dyad-preview validate [PATH]             validate documents and references
dyad-preview ready                       list tasks ready to claim
dyad-preview search QUERY                search the current workspace
dyad-preview context resolve TASK_UUID   discover bounded task context
dyad-preview tui                         open the terminal interface
dyad-preview migrate classic             dry-run Classic migration
```

Run `dyad-preview --help` or `dyad-preview <command> --help` for the full
command and flag reference.

## Documentation

- [Preview install and onboarding guide](docs/preview-guide.md)
- [Workspace protocol v1](docs/protocol/v1.md)
- [Classic migration guide](docs/migration-guide.md)
- [New Dyad product contract](docs/new-dyad.md)
- [New Dyad architecture](docs/architecture-new-dyad.md)
- [Classic specification](docs/specification.md)
- [Engineering guide](AGENTS.md)

## Uninstall

Remove only the `dyad-preview` executable from your Go bin directory or the
location where the release archive was installed. This leaves `.dyad/`, the
preview's local cache/state, and Classic's `dyad` executable and data alone.

## License

Dyad is distributed under the AGPL-3.0 License. See [LICENSE](LICENSE).
