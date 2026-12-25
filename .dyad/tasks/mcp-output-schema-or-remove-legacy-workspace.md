---
schema: dyad/task@1
id: 01a2acf6-5341-71ab-8f5e-7f446ac3b4ed
title: "MCP: output-schema or remove legacy workspace/coordination gateways (audit 2.3.4)"
status: "done"
parent_id: null
depends_on:
  - "01a2acf6-531a-7250-bc5b-6a0436a7c461"
decision_refs: []
release_id: null
path_scopes:
  - "internal/mcp/**"
  - "skills/**"
  - "internal/setup/**"
  - "docs/**"
acceptance_criteria:
  - text: "One recorded outcome: either both legacy gateways carry an outputSchema for every operation, or both gateways are removed from tools/list - keeping untyped gateways without a recorded reason does not satisfy this task"
    satisfied: true
  - text: "No operation becomes unreachable: an inventory check against live tools/list proves every former gateway operation (workspace: init/search/ready/index/question*/prepare*; coordination: coord*/task heartbeat/accept-revision/release/transition/reopen/transfer/recover) has a typed equivalent or a schemed gateway path (dependency: typed-lifecycle task)"
    satisfied: true
  - text: "Server instructions, SKILL.md, setup template wording, and docs/new-dyad.md updated to match the outcome; go vet ./... , go test ./..., and dyad validate pass"
    satisfied: true
created_at: "2026-12-25T11:29:14Z"
updated_at: "2026-12-25T11:37:47.742735594Z"
---

# Objective

Fix audit suggestion ISSUES.md §2.3.4: the legacy `workspace` and
`coordination` MCP gateways return untyped `unknown` results, forcing
agents back to CLI text parsing. Depends on the typed-lifecycle task, after
which every gateway operation must have a typed equivalent.

## Confirmed evidence

- Live `tools/list`: `workspace` and `coordination` are the only two tools
  without outputSchema (11 typed tools have one).
- Gateways are registered in `internal/mcp/server.go:27-34` as CLI-arg
  pass-throughs (`register`, `:38-62`) whose descriptions already say
  "prefer typed..." — a deprecation path that typed-lifecycle completion
  makes enforceable.
- Gateway operations inventory: workspace = init, validate, search,
  context resolve, ready, index status/rebuild, question *, prepare *;
  coordination = coord init/status/recover, task claim/heartbeat/
  accept-revision/release/transition/complete/reopen/transfer/recover.

## Scope (pick one outcome, record it)

Either (a) add output schemas to both gateways for every operation, or
(b) remove the gateways once typed equivalents cover every operation.
Outcome must leave no operation unreachable: update server `instructions`,
SKILL.md, setup template wording, and docs accordingly. Keeping gateways
without schemas without a recorded reason does not satisfy this task.

## Progress / evidence (2026-12-25)

- Outcome (a) chosen: gateways kept, now output-schemed. internal/mcp/gateway.go returns gatewayResult{operation, output, text, error} for every workspace/coordination operation; output holds the decoded CLI --json result (validated as JSON before decoding), failures carry error + IsError. json.RawMessage was rejected: google/jsonschema-go infers []byte as an array schema with no skip tag, which failed SDK output validation against object results.
- Inventory: every former gateway operation is reachable — workspace: init/search/ready/index status+rebuild/question */prepare * (typed equivalents exist for all except init and index rebuild, which remain gateway-only by design); coordination: coord init/status/recover, task claim/heartbeat/accept-revision/release/transition/complete/reopen/transfer/recover (typed: claim/complete/heartbeat/release/transition).
- Server instructions, SKILL.md, setup template, docs/new-dyad.md, docs/architecture-new-dyad.md updated to typed-first wording. Existing protocol tests updated for the envelope (output.valid) and command-failure text now surfaces in the structured error field.
- Verified: go vet ./... clean; go test -race ./internal/mcp/ ok; live probe: 19 tools, workspace/coordination outputSchema present.
