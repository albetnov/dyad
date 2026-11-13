---
name: dyad-planning
description: Plan, break down, or execute Dyad work as phases, subtasks, and steps. Use when creating or reorganizing Dyad tasks, numbering epics (E1-E99), or deciding how deep to decompose a phase.
---

# Dyad planning

Dyad is the plan. Shape it in three levels and decompose it in the direction the work moves.

## The hierarchy

| Level   | Title prefix  | Parent  | Range                 |
| ------- | ------------- | ------- | --------------------- |
| Phase   | `E1 — ...`    | none    | `E1`-`E99`         |
| Subtask | `E1.1 — ...`  | phase   | `E1.1`-`E1.99`     |
| Step    | `E1.1a — ...` | subtask | `E1.1a`-`E1.1z`    |

Create each phase as a root task, its subtasks as children, and its steps as
children of a subtask. Three levels is the whole ladder: a step is where
decomposition stops. A title carries its number, so `E1.1a` names its
phase and subtask without reading the tree.

## One active phase

Only the active phase has subtasks. Every other phase stays a single root task
with no children. Break down the next phase only when it becomes active.

Filling an empty ledger: create the phases you can name, numbered from `E1`,
and break down only `E1` to depth 2. Leave later phases as single tasks and
create no `E1.x.y` steps yet.

## Decompose lazily

The plan follows the phase, not the other way around. Accepted decisions and
discovered work routinely invalidate detail planned too early.

1. When a phase becomes active, create or revise its `E1.x` subtasks. Create
   only what the phase can finish.
2. When a subtask starts, create its `E1.x.y` steps. Steps are disposable:
   rewrite them when a decision changes the path.
3. When a subtask finishes, update the phase description with what shipped,
   what remains, and the verification run.
4. When a phase finishes, record its outcome and break down the next phase.

Lazy means late, not vague: every created task still carries a concrete title,
description, path scopes, and acceptance criteria.

## Use the ledger

1. `search` for prior decisions and open questions before planning.
2. Under MCP v2, `start_task` the phase to receive its execution context; under v1, call `claim_task` then load `get_task_execution_bundle`.
3. Turn an ambiguity into `raise_open_question`; move the task to `blocked`
   until it is answered.
4. Turn each design choice or deferral into `record_decision` under MCP v2 (`raise_decision_request` under v1), then
   accept or reject it.
5. Move status with `update_task_status` and a summary that names the phase.

## Done

The plan is correct when:

- every task's prefix matches its parent chain (`E1.1a` sits under `E1.1`,
  which sits under `E1`);
- no phase other than the active one has children;
- no task has a fourth-level child;
- every started subtask has the steps it needs, and no future phase has any;
- every acceptance criterion is satisfied by work, not by a plan entry.
