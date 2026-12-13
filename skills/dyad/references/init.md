# `$dyad init`

## Purpose and input

Establish durable project identity and useful context for a greenfield or
existing repository. Use the repository contents and the human's current
conversation as evidence; ask about consequential gaps that cannot be
supported by those sources.

## Required context and preconditions

Read repository instructions, inspect the Git root and existing documentation,
and check for `.dyad/manifest.yaml`, `.dyad/PROJECT.md`, and `.dyad/CONTEXT.md`.
Determine whether the project already identifies itself as Dyad Classic. If
Classic identity or data is present, stop before initialization or migration
and explain the separate migration path. Inspect the installed CLI help before
using workspace initialization. Do not initialize merely because the skill
was invoked from a repository without a workspace; `$dyad init` is the explicit
request for that operation.

## Investigation

1. Inspect project documentation, repository structure, and existing agent
   instructions for established purpose, audience, architecture, constraints,
   and current conventions.
2. Separate documented facts and human statements from inference. Ask about
   gaps in project identity or direction that would materially change the
   profile; leave unsupported details out.
3. Use the existing Dyad CLI initialization operation when a new workspace is
   requested. Review its result before authoring foundational content. If a
   workspace already exists, preserve its identity and inspect it in place.
4. Write `.dyad/PROJECT.md` for durable product identity and `.dyad/CONTEXT.md`
   for discovery routes, document roles, and engineering boundaries. Keep the
   context document a router to deeper sources rather than a duplicate of
   them. Maintain the canonical protocol frontmatter and existing IDs.
5. Establish minimal agent onboarding guidance as part of this explicitly
   requested initialization. Read existing `AGENTS.md` and resolve any
   conflicting Dyad instructions before changing it. Use the existing
   project-scoped `dyad setup instructions` operation: preview with
   `--dry-run`, confirm the actions add only the Dyad section, then run the
   operation to apply it. The setup operation rechecks the current files and
   stops on malformed or modified managed sections. The pointer should direct
   agents to `.dyad/CONTEXT.md`; keep project details and workflow rules in
   their canonical documents.

## Permitted changes and authority

The requested workflow may initialize the new Dyad workspace, create or
refine its project profile and context, and add the minimal marked Dyad
pointer to project `AGENTS.md`. The setup operation preserves content outside
its managed section and reports malformed or conflicting sections; on any
conflict, leave `AGENTS.md` unchanged and explain what needs review. The
request does not authorize speculative tasks, decisions, migration,
replacement of existing documentation, or coordination bootstrap. Do not
change agent instructions wholesale. Clarify before recording inferred
product values as accepted intent.

## Output, validation, and completion

Report what was initialized or refined, the sources used, and any remaining
questions. When managed documents changed, validation hooks (when wired) have
run automatically; otherwise use the existing Dyad validator yourself and
report its actual result. Finish when the workspace is valid (if validation is
available), established project identity is represented without unsupported
claims, context routes to the relevant project knowledge, and the minimal
Dyad pointer is present in the managed `AGENTS.md` section or a reported
conflict has left existing instructions unchanged.

## Failure behavior

If initialization reports a conflict, leaves the workspace unchanged, or the
repository is Classic, stop without forcing or migrating it. If human input is
needed to establish product identity, ask and leave that part unrecorded. If
the binary or validator is unavailable, distinguish drafted content from
successfully initialized or validated workspace state.
