package document

import (
	"fmt"
	"math"
	"math/big"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gobwas/glob"
)

var artifactHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validateFields(doc Document) []Diagnostic {
	var diagnostics []Diagnostic
	fields := doc.Fields
	if value, exists := fields["legacy_id"]; exists {
		text, ok := value.(string)
		if !ok || strings.TrimSpace(text) == "" {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "legacy_id", "field_type", "legacy_id must be a non-empty string", "Preserve the source system's ID as a quoted display alias."))
		}
	}
	required := map[Kind][]string{
		KindProject:  {"title"},
		KindContext:  {"scope", "parent_id"},
		KindTask:     {"title", "status", "depends_on", "path_scopes", "acceptance_criteria", "created_at", "updated_at"},
		KindDecision: {"title", "status", "context", "options_considered", "decision", "consequences", "supersedes_id", "superseded_by_id", "path_scopes", "created_at", "updated_at"},
		KindQuestion: {"question", "priority", "status", "path_scopes", "resolution_decision_id", "created_at", "updated_at"},
		KindRelease:  {"name", "version_tag", "status", "task_ids", "question_ids", "forced", "cut_at", "git_commit", "git_tag", "git_remote_url", "created_at", "updated_at"},
	}
	for _, field := range required[doc.Kind] {
		if _, exists := fields[field]; !exists {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, field, "field_required", fmt.Sprintf("required field %q is missing", field), "Add the field using the type shown in docs/protocol/v1.md."))
		}
	}
	for _, field := range stringFields(doc.Kind) {
		if value, exists := fields[field]; exists {
			text, ok := value.(string)
			if !ok || (isNonemptyStringField(doc.Kind, field) && strings.TrimSpace(text) == "") {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, field, "field_type", fmt.Sprintf("%q must be a non-empty string", field), "Set the field to a non-empty string."))
			}
		}
	}
	for _, field := range timestampFields {
		if value, exists := fields[field]; exists {
			if value == nil && field != "created_at" && field != "updated_at" {
				continue
			}
			text, ok := value.(string)
			if !ok || !strings.HasSuffix(text, "Z") {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, field, "field_type", fmt.Sprintf("%q must be a quoted RFC 3339 UTC string ending in Z", field), "Use a quoted timestamp such as `2026-12-06T00:00:00Z`."))
			} else if _, err := time.Parse(time.RFC3339, text); err != nil {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, field, "field_type", fmt.Sprintf("%q is not a valid RFC 3339 timestamp", field), "Use a valid quoted RFC 3339 UTC timestamp ending in Z."))
			}
		}
	}
	if created, ok := fields["created_at"].(string); ok {
		createdAt, err := time.Parse(time.RFC3339, created)
		if err == nil {
			for _, field := range []string{"decided_at", "superseded_at", "resolved_at", "cut_at"} {
				if value, ok := fields[field].(string); ok {
					occurredAt, parseErr := time.Parse(time.RFC3339, value)
					if parseErr == nil && occurredAt.Before(createdAt) {
						diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, field, "lifecycle_invalid", field+" cannot be earlier than created_at", "Set the event timestamp to a valid UTC time at or after document creation."))
					}
				}
			}
		}
	}
	if created, createdOK := fields["created_at"].(string); createdOK {
		if updated, updatedOK := fields["updated_at"].(string); updatedOK {
			createdAt, createdErr := time.Parse(time.RFC3339, created)
			updatedAt, updatedErr := time.Parse(time.RFC3339, updated)
			if createdErr == nil && updatedErr == nil && updatedAt.Before(createdAt) {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "updated_at", "lifecycle_invalid", "updated_at cannot be earlier than created_at", "Set updated_at to the latest lifecycle or tool mutation time in UTC."))
			}
		}
	}
	for field, kinds := range map[string][]Kind{
		"parent_id":                  {KindContext, KindTask},
		"release_id":                 {KindTask, KindQuestion},
		"task_id":                    {KindQuestion},
		"resolution_decision_id":     {KindQuestion},
		"partial_reason_decision_id": {KindTask},
		"supersedes_id":              {KindDecision},
		"superseded_by_id":           {KindDecision},
	} {
		if !hasKind(kinds, doc.Kind) {
			continue
		}
		if value, exists := fields[field]; exists && value != nil {
			text, ok := value.(string)
			if !ok || !isCanonicalUUIDv7(text) {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, field, "field_type", fmt.Sprintf("%q must be null or a canonical lowercase UUIDv7", field), "Use the referenced document's UUIDv7 identity or null."))
			}
		}
	}
	if values, exists := fields["depends_on"]; exists {
		diagnostics = append(diagnostics, validateIDList(doc, "depends_on", values)...)
	}
	if values, exists := fields["decision_refs"]; exists {
		if values != nil {
			diagnostics = append(diagnostics, validateIDList(doc, "decision_refs", values)...)
		}
	}
	if values, exists := fields["task_ids"]; exists {
		diagnostics = append(diagnostics, validateIDList(doc, "task_ids", values)...)
	}
	if values, exists := fields["question_ids"]; exists {
		diagnostics = append(diagnostics, validateIDList(doc, "question_ids", values)...)
	}
	if values, exists := fields["path_scopes"]; exists {
		diagnostics = append(diagnostics, validatePathScopes(doc, values)...)
	}
	if values, exists := fields["acceptance_criteria"]; exists && doc.Kind == KindTask {
		diagnostics = append(diagnostics, validateCriteria(doc, values)...)
	}
	if values, exists := fields["artifact_refs"]; exists {
		diagnostics = append(diagnostics, validateArtifactRefs(doc, values)...)
	}
	if values, exists := fields["options_considered"]; exists && doc.Kind == KindDecision {
		if _, ok := stringSlice(values); !ok {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "options_considered", "field_type", "`options_considered` must be a sequence of strings", "Use a YAML list of option strings."))
		}
	}
	if doc.Kind == KindContext {
		scope := asString(fields["scope"])
		if scope != "workspace" && scope != "directory" {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "scope", "field_type", "context scope must be `workspace` or `directory`", "Use `workspace` for the root context and `directory` for a nested context."))
		}
		if scope == "directory" {
			pathScopes, ok := stringSlice(fields["path_scopes"])
			if !ok || len(pathScopes) == 0 {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "path_scopes", "field_required", "directory context requires at least one path scope", "Set path_scopes to the workspace paths governed by this context."))
			}
		}
	}
	if doc.Kind == KindTask {
		status := asString(fields["status"])
		if !oneOf(status, "unassigned", "in_progress", "awaiting_review", "blocked", "done", "cancelled") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "status", "status_invalid", fmt.Sprintf("unsupported task status %q", status), "Use unassigned, in_progress, awaiting_review, blocked, done, or cancelled."))
		}
		if ratio, exists := fields["completion_ratio"]; exists {
			value, ok := numeric(ratio)
			if !ok || math.IsNaN(value) || value < .1 || value > .9 {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "completion_ratio", "field_type", "completion_ratio must be between 0.1 and 0.9", "Use a number from 0.1 through 0.9 for incomplete work, or omit it."))
			}
		}
	}
	if doc.Kind == KindDecision {
		status := asString(fields["status"])
		if !oneOf(status, "proposed", "accepted", "rejected", "superseded") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "status", "status_invalid", fmt.Sprintf("unsupported decision status %q", fields["status"]), "Use proposed, accepted, rejected, or superseded."))
		}
		if !hasLegacyID(fields) {
			if (status == "accepted" || status == "rejected") && !hasTimestamp(fields["decided_at"]) {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "decided_at", "lifecycle_invalid", fmt.Sprintf("a %s decision requires decided_at", status), "Record the decision lifecycle transition with the Dyad lifecycle tool so decided_at is timestamped."))
			}
			if status == "superseded" && !hasTimestamp(fields["superseded_at"]) {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "superseded_at", "lifecycle_invalid", "a superseded decision requires superseded_at", "Record supersession with the Dyad lifecycle tool so superseded_at is timestamped."))
			}
		}
	}
	if doc.Kind == KindQuestion {
		if !oneOf(asString(fields["priority"]), "critical", "high", "medium", "low") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "priority", "status_invalid", fmt.Sprintf("unsupported question priority %q", fields["priority"]), "Use critical, high, medium, or low."))
		}
		status := asString(fields["status"])
		if !oneOf(status, "open", "resolved") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "status", "status_invalid", fmt.Sprintf("unsupported question status %q", status), "Use open or resolved."))
		}
		resolution := fields["resolution_decision_id"]
		if status == "resolved" && resolution == nil {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "resolution_decision_id", "question_resolution_invalid", "a resolved question requires a decision reference", "Set resolution_decision_id to the resolving decision UUIDv7."))
		}
		if status == "open" && resolution != nil {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "resolution_decision_id", "question_resolution_invalid", "an open question cannot have a resolution decision", "Clear resolution_decision_id or mark the question resolved."))
		}
		if status == "resolved" && !hasTimestamp(fields["resolved_at"]) && !hasLegacyID(fields) {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "resolved_at", "lifecycle_invalid", "a resolved question requires resolved_at", "Resolve the question with the Dyad lifecycle tool so resolved_at is timestamped."))
		}
	}
	if doc.Kind == KindRelease && !oneOf(asString(fields["status"]), "planned", "cut") {
		diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "status", "status_invalid", fmt.Sprintf("unsupported release status %q", fields["status"]), "Use planned or cut."))
	}
	if value, exists := fields["forced"]; exists && doc.Kind == KindRelease {
		if _, ok := value.(bool); !ok {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "forced", "field_type", "`forced` must be a boolean", "Use true or false."))
		}
	}
	return diagnostics
}

