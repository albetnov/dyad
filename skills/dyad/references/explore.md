# `$dyad explore`

## Purpose and input

Investigate an engineering question, uncertainty, or alternative and preserve
findings that will help a later decision or plan. Input may be a question,
objective, or bounded experiment request.

## Required context and preconditions

Read the project instructions and only the context, decisions, tasks, source
files, and external specifications relevant to the question. Check whether
the user authorized experiments and define a bounded scope before changing
anything. For managed document references or updates, read the
[canonical protocol](protocol/v1.md).

## Investigation

1. State the question and why it matters; identify what evidence would answer
   it.
2. Inspect relevant implementation and accepted project decisions. Cite
   source paths, symbols, commands, or primary sources so a future reader can
   verify findings.
3. Compare viable options when the question requires a choice. Describe
   constraints, trade-offs, risks, and unknowns; distinguish observation,
   inference, and recommendation.
4. Run only bounded, reversible experiments authorized by the request. Keep
   generated or temporary data out of tracked project knowledge unless it is
   useful evidence and the user authorizes retaining it.
5. Persist only findings with durable value. Prefer linking evidence from an
   existing task or decision. If neither fits, use ordinary Markdown in the
   project's established documentation location and make it discoverable from
   the relevant context; do not invent a research schema or create a record
   type for the skill.

## Permitted changes and authority

The request permits investigation and a recommendation. It does not silently
authorize production code changes, a task backlog, or an accepted decision.
Create a task only when requested — or when the findings must persist beyond
this session for later work to act on; prefer linking findings from an
existing task over creating a new one for them. Record a decision only through the
`decide` workflow and with the required human authority. Preserve privacy and
do not store raw transcripts or secrets.

## Output, validation, and completion

Present the question, evidence, findings, assumptions, alternatives, risks,
open questions, and recommendation as applicable. Link persisted findings
from relevant project knowledge. If managed documents changed, validation
hooks (when wired) have run automatically; otherwise run the existing
validator yourself and report its result. Finish when the question has an
evidence-backed answer or the remaining uncertainty and next decision are
clear, and durable findings are discoverable when persistence was warranted.
Unresolved questions you name in your report must also be discoverable from
the persisted findings or context links; a chat-only caveat is not persisted
knowledge. Describe each such question in full in your report (verbatim text,
priority, anchor, what it blocks, options or a recommendation) and invite an
in-session answer, per the shared reporting rule in SKILL.md; if persisted as
a question document, quote its text rather than only reporting that it was
recorded.

## Failure behavior

If evidence is unavailable or inconclusive, say what was inspected and what
remains unknown. If an experiment exceeds the authorized scope or could cause
irreversible effects, stop before running it and ask. Do not turn uncertainty
into a settled product or architecture claim.
