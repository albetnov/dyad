# Dyad upstream audit — trigger copy + MCP vs CLI

Scope: the setup-owned files installed in this repo by `dyad setup`
(dyad `6425ec2`, 2026-12-14) and the live `dyad mcp` server.
Everything below is either **Verified** (read/probed in this repo) or
**Suggestion** (upstream proposal). File as one upstream issue where noted.

## TL;DR

1. **Root cause of under-triggering:** Dyad is described everywhere as
   *planning/authoring only*. There is no execute workflow, so a direct
   “fix this bug / change this wording” never enters the Dyad loop
   outside plan mode.
2. **MCP is strong where it exists, absent where it matters most.**
   11 of 13 tools are fully typed with input+output schemas and server-side
   validation — genuinely better than CLI for authoring. But there are
   **0 resources, 0 prompts, no `resources/subscribe`, no fs→MCP sync
   events**. The “MCP events / sync from fs” leverage is **not built yet**;
   the index is refreshed on demand (`dyad index status` / search), not pushed.

---

## Part 1 — Trigger copy (why bug fixes skip Dyad)

### 1.1 Skill frontmatter + scope — Weakest (root cause)

Verified — `.agents/skills/dyad/SKILL.md:3-6, 67-68`:

> `description: Use when human engineering intent should become durable Dyad
> project context, investigation findings, plans, decisions, or refinements`
> “The skill interprets and authors specifications; it does not implement
> their planned code… A plan does not authorize implementation.”

A plain bug fix or copy change (“fix this”, “change this text”) matches none
of those nouns, so the skill never loads in normal execution. In plan mode
`$dyad plan` fires and creates tasks — hence “only in plan mode.”

**Suggestion (upstream):** add an *execute* semantic workflow and widen the
description: “…or executing a code/doc change under a claimed Dyad task.”
Explicitly state: *any implementation change finds-or-creates a task first;
the skill covers the task loop around the edit, not just authoring specs.*

### 1.2 Generated `AGENTS.md` block — Weak

Verified — `AGENTS.md:204-208` (`<!-- dyad:begin --> … <!-- dyad:end -->`,
setup-owned per `.dyad/setup.json`; `dyad setup` regenerates it):

One run-on paragraph. It says “read the relevant task before working” and
“record task progress,” but never states *when* a task is required, that a
fix/wording change counts, or the find-or-create → claim → complete loop.
It also omits `dyad search`, `context resolve --for-path`, and `prepare task
--scope/--criteria` (mentioned only vaguely as “create new task… documents”).

**Suggestion (upstream):** replace the paragraph with templated bullets in
`dyad setup instructions`: every code/doc change needs a task (no size
exception); find via `search`/`resolve --for-path`/`ready`, else
`prepare task` then `claim` *before* editing; record progress; mark
criteria only when verified; `validate` + `complete` (release if blocked);
read-only questions/reviews exempt.

### 1.3 Playbooks — Medium (authoring-only by design)

Verified — `.agents/skills/dyad/references/{init,explore,plan,decide,refine}.md`:

- All five are spec-authoring workflows; none covers implementing work
  under a claimed task. `refine` edits specs, never code.
- `plan.md:61-66, 98`: “does not authorize implementing the work…
  Planning never includes implementing the plan.”
- `explore.md:38-40`: “Create a task only when requested.”
- Grep confirms: no `execute` playbook exists; `prepare task` is mentioned
  only in `plan.md` + `SKILL.md`.

**Suggestion (upstream):** new `references/execute.md` mirroring `plan.md`’s
rigor for the implementation side: find-or-create+claim before editing,
progress notes in the task body, question/decision routing, criteria
flipping only on verification, `validate` → `complete` (accept-revision
rule), release-on-block. Also soften `explore.md`’s “create a task only
when requested” for the case where findings must persist.

### 1.4 `openai.yaml` — Weak, cheap fix

Verified — `.agents/skills/dyad/agents/openai.yaml:3`:

> `default_prompt: "Use $dyad to turn this engineering intent into a clear Dyad plan."`

Plan-only framing in the one string some harnesses surface first.

**Suggestion (upstream):** neutral prompt, e.g. “Use $dyad to plan or
execute this work under a Dyad task.”

### Not weak — leave alone

- `init.md:36-44` — pointer-only `AGENTS.md` block is correct design;
  detail belongs in the skill/template, not per-repo prose.
- `decide.md` + SKILL.md question-reporting rule (full verbatim text in
  session report) — good; keep.
- `references/protocol/v1.md` schemas — no error found; the gap is the
  *missing* execute lifecycle guidance, not wrong protocol text.

**Local workaround already applied:** this repo’s hand-written
`AGENTS.md` §Task tracking now mandates the task loop for every change
(find-or-create before editing, validate+complete before finishing).
It will fight the generated block until upstream fixes 1.1–1.3 — which is
the point of filing this.

---

## Part 2 — MCP vs CLI

### 2.1 What exists — Verified by probing `dyad mcp` (stdio, protocol 2025-06-18)

Server identity: `dyad-workspace v1`. Capabilities advertised:
`{logging, tools:{listChanged:true}}`. **13 tools:**