var timestampFields = []string{"created_at", "updated_at", "decided_at", "superseded_at", "resolved_at", "cut_at"}

// hasTimestamp reports whether a required event timestamp is populated.
func hasTimestamp(value any) bool {
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) != ""
}

// hasLegacyID identifies migrated records whose original event timestamp may
// be unknown; strict tool-generated timestamps apply to native documents.
func hasLegacyID(fields map[string]any) bool {
	value, ok := fields["legacy_id"].(string)
	return ok && strings.TrimSpace(value) != ""
}

func stringFields(kind Kind) []string {
	switch kind {
	case KindProject:
		return []string{"title"}
	case KindTask:
		return []string{"title", "status", "last_summary"}
	case KindDecision:
		return []string{"title", "status", "context", "decision", "consequences"}
	case KindQuestion:
		return []string{"question", "priority", "status"}
	case KindRelease:
		return []string{"name", "version_tag", "status", "git_commit", "git_tag", "git_remote_url"}
	}
	return nil
}

func isNonemptyStringField(kind Kind, field string) bool {
	switch kind {
	case KindProject:
		return field == "title"
	case KindTask, KindDecision, KindRelease:
		return field == "title" || field == "name" || field == "version_tag"
	case KindQuestion:
		return field == "question"
	}
	return false
}

