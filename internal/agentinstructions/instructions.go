// Package agentinstructions defines the canonical MCP agent workflow.
package agentinstructions

// MCP is shared by setup and the MCP server. Backticks identify MCP tool names.
const MCP = "Dyad is a local project task ledger.\n" +
	"Use the single-record tools for task operations and named reads for individual records.\n" +
	"1. Use `search` for prior decisions and open questions.\n" +
	"   For lists, use the narrowest lifecycle filters: `list_tasks` with statuses for active work (unassigned, in_progress, awaiting_review, blocked) or status for one state; completed tasks require status=done. Results put non-done and newer tasks first. List pages default to 10 (max 100); follow next_cursor only when more results are needed.\n" +
	"   Use `list_decisions` with status=accepted for current guidance or status=proposed to review pending ADRs; results order accepted, proposed, rejected, superseded, newest first within each status. Use `list_questions` with status=open for unresolved questions; unfiltered results put open before resolved, and open questions sort critical to low priority, newest first within priority. Use `list_releases` with status=planned for upcoming milestones, and `list_attachments` with include_superseded=true only for revision history.\n" +
	"2. Use `start_task` with a stable request_id to claim work and receive its execution context. Claims are advisory; set takeover=true to replace another claimant. Explicit task decision references appear with their effective decisions in the bundle; use `search` or `list_decisions` to find others. Use `get_task_execution_bundle` to refresh context.\n" +
	"3. Record meaningful tasks with acceptance criteria. Create additional tasks only for independent ownership, persistent visibility, or a separate completion contract; use parent relationships when helpful. Keep implementation steps in your own plan. Load the `dyad-planning` and `dyad-migration` skills when applicable.\n" +
	"4. Use `raise_open_question` for ambiguity and `update_task_status` to block work when an answer is required.\n" +
	"5. Use `record_decision` with a stable request_id for consequential architectural decisions and supersede stale constraints when appropriate. Routine implementation choices and deferrals need no ADR; use task summaries for remaining work.\n" +
	"6. Use `attach_file` for evidence and `get_attachment` to read it.\n" +
	"7. Use `update_task_status` to report progress. Once every acceptance criterion is satisfied, use `complete_task` with a stable request_id and a summary naming decisions, verification, and deferred scope. If a done task's original outcome needs more work, use `reopen_task` with a reason; never move done back to active with `update_task_status`.\n"
