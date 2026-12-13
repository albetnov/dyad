# Migrate Dyad Classic data

`dyad migrate classic` plans a one-way copy from the Classic XDG
ledger into new `.dyad/` workspaces. It does not update or delete the Classic
database or attachment store. A normal run is a read-only dry run. Apply is an
explicit second step and refuses incomplete plans or conflicting target files.

## Prepare a destination

Keep the Classic XDG configuration and attachments in place. By default, each
selected project's registered Git repository is its destination. An explicit
destination must be an existing Git repository root; when selecting multiple
projects, each `PROJ-N` child destination must be a Git repository root.

The source defaults to the current user's Classic configuration, database,
and attachment paths. Do not point it at a repository-local database or copy
the source database into Git.

## Dry run

From the registered Classic project root or a directory inside it, run the
planner without `--apply`:

```sh
dyad migrate classic
```

The current directory must match exactly one registered Classic project; if it
matches none or multiple projects, the command asks for explicit selection. Use
`--project N` to select a numeric Classic project ID (repeat for several), or
`--all` to select every registered project. `--all` and `--project` cannot be
combined. Omitting `--destination` targets each selected project's registered
root. The command reports each project's destination, source digest, record-family
counts, identifier mappings, attachment hashes, diagnostics, and unsupported
tables. Add `--json` for machine-readable output. When multiple projects are
selected with a destination, it contains `PROJ-N` child
directories. For an unknown source table, migration remains blocked until its
data is explicitly archived with `--archive-table NAME=REASON`.

Dry run creates no workspace, report, attachment cache, or other target file.
Review every diagnostic and keep the report with the migration review. If a
task fails the new protocol's acceptance-criteria rules, repair that task in
the Classic ledger through its existing workflow, preserve its ID and
historical status, and rerun the dry run. DEC-120 prohibits inventing criteria,
changing `done` status, silently excluding records, or editing generated
target documents as a substitute for repairing the source.

## Apply

Apply only after the full report is complete, ready, and conflict-free. Run
from the same project directory and use the same selection and destination as
the dry run:

```sh
dyad migrate classic --apply
```

Apply rebuilds the plan from the current Classic source. Recheck the report if
the source digest changed after the dry run. Existing migrated workspace files
are never overwritten. Project agent instructions, skills and selected MCP clients are
previewed and switched alongside the records. Recognized unmodified Classic
content is replaced; customized or unrecognized content requires review.
If the marked Dyad section of `AGENTS.md` or a Classic skill was customized,
`--force-agent-cutover` explicitly replaces the marked section (text outside
the `<!-- dyad:begin -->`/`<!-- dyad:end -->` markers is kept) and removes the
modified Classic skills; unmarked Classic instructions are still refused, and
the interactive apply confirmation names the edits that will be discarded.
In a terminal, choose separately whether to switch shared user skills and shared
user MCP registrations, then review and confirm the combined plan. For
noninteractive use, `--user-skills` and `--user-mcp` opt into those respective
shared changes; `--agent` selects MCP clients explicitly. User-level MCP
changes affect all projects using that client. If they are not selected,
shared Classic registrations remain active. Task, decision, question, release, and profile documents go into
each project's `.dyad/` directory. Migrated attachments are quarantined under
`.dyad/local/migrations/`; the review report is stored under
`.dyad/migrations/`.

After apply, validate each generated workspace:

```sh
dyad validate
```

For multiple projects, validate each destination in the report. Review privacy and
provenance before promoting any quarantined attachment into tracked project
content.

## Retry and recovery

If apply is interrupted, rerun the same command with the same source and
destination. Files that match the planned output are treated as already
applied; changed or unexpected files are reported as conflicts and left
untouched. Resolve conflicts by reviewing the original and generated files,
then choose a fresh destination if you need a clean retry. Do not delete or
rewrite the Classic source to make a retry appear successful.

The migration report records source digests and output hashes so that a
matching retry is safe. The original Classic database, attachments, and
project directories remain intact. To resume Classic operations, use the
preserved Classic executable or rebuild it from the `classic` branch; the new
`dyad` command operates on the migrated workspace.

## Current dogfood evidence

On 2026-12-07, after source repairs required by DEC-120, the read-only dry run
covered all eight registered Classic projects and 840 task documents. It
reported `ready=true`, `complete=true`, zero validation errors, zero conflicts,
balanced source-family coverage, and zero unsupported tables. It created no
target workspace files. No registered project has been applied.
