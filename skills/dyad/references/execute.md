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

1. Find the task covering this change — `dyad search` for the objective,
   `dyad context resolve --for-path <paths you will touch>` for path
   coverage, or `dyad ready` for claimable work (typed MCP equivalents:
   `search_tasks`, `resolve_context`, `list_ready_tasks`).
2. No covering task: create one with `dyad prepare task` (MCP
   `prepare_task`) — title, `--scope` for the paths you will touch,
   measurable `--criteria` — before editing.
3. Claim it (`dyad task claim`, MCP `claim_task`) and keep the lease token.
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
scope is corrected in the task before editing begins.

## The execute loop

1. **Claim before editing.** Every edit step below runs under the claimed
   task. If the work drifts outside the task's scope, stop, amend the task
   (scope/criteria) or create a linked task, and re-check before continuing.
2. **Record progress in the task body** as you go: what changed, what was
   verified, what remains. The task body — not chat — is where a fresh
   executor resumes.
3. **Route ambiguity while working.** Consequential ambiguity that gates
   scope, behavior, security, compatibility, or acceptance becomes an open
   question (`dyad question raise`, MCP `raise_open_question`) anchored to
   this task; routine choices stay in your progress notes. Report every
   filed question in full in your session report per SKILL.md, and resolve
   it in-session when the human answers.
4. **Verify, then flip criteria.** Run the verification each criterion
   names (tests, build, rendering, read-back). Flip `satisfied: true` only
   for criteria with evidence in hand; the progress note records that
   evidence beside the flip.
5. **Validate, then complete.** Ensure validation has run — automatically
   via hooks when wired, otherwise `dyad validate` (MCP
   `validate_workspace`) yourself. Complete the task (`dyad task complete`,
   MCP `complete_task`); if completion reports a revision conflict because
   you flipped criteria in the claimed file, retry with `--accept-revision`
   (or `dyad task accept-revision` first) after reviewing the exact file.
6. **Release when blocked.** If a dependency, question, or failure blocks
   completion, record the blocker and progress in the task, then release
   the claim (`dyad task release`, MCP `release_task`) so the work returns
   to the ready queue instead of holding a stale lease.

## Permitted changes and authority

The request permits the code/doc edits the task's scope covers, plus the
task progress and criteria edits the loop requires. It does not authorize
scope expansion beyond the claim, committing or publishing, editing
unrelated tasks, or silently superseding an accepted decision. Preserve
existing IDs and relationships; link related work instead of absorbing it.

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
