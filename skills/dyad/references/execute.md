# `$dyad execute`

## Purpose and input

Implement an authorized code or documentation change inside the execute
loop: the claimed task is the contract, the edit is the work, and verified
criteria close it. Input is the requested change plus the task it belongs
to — an existing claimed task, a ready task to claim, or a change with no
task yet.

## Required context and preconditions

Read repository instructions, `.dyad/CONTEXT.md`, and the applicable scoped
context. Resolve the task before editing anything:

Before any Dyad operation, check whether the typed Dyad MCP tools are
available (`search_tasks`, `prepare_task`, `claim_task`,
`update_task_scopes`, `verify_task_criterion`, `complete_task`,
`validate_workspace`). If they are, use those tools for the whole loop;
treat the CLI forms below as fallback only.

1. Find the task covering this change — MCP `search_tasks`,
   `resolve_context`, or `list_ready_tasks` (CLI `dyad search`,
   `dyad context resolve --for-path <paths you will touch>`, `dyad ready`).
2. No covering task: create one with MCP `prepare_task` (CLI
   `dyad prepare task`) — title, `path_scopes` covering every path you will
   touch (prefer directory or glob scopes and include planned tests), and
   measurable criteria — before editing.
3. Claim it (MCP `claim_task`, CLI `dyad task claim`) and keep the lease token.
   Read the task and its linked decisions/questions in full; a criterion
   that depends on an open question or proposed decision names that link.

Reference the task by its canonical UUIDv7 (the stable identity) or by its
file path (`.dyad/tasks/<slug>.md`, `@…` as pasted from the TUI): CLI task
commands, typed MCP tools, and `resolve_context` accept either and resolve
paths to the UUID. Prefer the path when handing the task to a model (it
attaches the criteria directly); prefer the UUID in scripts, logs, and
anything that may outlive a rename or archive.

Completion bound for this section: a claimed task ID exists, its criteria
are measurable, and every planned edit falls inside its scope — or the
scope is corrected with MCP `update_task_scopes` (CLI `dyad task
set-scopes`) before editing begins. Never hand-edit `path_scopes` on a
claimed task.

## The execute loop

1. **Claim before editing.** Every edit step below runs under the claimed
   task. If the work drifts outside the task's scope, stop and update the
   scope with MCP `update_task_scopes` (CLI `dyad task set-scopes`) or
   create a linked task, then re-check before continuing. Do not patch
   `path_scopes` in frontmatter.
2. **Record progress in the task body** as you go: what changed, what was
   verified, what remains. The task body — not chat — is where a fresh
   executor resumes.
3. **Route ambiguity while working.** Consequential ambiguity that gates
   scope, behavior, security, compatibility, or acceptance becomes an open
   question (`dyad question raise`, MCP `raise_open_question`) anchored to
   this task; routine choices stay in your progress notes. Report every
   filed question in full in your session report per SKILL.md, and resolve
   it in-session when the human answers.
4. **Verify, then record criteria.** Run the verification each criterion
   names (tests, build, rendering, read-back). Only for criteria with
   evidence in hand, mark them satisfied with `dyad task verify-criterion
   TASK_ID --criterion "<exact text>"` (MCP `verify_task_criterion`); the
   tool owns the boolean and updated_at and keeps the lease bound to the new
   digest. Record the evidence in the progress note. Do not hand-edit
   `satisfied` or `updated_at`.
5. **Validate, then complete.** Ensure validation has run — automatically
   via hooks when wired, otherwise `dyad validate` (MCP
   `validate_workspace`) yourself. Complete the task (`dyad task complete`,
   MCP `complete_task`). A revision conflict means content changed outside
   the guarded operations; review the exact file, then use `--accept-revision`
   (or `dyad task accept-revision`) before retrying.
6. **Release when blocked.** If a dependency, question, or failure blocks
   completion, record the blocker and progress in the task, then release
   the claim (`dyad task release`, MCP `release_task`) so the work returns
   to the ready queue instead of holding a stale lease. To abandon the task
   entirely, use `dyad task cancel` (MCP `cancel_task`) instead of editing
   its status; to revive a terminal task, use `dyad task reopen` (MCP
   `reopen_task`).

## Permitted changes and authority

The request permits the code/doc edits the task's scope covers, plus task
content/progress edits the loop requires. It does not authorize scope
expansion beyond the claim, committing or publishing, editing unrelated
tasks, hand-editing lifecycle metadata, timestamps, or claimed `path_scopes`,
or silently superseding an accepted decision. Use the lifecycle tools for
status, criterion satisfaction, scope changes, cancellation, and reopening.
Preserve existing IDs and relationships; link related work instead of
absorbing it.

## Expected output

Summarize the change made, the task and its final state (completed, or
released with the blocker named), the evidence behind every flipped
criterion, and the validation result. Describe each unresolved question in
full — verbatim text, priority, anchor, what it blocks, options or a
recommendation — and invite an in-session answer, per SKILL.md.

## Completion and failure behavior

Finish when every criterion is verified and flipped (or explicitly left
unsatisfied with the reason recorded), validation has run and been
reported, and the task is completed — or released with the blocker and
next step recorded in its body. If authorization, workspace state, or a safe
capability is missing, stop the affected edit, record what is known in the
task, and release the claim rather than leaving the work half-owned.
Executing never includes re-planning settled scope; route scope changes
back through `plan` or `refine`.
