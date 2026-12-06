# Dyad Classic architecture

This document describes the pre-rewrite Dyad Classic runtime, preserved for
reference on the `classic` branch. Its [product specification](specification.md)
defines that implementation; [DESIGN.md](../DESIGN.md) describes its terminal
interface. The new Dyad product specification for `main` is
[new-dyad.md](new-dyad.md), with its accepted architecture in
[architecture-new-dyad.md](architecture-new-dyad.md). The Phase 0 evidence and
review decisions are in [phase0-assessment.md](phase0-assessment.md).

## Boundaries

The code uses feature-first domain packages with adapters at the edges. Feature
packages own their models, invariants, use cases, and repository interfaces.
They do not depend on SQLite, MCP, CLI, or TUI packages. `internal/core` is the
small shared kernel for identifiers, the clock, and common errors.
`internal/app` is the composition root: it opens the database, constructs
services, connects change hooks, and supplies dependencies to adapters.

```text
cmd/dyad
  └── internal/app
      ├── internal/cli, internal/mcp, internal/tui  (delivery adapters)
      ├── internal/<feature>                        (models and use cases)
      └── internal/store/sqlite                     (persistence adapter)
```

The main features are projects, tasks, decisions, questions, releases,
attachments, search, export/import, ledger sync, setup, and compound workflows.
`internal/bundle` assembles execution context from tasks, explicitly referenced
decisions, questions, and attachments. `internal/glance` provides a read model
for queues and status, and `internal/pathcomplete` reads directories lazily for
path suggestions. The embedded `skills/` files are the source for agent skills
installed by setup.

## State and data flow

Project records live in a central SQLite database under the user's XDG config
directory; attachment bytes are stored alongside it, outside the repository.
A registered project associates a repository root with its ledger. Tasks,
decisions, questions, and releases have project-local public identifiers;
attachments have globally unique identifiers. Claims are advisory metadata,
not authorization or locks.

CLI, MCP, and TUI requests reach feature services through their respective
adapters. Services validate domain rules and use repository ports; SQLite maps
between domain values and GORM rows. SQLite enables foreign keys, WAL, a busy
timeout, and normal synchronization, with one connection per process.
Relationship constraints preserve project ownership and allow transactional
graph imports. MCP stdout carries protocol frames only.

Feature services notify a change hook after successful writes. The app wires
that hook to the optional raw ledger mirror. The mirror is a derived export,
never a source of truth, and Dyad does not commit it. Portable `.dyadpack`
snapshots support moving project context between installations. Repository
specifications are canonical files; ledger attachments may capture snapshots
when traceability is useful.

The optional browser surface follows the same boundary. `dyad serve` is added
only to builds made with `-tags dyad_web`; that build embeds the Solid 2 client
from `internal/web/ui/dist/client`. The standard-library HTTP adapter in
`internal/web` owns session authentication, same-origin write checks, JSON
transport views, and SPA delivery. `internal/app` injects the existing project,
task, decision, question, release, and attachment services. The adapter never
opens SQLite or constructs domain services. Web mutations therefore keep the
same validation and change-hook synchronization as CLI writes. At startup,
`internal/app` opens the central database and composes those services once for the server lifetime;
request handlers reuse the same one-connection SQLite pool instead of running
schema migrations on each request. The listener
defaults to all interfaces for local network use; each process prints one
random access code and stores only its digest while issuing in-memory,
HTTP-only, same-site session cookies.

## Agent context

MCP v2 `start_task` claims work and returns its execution bundle in one call.
Bundles contain the task and its immediate relationships, relevant open
questions, attachments, and any explicitly referenced decisions. References
retain their original IDs while resolving supersession chains to the current
accepted decision. Tasks do not need decision references, and Dyad does not
infer decision relevance. Unanchored and unscoped open questions are
project-wide; task and release anchors take precedence, and otherwise question
path scopes are matched against task scopes. Project logs and search remain
available for other context.

## Terminal interface

The Bubble Tea v2 shell routes between Glance, Docket, and Releases. Components
own their local focus and selection state; the root owns routing, geometry,
and I/O ports. `Update` must not perform blocking I/O: commands and background
goroutines report results as messages. Views use shared semantic theme tokens
and must remain understandable without color. The engineering contract lists
the component boundaries, keyboard conventions, and terminal testing rules.
