# `$dyad plan`

## Purpose and input

Translate human requirements into actionable Dyad specifications. Input may
come from the conversation, natural language, a requirements document,
investigation findings, accepted decisions, existing tasks, or an existing
Markdown plan. Conversion of an existing Markdown plan into Dyad documents is
approved for this command.

## Required context and preconditions

Read repository instructions and the relevant project and scoped context.
Inspect related tasks, decisions, questions, source documentation, and current
implementation. Create new tasks and decisions with `dyad prepare task` /
`dyad prepare decision` (or the MCP equivalents) when the binary is
available; read the [canonical protocol](protocol/v1.md) before direct
file edits, other document kinds, or authoring without the binary.
Confirm that a new Dyad workspace exists; if it does not,
explain that initialization is separate and continue with a draft only when
useful, without initializing automatically. Inspect CLI help for current
deterministic capabilities.

## Investigation and planning

1. Extract the intended outcome, motivation, requirements, constraints,
   exclusions, and explicit success evidence. Preserve provenance to the
   request or source document.
2. Check the implementation and accepted decisions for affected areas,
   existing work, dependencies, and conflicts. Investigate consequential
   uncertainty and clarify gaps that alter scope, product behavior, security,
   compatibility, or measurable acceptance.
3. For Markdown-plan conversion, read the source completely and map its
   requirements, milestones, dependencies, decisions, and open questions to
   the existing canonical document types. Preserve the source file byte for
   byte; do not replace it, delete it, or copy it wholesale into new records.
   Keep original wording when it carries requirements, distinguish proposed
   content from accepted decisions, and cite the source path in the resulting
   specification. Check for prior conversion or duplicates before creating
   records. Ask about ambiguous mappings rather than losing or inventing
   meaning.
4. Decompose work into a proportional number of tasks with meaningful
   execution boundaries. A small change may need one task; a complex
   initiative may need dependencies, decision records, questions, or a linked
   supporting specification. Avoid splitting by file count or implementation
   steps. Identify parallel work without spawning or orchestrating agents.
5. Write actionable objectives, scopes, constraints, dependencies, and
   measurable acceptance criteria. Explain the outcome and verification while
   leaving routine implementation choices to the executing engineer. Link
   related decisions and source material; do not duplicate their bodies.
6. Represent unresolved consequential choices as open questions or proposed
   decisions according to the canonical protocol. Keep task approval distinct
   from task status; do not claim approval, readiness, or implementation
   authorization that the human did not grant. Do not phrase an acceptance
   criterion as though an undecided mechanism were already settled: either
   make the criterion the desired outcome contingent on the linked open
   question or proposed decision, or record the choice that remains.

## Permitted changes and authority

The request permits creating or updating proposed specifications that are
needed to express the requested plan. It does not authorize implementing the
work, committing, publishing, or changing unrelated tasks. Preserve existing
IDs and relationships when refining existing plans. Do not silently alter an
accepted decision; surface conflicts and resolve them with the human before
representing the plan as consistent.

## Expected output and validation

Create only the canonical task, decision, question, and supporting documents
needed for the requirements. Then ensure validation has run — automatically
via hooks when wired, otherwise run the existing Dyad validator yourself.
Summarize
the intended outcome, created or updated documents, dependencies, unresolved
questions, assumptions, and validation result. Describe each unresolved
question in full in that summary — verbatim text, priority, anchor, what it
blocks, and options or a recommendation where you have one — and invite the
human to answer in the session; a count, bare IDs, or "see the documents" do
not satisfy this. If the human answers, record the decision and resolve the
question in the same session and confirm back; if they defer, state
explicitly that it remains open. A successful plan is independently
understandable by a fresh executor without the planning conversation.

## Completion and failure behavior

Finish when each material requirement is represented or explicitly identified
as unresolved, task boundaries and dependencies are coherent, acceptance
criteria are measurable, source Markdown remains intact, duplicate records
were avoided, and validation has been reported. Before reporting, cross-check
the unresolved items you will name in your summary against the documents:
each one must exist as a linked open question or proposed decision (or be
explicitly marked as needing human input with no settled criterion relying on
it). A chat summary does not persist unresolved uncertainty — if it is only in
your report and not in a document a fresh executor will read, the plan is not
finished. If authorization, workspace
state, conversion mapping, or a safe existing capability is missing, stop the
affected mutation, explain the limitation, and provide a draft or question
where useful. Planning never includes implementing the plan.
