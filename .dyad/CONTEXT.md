---
schema: dyad/context@1
id: 01a25b2d-0172-70a8-b736-b3350147187a
scope: workspace
parent_id: null
---

# Workspace context

## Project references

- [Repository instructions](../AGENTS.md) define engineering workflows,
  coordination, and repository-wide boundaries. Follow them for code changes
  and assigned work.
- [Product contract](../docs/new-dyad.md) defines accepted product behavior.
- [Architecture](../docs/architecture-new-dyad.md) describes system
  responsibilities, persistence, and component boundaries.
- [Protocol v1](../docs/protocol/v1.md) is canonical for `.dyad/` document
  schemas, templates, identities, and validation rules. Consult it when
  authoring or interpreting managed records.

## Workspace records

Tasks, decisions, questions, and releases live in their matching `.dyad/`
directories. For an assignment, use the context-resolution procedure in
`AGENTS.md` and read the returned records and references progressively.

## Dyad Classic

[`specification.md`](../docs/specification.md) and
[`architecture.md`](../docs/architecture.md) are historical Classic references.
Use [`migration-guide.md`](../docs/migration-guide.md) only for the explicit
Classic import workflow; ordinary workspace work uses the new protocol.