func validateIDList(doc Document, field string, value any) []Diagnostic {
	items, ok := stringSlice(value)
	if !ok {
		return []Diagnostic{fieldDiagnostic(doc.Path, doc.FieldLines, field, "field_type", fmt.Sprintf("%q must be a sequence of UUIDv7 strings", field), "Use a YAML list containing canonical lowercase UUIDv7 values.")}
	}
	var diagnostics []Diagnostic
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !isCanonicalUUIDv7(item) || seen[item] {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, field, "field_type", fmt.Sprintf("%q contains an invalid or duplicate UUIDv7", field), "Keep unique canonical UUIDv7 values in the list."))
			break
		}
		seen[item] = true
	}
	return diagnostics
}

func validatePathScopes(doc Document, value any) []Diagnostic {
	items, ok := stringSlice(value)
	if !ok {
		return []Diagnostic{fieldDiagnostic(doc.Path, doc.FieldLines, "path_scopes", "field_type", "path_scopes must be a sequence of workspace-relative paths or globs", "Use a YAML list of relative paths or glob patterns.")}
	}
	var diagnostics []Diagnostic
	for _, item := range items {
		clean := path.Clean(item)
		if item == "" || strings.HasPrefix(item, "/") || strings.HasPrefix(item, "~") || windowsDrivePath(item) || strings.Contains(item, "\\") || containsParentSegment(item) || clean == ".." || strings.HasPrefix(clean, "../") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "path_scopes", "path_scope_invalid", fmt.Sprintf("unsafe path scope %q", item), "Use a workspace-relative path or glob without parent traversal."))
			continue
		}
		if _, err := glob.Compile(item, '/'); err != nil {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "path_scopes", "path_scope_invalid", fmt.Sprintf("invalid path glob %q", item), "Correct the glob syntax."))
		}
	}
	return diagnostics
}

func validateCriteria(doc Document, value any) []Diagnostic {
	items, ok := value.([]any)
	if !ok {
		return []Diagnostic{fieldDiagnostic(doc.Path, doc.FieldLines, "acceptance_criteria", "field_type", "acceptance_criteria must be a sequence of objects", "Use a YAML list with text and satisfied fields.")}
	}
	var diagnostics []Diagnostic
	for index, item := range items {
		criterion, ok := item.(map[string]any)
		text, textOK := criterion["text"].(string)
		_, satisfiedOK := criterion["satisfied"].(bool)
		if !ok || !textOK || strings.TrimSpace(text) == "" || !satisfiedOK {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "acceptance_criteria", "field_type", fmt.Sprintf("acceptance criterion %d needs non-empty text and a boolean satisfied value", index+1), "Set each criterion's text and satisfied fields."))
			continue
		}
		for field := range criterion {
			if field != "text" && field != "satisfied" {
				diagnostics = append(diagnostics, warningDiagnostic(doc, "acceptance_criteria["+strconv.Itoa(index)+"]."+field))
			}
		}
	}
	if len(items) == 0 {
		diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "acceptance_criteria", "field_required", "a task needs at least one acceptance criterion", "Add at least one measurable criterion."))
	}
	return diagnostics
}

