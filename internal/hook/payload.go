// Package hook implements agent-harness hook handling for Dyad validation:
// a small per-edit parse tier plus a turn-end full validation, fed by the
// JSON payloads agent harnesses (Claude Code, Codex, and adapters such as
// the OpenCode plugin) deliver on stdin. The package never writes workspace
// source files and fails open: hook-internal problems are silent no-ops so
// a broken hook cannot derail an agent session.
package hook

import (
	"encoding/json"
	"strings"
)

// Kind identifies the normalized hook event.
type Kind int

const (
	// KindUnknown is an unrecognized or malformed payload.
	KindUnknown Kind = iota
	// KindPostToolUse is a per-edit notification.
	KindPostToolUse
	// KindStop is the turn-end notification.
	KindStop
)

// Payload is the normalized subset of a harness hook payload that Dyad
// needs. Harnesses that emit Claude Code-shaped payloads work unchanged;
// adapters translate their events into this shape.
type Payload struct {
	Kind           Kind
	SessionID      string
	Cwd            string
	ToolName       string
	FilePath       string
	StopHookActive bool
}

type rawPayload struct {
	HookEventName  string `json:"hook_event_name"`
	SessionID      string `json:"session_id"`
	SessionIDCamel string `json:"sessionID"`
	Cwd            string `json:"cwd"`
	ToolName       string `json:"tool_name"`
	ToolInput      struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
	StopHookActive bool `json:"stop_hook_active"`
}

// ParsePayload decodes one harness payload from raw stdin bytes. It reports
// ok=false for malformed or unrecognized payloads, which callers treat as
// silent no-ops.
func ParsePayload(raw []byte) (Payload, bool) {
	var decoded rawPayload
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Payload{}, false
	}
	payload := Payload{
		SessionID:      decoded.SessionID,
		Cwd:            decoded.Cwd,
		ToolName:       decoded.ToolName,
		FilePath:       decoded.ToolInput.FilePath,
		StopHookActive: decoded.StopHookActive,
	}
	if payload.SessionID == "" {
		payload.SessionID = decoded.SessionIDCamel
	}
	switch event := strings.ToLower(decoded.HookEventName); {
	case strings.Contains(event, "posttooluse") || strings.Contains(event, "post-tool-use"):
		payload.Kind = KindPostToolUse
	case strings.Contains(event, "stop"):
		payload.Kind = KindStop
	case payload.ToolName != "" || payload.FilePath != "":
		// Adapters that do not name the event: a tool payload is per-edit.
		payload.Kind = KindPostToolUse
	default:
		return Payload{}, false
	}
	return payload, true
}
