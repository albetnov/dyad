# `$dyad decide`

## Purpose and input

Evaluate a consequential engineering question or record a decision already
reached by the human. Input may be a question, alternatives, or a reference to
an existing decision.

## Required context and preconditions

Read repository instructions, relevant project and scoped context, related
decisions, tasks, requirements, and supporting evidence. Record new
decisions with `dyad prepare decision` (or MCP `prepare_decision`) when the
binary is available; read the [canonical protocol](protocol/v1.md) before
direct edits, supersession links, or authoring without the binary.
Confirm whether the human is asking for analysis, a recommendation, or a
recording of an already authorized choice.

## Investigation and decision record

1. Establish the decision context, consequences, constraints, and affected
   requirements. Search for a current decision before proposing another.
2. If unresolved, compare viable options and their material trade-offs. Give
   a recommendation when useful, while labeling it as a recommendation.
3. If the human has already decided, preserve the stated rationale and choices
   without forcing unnecessary reconsideration. Ask when the outcome or
   approval authority is ambiguous.
4. Record the decision with the canonical type and lifecycle. Use `proposed`
   when the human has not accepted it; use `accepted` only when the human's
   agreement is explicit. Change lifecycle metadata with the tools — `dyad
   decision accept|reject` (MCP `accept_decision`, `reject_decision`) and
   `dyad decision supersede` (MCP `supersede_decision`, whose `accepted` flag
   requires explicit human agreement) — never by hand-editing `status`,
   `decided_at`, `superseded_at`, or `updated_at`. For supersession, preserve
   the earlier decision; the tool records reciprocal links and timestamps.
5. Link relevant evidence and affected specifications. Update a task or
   question only when the relationship is necessary and authorized.

## Permitted changes and authority

The request permits decision analysis and, when appropriate, a canonical
decision record. A recommendation is not approval. Do not change the status or
meaning of an accepted decision without explicit human direction, rewrite
history, or treat ordinary implementation choices as architectural decisions.

## Expected output and validation

Report the decision or recommendation, rationale, options considered,
consequences, affected documents, and unresolved questions. Describe each
unresolved question in full (verbatim text, priority, anchor, what it blocks)
and invite the human to decide in the session; if they do, record the
accepted decision, resolve the question with reciprocal links, and confirm
the resolution back in the same report. Ensure managed document changes are
validated — via hooks when wired, otherwise run the existing Dyad validator
yourself — and report the actual result.

## Completion and failure behavior

Finish when the record distinguishes accepted direction from proposals,
preserves rationale and relevant history, links are coherent, and validation
has been reported. If authority, evidence, or supersession is unclear, leave
the record proposed or unchanged and ask; never invent acceptance or silently
invalidate an existing decision.
