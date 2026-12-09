---
name: dyad-migration
description: Migrate a Classic Dyad ledger or existing project planning documents into a new Dyad workspace. Use when importing Classic data or turning existing Markdown plans into Dyad documents.
---

# Dyad migration

New Dyad stores durable project knowledge in repository `.dyad/` documents.
Follow repository instructions, including any explicit project-specific
tracking exception. Preserve source data and do not overwrite existing targets.

## Classic ledger

Use `dyad migrate classic --help` for source and destination options. First run
the default write-free dry run against the intended Classic source and selected
destination. Review the report, project mapping, validation errors, conflicts,
unsupported records, and attachment handling. Resolve all blockers and verify
the selected destination before using `--apply`. Apply requires a complete,
valid, conflict-free plan; it never edits the Classic database or attachment
tree and does not overwrite changed targets. Matching reruns are no-ops.
Migrated attachments start in ignored local quarantine; promote only selected
artifacts after reviewing their privacy and portability.

## Existing Markdown plans

1. Inventory the user-selected sources and their task, decision, question, and
   milestone units. Preserve each source and cite its repository path and
   section in the new documents. Check existing Dyad records to avoid duplicates.
2. Author only independently meaningful tasks and explicitly supported
   milestones. Preserve stated status, dependencies, acceptance criteria, and
   provenance without inventing decisions or outcomes. Record consequential
   decisions and unresolved questions as their own documents when appropriate.
   Use UUIDv7 document IDs and canonical references; retain old IDs as
   `legacy_id` when useful. Follow the workspace protocol and local conventions.
3. Keep source files in place. Reference existing repository files where useful;
   review privacy before copying or promoting artifacts, and keep private
   material in ignored local storage.
4. Run `dyad validate`, fix introduced errors, and compare the resulting
   documents to the inventory. Report source-to-document mappings, omissions,
   conflicts, and any unresolved questions. On reruns, reconcile existing
   records rather than duplicating them or overwriting changed work.

The CLI does not provide a general Markdown-plan importer or document creation
commands; author these documents through the filesystem. Classic migration and
manual plan conversion are separate workflows.