| Typed (input+output schema) | Legacy gateways (no output schema) |
| --- | --- |
| `prepare_task`, `prepare_decision` | `workspace` (search, ready, index, question\*, prepare\*) |
| `claim_task`, `complete_task` | `coordination` (heartbeat, transition, release, recover, …) |
| `validate_workspace` | |
| `resolve_context` | |
| `raise_open_question`, `list_open_questions`, `get_open_question`, `resolve_open_question` | |
| `check_release_questions` | |

Verified behaviors (probed live):

- `prepare_task` enforces `title`+`criteria`, generates UUIDv7/timestamps,
  validates refs, reports similar existing tasks + warnings. **Strictly
  better than `dyad prepare task` CLI** for agents — schema-validated
  before the call, structured result after; no frontmatter hand-authoring.
- `validate_workspace` returns structured `structuredContent`
  (`valid`, `documents`, `diagnostics[]` with code/severity/line/remediation)
  — better than parsing CLI text.
- Legacy gateways explicitly say “prefer typed…” in their descriptions and
  pass CLI args through — a deliberate deprecation path, already communicated
  to agents via tool descriptions.
- MCP is wired in all three local harnesses: `opencode.jsonc`
  (`dyad_workspace: dyad mcp`), `.codex/config.toml`, `.omp/mcp.json`.
  Setup supports 9 clients (`dyad setup --help`).

### 2.2 Why agents still favor CLI — Verified from the installed instructions

1. **The instructions say CLI.** `SKILL.md:31-35`: “Prefer the deterministic
   creation operations when the binary is available — `dyad prepare task` /
   `dyad prepare decision` (MCP `prepare_task`…)” — CLI named first, MCP as
   parenthetical. The generated `AGENTS.md` block and the MCP server’s own
   `instructions` field also lead with filesystem + CLI (`dyad validate`,
   `dyad context resolve TASK_UUID`, `dyad ready`).
2. **Shell is universal; MCP discovery is not.** Every harness here has a
   shell; MCP tools require the client to surface `tools.dyad_workspace.*`
   (Code Mode `search` → typed tools). Agents default to the path that
   always exists.
3. **CLI covers 100%; MCP covers ~70% typed.** No typed `search_task`,
   `list_ready_tasks`, `update_task`/`transition`, `heartbeat`, or
   `index_status` — those exist only behind the untyped `workspace`/
   `coordination` gateways, which agents reasonably avoid. The exact loop
   Part 1 adds (search → claim → edit → validate → complete) needs
   `workspace`+`coordination` for search/heartbeat/release today.
4. **No affordance to prefer MCP:** no resources/prompts (below), so there
   is no “sticky” MCP surface competing with the shell.

Verdict: MCP is **underused by instruction design, not by agent laziness** —
the skill, AGENTS block, and server instructions all point at CLI first.

### 2.3 The missing “events / sync” leverage — Verified absent

Probed live against `dyad mcp`:

- `resources/list` → `[]`; `resources/templates/list` → `[]`; `prompts/list` → `[]`
- `resources/subscribe` → `-32601 method not found`
- No `notifications/*` observed; capabilities advertise only
  `logging` + `tools.listChanged`
- Index state (`dyad index status`): generation-counted, “Refreshed on
  demand” — `search` reports `fresh:true` because it refreshes, not because
  the server pushed an update. There is **no fs watcher → MCP notification**
  path today.

So the hope “sync from fs to MCP is finally possible” is **not yet true**:
an agent holding MCP context has no way to learn “this task was just
edited/completed by another agent” except by re-calling a tool.

**Suggestions (upstream), in leverage order:**

1. **Resources + subscribe (biggest win):**
   `dyad://workspace`, `dyad://tasks/{id}`, `dyad://questions/open`,
   `dyad://ready` as resources; `resources/subscribe` + fs watcher emitting
   `notifications/resources/updated` on `.dyad/**` changes (debounced,
   digest-carrying). This turns MCP from request/response into a live sync
   channel — exactly the fs→MCP possible-now story.
2. **Typed lifecycle completion:** add `search_tasks`, `list_ready_tasks`,
   `heartbeat_task`, `release_task`, `transition_task`, `update_task`
   (progress/criteria edits) so the execute loop is fully typed; then
   deprecate the legacy gateways in descriptions, not just prefer-typed
   prose.
3. **Prompts:** `$dyad execute`, `$dyad plan`, `$dyad decide` as MCP prompts
   carrying the playbooks — clients that surface prompts get the workflow
   for free instead of hoping the skill description matches.
4. **Output-schema the legacy gateways** (or drop them): untyped `unknown`
   results force agents back to CLI text parsing.
5. **Flip the instruction order:** SKILL.md / AGENTS template / server
   `instructions` should say “prefer typed MCP tools when the
   `dyad_workspace` server is connected; CLI is the fallback” — one line
   per file, large behavioral effect.
6. **Cheap parity wins:** `tools/list` `listChanged:true` already allows a
   future hot-swap; expose index generation/digest in `validate_workspace`
   output so clients can detect staleness without a second call.

### 2.4 Where CLI genuinely wins (keep it)

- **Determinism/scripting:** `dyad prepare task --json`, `dyad validate`,
  exit codes — best for CI, hooks (`dyad setup hooks`), and shell-only
  harnesses. MCP should mirror, not replace.
- **Zero discovery cost:** `--help` introspection works everywhere;
  MCP requires client wiring (`dyad setup mcp` already automates this —
  verified in all three configs here, so this is solved, just undertaught).