func validateArtifactRefs(doc Document, value any) []Diagnostic {
	items, ok := value.([]any)
	if !ok {
		return []Diagnostic{fieldDiagnostic(doc.Path, doc.FieldLines, "artifact_refs", "field_type", "artifact_refs must be a sequence of objects", "Use a YAML list with path and visibility fields.")}
	}
	var diagnostics []Diagnostic
	for index, item := range items {
		ref, ok := item.(map[string]any)
		if !ok {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "artifact_refs", "field_type", fmt.Sprintf("artifact reference %d must be a mapping", index+1), "Set path and visibility on each artifact reference."))
			continue
		}
		name, nameOK := ref["path"].(string)
		visibility, visibilityOK := ref["visibility"].(string)
		if !nameOK || !visibilityOK || !oneOf(visibility, "durable", "local") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "artifact_refs", "field_type", fmt.Sprintf("artifact reference %d needs a path and durable/local visibility", index+1), "Use a workspace-relative path and set visibility to durable or local."))
			continue
		}
		for field := range ref {
			if field != "path" && field != "visibility" && field != "sha256" && field != "caption" && field != "media_type" && field != "legacy_id" {
				diagnostics = append(diagnostics, warningDiagnostic(doc, "artifact_refs["+strconv.Itoa(index)+"]."+field))
			}
		}
		for _, field := range []string{"caption", "media_type", "legacy_id"} {
			if raw, exists := ref[field]; exists {
				if text, ok := raw.(string); !ok || (field == "legacy_id" && strings.TrimSpace(text) == "") {
					diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "artifact_refs", "field_type", fmt.Sprintf("artifact %s must be a string", field), "Preserve artifact provenance as string values."))
				}
			}
		}
		clean := path.Clean(name)
		if name == "" || clean == "." || path.IsAbs(name) || strings.HasPrefix(name, "~") || windowsDrivePath(name) || strings.Contains(name, "\\") || containsParentSegment(name) || clean == ".." || strings.HasPrefix(clean, "../") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "artifact_refs", "path_scope_invalid", fmt.Sprintf("unsafe artifact path %q", name), "Use a workspace-relative path without parent traversal."))
		}
		if visibility == "local" && clean != ".dyad/local" && !strings.HasPrefix(clean, ".dyad/local/") {
			diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "artifact_refs", "path_scope_invalid", "local artifacts must be under .dyad/local/", "Move the artifact into .dyad/local/ or mark it durable."))
		}
		if hash, exists := ref["sha256"]; exists {
			text, ok := hash.(string)
			if !ok || !artifactHashPattern.MatchString(text) {
				diagnostics = append(diagnostics, fieldDiagnostic(doc.Path, doc.FieldLines, "artifact_refs", "field_type", "artifact sha256 must be 64 lowercase hexadecimal characters", "Set sha256 to the lowercase SHA-256 digest or omit it."))
			}
		}
	}
	return diagnostics
}

func warningDiagnostic(doc Document, field string) Diagnostic {
	diagnostic := fieldDiagnostic(doc.Path, doc.FieldLines, field, "unknown_field", fmt.Sprintf("unknown field %q is preserved but not interpreted", field), "Check the document schema version; remove the field only if it is not needed by another tool.")
	diagnostic.Severity = SeverityWarning
	return diagnostic
}

func stringSlice(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	result := make([]string, len(items))
	for i, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, false
		}
		result[i] = text
	}
	return result, true
}

func hasKind(kinds []Kind, kind Kind) bool {
	for _, candidate := range kinds {
		if candidate == kind {
			return true
		}
	}
	return false
}

func asString(value any) string {
	text, _ := value.(string)
	return text
}

func numeric(value any) (float64, bool) {
	switch number := value.(type) {
	case int64:
		return float64(number), true
	case float64:
		return number, true
	case big.Int:
		value, _ := number.Float64()
		return value, true
	case *big.Int:
		if number != nil {
			value, _ := number.Float64()
			return value, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func oneOf(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

func containsParentSegment(value string) bool {
	for _, segment := range strings.Split(value, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

func windowsDrivePath(value string) bool {
	return len(value) >= 2 && ((value[0] >= 'a' && value[0] <= 'z') || (value[0] >= 'A' && value[0] <= 'Z')) && value[1] == ':'
}
