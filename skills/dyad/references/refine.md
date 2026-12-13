# `$dyad refine`

## Purpose and input

Apply authorized feedback to an existing Dyad specification. Input may name a
task, decision, initiative, or change requested in the current conversation.

## Required context and preconditions

Resolve the target by canonical identity, not only a filename or display alias.
Read its current content, linked documents, applicable context, and project
instructions. Read the [canonical protocol](protocol/v1.md). Inspect current
CLI help for applicable lifecycle, ownership, and validation capabilities.

## Refinement

1. Translate the requested change into explicit requirements and identify all
   affected fields, criteria, relationships, and dependent documents.
2. Check accepted decisions and current task state for conflicts. Clarify
   changes that would alter approved scope, weaken criteria, change product
   semantics, or supersede accepted direction.
3. Re-read targets immediately before editing. If their contents or lifecycle
   changed during the work, pause and reconcile with the human rather than
   overwriting concurrent edits.
4. Make the smallest semantic edit that fulfills the request. Preserve UUIDs,
   history, unrelated content, and reciprocal relationships. Do not recreate
   an initiative to avoid understanding its existing state.
5. Use existing guarded CLI operations when the change requires task
   ownership or lifecycle control. Do not bypass an active owner's lease or
   recovery requirements with direct file edits. If the installed CLI cannot
   safely perform a required operation, leave that mutation unapplied and
   explain the limitation.
6. Ensure all affected managed documents are validated: via hooks when
   wired, otherwise run the existing Dyad validator yourself.

## Permitted changes and authority

Change only the target and related documents necessary for the requested
refinement. The request does not authorize unrelated scope expansion,
implementation, or rewriting historical decisions. Obtain human resolution
before treating a conflict with an accepted decision as approved.

## Expected output

Summarize the requested change, modified documents, preserved identities and
relationships, remaining inconsistencies, and validation result.

## Completion and failure behavior

Finish when the requested change is represented, unaffected requirements
remain intact, related documents are consistent or the remaining conflict is
explicit, and validation has been reported. If the target is ambiguous,
concurrently modified, actively owned, or cannot be safely changed through
available capabilities, stop the affected edit and explain what must be
resolved.
