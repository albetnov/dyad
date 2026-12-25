---
schema: dyad/task@1
id: 01a2acf6-52f3-712e-bcc3-57b09878d993
title: "Setup: templated AGENTS.md Dyad block stating the required task loop (audit 1.2)"
status: "done"
parent_id: null
depends_on:
  - "01a2acf6-52cd-7b44-8425-6b215e186d76"
decision_refs: []
release_id: null
path_scopes:
  - "internal/setup/**"
acceptance_criteria:
  - text: "The instructions template in internal/setup/setup.go is bullet-form inside the <!-- dyad:begin -->/<!-- dyad:end --> markers and states: every code/doc change needs a task with no size exception; find via dyad search, context resolve --for-path, or ready, else prepare task (--scope/--criteria) then claim before editing; record progress; mark criteria only when verified; validate + complete, release if blocked; read-only questions/reviews exempt"
    satisfied: true
  - text: "Template wording matches the execute playbook from the skill task (dependency) and flips instruction order: typed MCP tools preferred when dyad_workspace is connected, CLI as fallback (audit 2.3.5 setup-template half)"
    satisfied: true
  - text: "internal/setup tests updated and passing (setup_test.go/teardown_test.go references to the instructions constant and testdata/classic-instructions.txt): regeneration replaces a stale managed block, preserves content outside the markers, and still refuses malformed/conflicting managed sections; dyad validate passes"
    satisfied: true
created_at: "2026-12-25T11:29:13Z"
updated_at: "2026-12-25T11:31:56.65588275Z"
---

# Objective

Fix audit finding ISSUES.md §1.2: the generated AGENTS.md Dyad block is one
run-on paragraph that never states when a task is required or the
find-or-create -> claim -> complete loop.

## Confirmed evidence

- Template is `internal/setup/setup.go:23` (`const instructions`, between
  `<!-- dyad:begin -->` / `<!-- dyad:end -->` markers); `dyad setup` installs
  and regenerates it. It mentions `context resolve`, `ready`, `claim`,
  `validate`, `prepare`, but no `search`, no `resolve --for-path`, no
  required-before-editing rule, no size exemption boundary.

Discrepancy vs audit: this repo's `AGENTS.md` (210 lines) contains no
generated block and no `.dyad/setup.json`; its hand-written §Self-tracking
(lines 11-36) already approximates the loop. The fix therefore targets the
setup template (and its tests/testdata), which governs other repos — plus
regeneration behaviour, not this repo's AGENTS.md lines.

## Scope

Replace the paragraph with templated bullets in `dyad setup instructions`:
every code/doc change needs a task (no size exception); find via
`search` / `resolve --for-path` / `ready`, else `prepare task` then `claim`
before editing; record progress; mark criteria only when verified;
`validate` + `complete` (release if blocked); read-only questions/reviews
exempt. Also flip instruction order here: typed MCP preferred when
connected, CLI fallback (§2.3.5 setup-template half). Wording must match
the execute playbook from the skill task (dependency).

## Progress / evidence (2026-12-25)

- `internal/setup/setup.go` instructions template replaced with bullets matching execute.md: required task for every code/doc change (read-only exempt), find via search/resolve --for-path/ready else prepare + claim before editing, typed-MCP-preferred/CLI-fallback, progress + verified-criteria rules, validate+complete (accept-revision), release-on-block, question-reporting rule preserved verbatim in substance.
- Verified: `go test ./internal/setup/` ok (regeneration, marker preservation, conflict refusal covered by existing tests against the constant).
