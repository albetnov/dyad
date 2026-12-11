package workspace

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
)

// This file implements the deterministic "prepare" creation operations for
// tasks and decisions, mirroring the question operations (RaiseQuestion):
// generated UUIDv7 identities and timestamps, reference validation against a
// valid snapshot, pre-write document validation, and no-clobber file
// allocation. Direct filesystem authoring remains a supported open operation;
// prepare is the preferred path when the Dyad binary is available.

// TaskCriterion is one acceptance criterion on a prepared task. Prepared
// tasks always start with every criterion unsatisfied.
type TaskCriterion struct {
	Text      string `json:"text"`
	Satisfied bool   `json:"satisfied"`
}

// TaskRecord is the resolved view of one task document.
type TaskRecord struct {
	ID                 string          `json:"id"`
	Path               string          `json:"path"`
	Title              string          `json:"title"`
	Status             string          `json:"status"`
	ParentID           string          `json:"parent_id,omitempty"`
	DependsOn          []string        `json:"depends_on"`
	DecisionRefs       []string        `json:"decision_refs"`
	ReleaseID          string          `json:"release_id,omitempty"`
	PathScopes         []string        `json:"path_scopes"`
	AcceptanceCriteria []TaskCriterion `json:"acceptance_criteria"`
	CreatedAt          string          `json:"created_at"`
	UpdatedAt          string          `json:"updated_at"`
}

// TaskInput describes a task to prepare. AcceptanceCriteria holds criterion
// texts; each starts unsatisfied. Body is optional Markdown; when empty a
// minimal Objective skeleton is generated.
type TaskInput struct {
	Title              string
	Body               string
	AcceptanceCriteria []string
	ParentID           string
	DependsOn          []string
	DecisionRefs       []string
	ReleaseID          string
	PathScopes         []string
}

// PrepareTaskResult is the outcome of preparing a task.
type PrepareTaskResult struct {
	Task     TaskRecord   `json:"task"`
	Similar  []TaskRecord `json:"similar,omitempty"`
	Warnings []string     `json:"warnings,omitempty"`
}

// DecisionInput describes a decision to prepare. Accepted must only be set
// when a human has explicitly agreed to the decision; otherwise the decision
// is recorded as proposed. Body is optional Markdown; when empty, Context,
// Decision, and Consequences sections are generated.
type DecisionInput struct {
	Title             string
	Context           string
	OptionsConsidered []string
	Decision          string
	Consequences      string
	PathScopes        []string
	Body              string
	Accepted          bool
}

// PrepareDecisionResult is the outcome of preparing a decision.
type PrepareDecisionResult struct {
	Decision DecisionRecord `json:"decision"`
}

// PrepareTask creates a new task document under .dyad/tasks in the
// unassigned state without hand-authored frontmatter. References must
// resolve to existing documents of the right kind, path scopes are
// validated, and at least one acceptance criterion is required. Tasks with
// near-identical titles already in the workspace are reported as similar.
func (s *Service) PrepareTask(ctx context.Context, start string, input TaskInput) (PrepareTaskResult, error) {
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return PrepareTaskResult{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return PrepareTaskResult{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return PrepareTaskResult{}, fmt.Errorf("task title is required")
	}
	criteria, err := normalizeCriteria(input.AcceptanceCriteria)
	if err != nil {
		return PrepareTaskResult{}, err
	}
	parentID := strings.TrimSpace(input.ParentID)
	if parentID != "" {
		if err := requireAnchor(snapshot, document.KindTask, parentID, "parent_id"); err != nil {
			return PrepareTaskResult{}, err
		}
	}
	dependsOn, err := checkedIDList(snapshot, document.KindTask, input.DependsOn, "depends_on")
	if err != nil {
		return PrepareTaskResult{}, err
	}
	decisionRefs, err := checkedIDList(snapshot, document.KindDecision, input.DecisionRefs, "decision_refs")
	if err != nil {
		return PrepareTaskResult{}, err
	}
	releaseID := strings.TrimSpace(input.ReleaseID)
	if releaseID != "" {
		if err := requireAnchor(snapshot, document.KindRelease, releaseID, "release_id"); err != nil {
			return PrepareTaskResult{}, err
		}
	}

	similar := similarTasks(snapshot, title)

	id, err := s.newID()
	if err != nil {
		return PrepareTaskResult{}, fmt.Errorf("generate task identity: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)
	prepared := TaskInput{
		Title: title, Body: input.Body, ParentID: parentID,
		DependsOn: dependsOn, DecisionRefs: decisionRefs, ReleaseID: releaseID,
		PathScopes: input.PathScopes,
	}
	for _, criterion := range criteria {
		prepared.AcceptanceCriteria = append(prepared.AcceptanceCriteria, criterion.Text)
	}
	contents := encodeTask(id, prepared, now)
	slug := slugifyFallback(title, "task")
	if _, diagnostics := document.ParseMarkdown(".dyad/tasks/"+slug+".md", contents); hasErrors(diagnostics) {
		return PrepareTaskResult{}, fmt.Errorf("encoded task is invalid: %s", diagnostics[0].Message)
	}
	relativePath, err := s.writeNewManagedFile(ctx, snapshot.Report.Root, "tasks", slug, contents)
	if err != nil {
		return PrepareTaskResult{}, err
	}
	scopes := append([]string(nil), input.PathScopes...)
	if scopes == nil {
		scopes = []string{}
	}
	record := TaskRecord{
		ID: id, Path: relativePath, Title: title, Status: "unassigned",
		ParentID: parentID, DependsOn: dependsOn, DecisionRefs: decisionRefs,
		ReleaseID: releaseID, PathScopes: scopes, AcceptanceCriteria: criteria,
		CreatedAt: now, UpdatedAt: now,
	}
	result := PrepareTaskResult{Task: record, Similar: similar}
	if len(similar) > 0 {
		result.Warnings = append(result.Warnings, fmt.Sprintf("%d similar task(s) already exist; see similar list", len(similar)))
	}
	return result, nil
}

// PrepareDecision creates a new decision document under .dyad/decisions
// without hand-authored frontmatter. The decision is proposed unless
// Accepted asserts explicit human agreement, in which case it is recorded
// as accepted with decided_at set.
func (s *Service) PrepareDecision(ctx context.Context, start string, input DecisionInput) (PrepareDecisionResult, error) {
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return PrepareDecisionResult{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return PrepareDecisionResult{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return PrepareDecisionResult{}, fmt.Errorf("decision title is required")
	}
	contextText := strings.TrimSpace(input.Context)
	decisionText := strings.TrimSpace(input.Decision)
	consequences := strings.TrimSpace(input.Consequences)
	options := make([]string, 0, len(input.OptionsConsidered))
	for _, option := range input.OptionsConsidered {
		if trimmed := strings.TrimSpace(option); trimmed != "" {
			options = append(options, trimmed)
		}
	}
	status := "proposed"
	decidedAt := ""
	if input.Accepted {
		status = "accepted"
		decidedAt = s.now().UTC().Format(time.RFC3339)
	}

	id, err := s.newID()
	if err != nil {
		return PrepareDecisionResult{}, fmt.Errorf("generate decision identity: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)
	contents := encodePreparedDecision(id, preparedDecision{
		Title: title, Context: contextText, Options: options,
		Decision: decisionText, Consequences: consequences,
		Status: status, DecidedAt: decidedAt, PathScopes: input.PathScopes, Body: input.Body,
	}, now)
	slug := slugifyFallback(title, "decision")
	if _, diagnostics := document.ParseMarkdown(".dyad/decisions/"+slug+".md", contents); hasErrors(diagnostics) {
		return PrepareDecisionResult{}, fmt.Errorf("encoded decision is invalid: %s", diagnostics[0].Message)
	}
	relativePath, err := s.writeNewManagedFile(ctx, snapshot.Report.Root, "decisions", slug, contents)
	if err != nil {
		return PrepareDecisionResult{}, err
	}
	scopes := append([]string(nil), input.PathScopes...)
	if scopes == nil {
		scopes = []string{}
	}
	record := DecisionRecord{
		ID: id, Path: relativePath, Title: title, Status: status, Decision: decisionText,
		Context: contextText, OptionsConsidered: options, Consequences: consequences,
		PathScopes: scopes, DecidedAt: decidedAt, CreatedAt: now, UpdatedAt: now,
	}
	return PrepareDecisionResult{Decision: record}, nil
}

// normalizeCriteria trims criterion texts and rejects empty entries. A task
// needs at least one criterion (protocol v1).
func normalizeCriteria(texts []string) ([]TaskCriterion, error) {
	criteria := make([]TaskCriterion, 0, len(texts))
	for _, text := range texts {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return nil, fmt.Errorf("acceptance criteria must not be empty")
		}
		criteria = append(criteria, TaskCriterion{Text: trimmed, Satisfied: false})
	}
	if len(criteria) == 0 {
		return nil, fmt.Errorf("a task needs at least one acceptance criterion")
	}
	return criteria, nil
}

// checkedIDList validates that every ID is a canonical UUIDv7 resolving to a
// document of the expected kind, with no duplicates. The result is non-nil.
func checkedIDList(snapshot Snapshot, kind document.Kind, ids []string, field string) ([]string, error) {
	result := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, fmt.Errorf("%s contains an empty entry", field)
		}
		if seen[id] {
			return nil, fmt.Errorf("%s contains duplicate %s", field, id)
		}
		seen[id] = true
		if err := requireAnchor(snapshot, kind, id, field); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, nil
}

// similarTasks reports existing tasks whose titles are exact or near
// duplicates of the given title, so callers can surface possible repetition
// without rejecting legitimate same-title work.
func similarTasks(snapshot Snapshot, title string) []TaskRecord {
	normalized := normalizeQuestionText(title)
	tokens := questionTokens(normalized)
	var similar []TaskRecord
	for _, doc := range snapshot.Documents {
		if doc.Kind != document.KindTask {
			continue
		}
		existing := normalizeQuestionText(fieldString(doc, "title"))
		if existing == normalized || jaccard(tokens, questionTokens(existing)) >= 0.75 {
			similar = append(similar, taskRecordFromDocument(doc))
		}
	}
	return similar
}

func taskRecordFromDocument(doc document.Document) TaskRecord {
	record := TaskRecord{
		ID: doc.ID, Path: doc.Path, Title: fieldString(doc, "title"),
		Status: fieldString(doc, "status"), ParentID: fieldString(doc, "parent_id"),
		DependsOn: fieldStringSlice(doc, "depends_on"), DecisionRefs: fieldStringSlice(doc, "decision_refs"),
		ReleaseID: fieldString(doc, "release_id"), PathScopes: fieldStringSlice(doc, "path_scopes"),
		CreatedAt: fieldString(doc, "created_at"), UpdatedAt: fieldString(doc, "updated_at"),
	}
	if record.DependsOn == nil {
		record.DependsOn = []string{}
	}
	if record.DecisionRefs == nil {
		record.DecisionRefs = []string{}
	}
	if record.PathScopes == nil {
		record.PathScopes = []string{}
	}
	if items, ok := doc.Fields["acceptance_criteria"].([]any); ok {
		for _, item := range items {
			if criterion, ok := item.(map[string]any); ok {
				text, _ := criterion["text"].(string)
				satisfied, _ := criterion["satisfied"].(bool)
				record.AcceptanceCriteria = append(record.AcceptanceCriteria, TaskCriterion{Text: text, Satisfied: satisfied})
			}
		}
	}
	if record.AcceptanceCriteria == nil {
		record.AcceptanceCriteria = []TaskCriterion{}
	}
	return record
}

// normalizeBody returns the caller's body (ensuring a title heading and a
// trailing newline) or the generated fallback skeleton.
func normalizeBody(title, body, fallback string) string {
	if strings.TrimSpace(body) == "" {
		return fallback
	}
	normalized := strings.TrimRight(body, " \t\r\n") + "\n"
	if !strings.HasPrefix(strings.TrimSpace(normalized), "#") {
		normalized = "# " + title + "\n\n" + normalized
	}
	return normalized
}

func encodeTask(id string, input TaskInput, now string) []byte {
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("schema: dyad/task@1\n")
	fmt.Fprintf(&builder, "id: %s\n", id)
	fmt.Fprintf(&builder, "title: %s\n", strconv.Quote(input.Title))
	builder.WriteString("status: unassigned\n")
	writeNullableID(&builder, "parent_id", input.ParentID)
	writeStringList(&builder, "depends_on", input.DependsOn)
	writeStringList(&builder, "decision_refs", input.DecisionRefs)
	writeNullableID(&builder, "release_id", input.ReleaseID)
	writeStringList(&builder, "path_scopes", input.PathScopes)
	builder.WriteString("acceptance_criteria:\n")
	for _, text := range input.AcceptanceCriteria {
		fmt.Fprintf(&builder, "  - text: %s\n    satisfied: false\n", strconv.Quote(text))
	}
	fmt.Fprintf(&builder, "created_at: %s\n", strconv.Quote(now))
	fmt.Fprintf(&builder, "updated_at: %s\n", strconv.Quote(now))
	builder.WriteString("---\n\n")
	builder.WriteString(normalizeBody(input.Title, input.Body,
		"# "+input.Title+"\n\n## Objective\n\nDescribe the intended outcome.\n"))
	return []byte(builder.String())
}

type preparedDecision struct {
	Title        string
	Context      string
	Options      []string
	Decision     string
	Consequences string
	Status       string
	DecidedAt    string
	PathScopes   []string
	Body         string
}

func encodePreparedDecision(id string, input preparedDecision, now string) []byte {
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("schema: dyad/decision@1\n")
	fmt.Fprintf(&builder, "id: %s\n", id)
	fmt.Fprintf(&builder, "title: %s\n", strconv.Quote(input.Title))
	fmt.Fprintf(&builder, "status: %s\n", strconv.Quote(input.Status))
	fmt.Fprintf(&builder, "context: %s\n", strconv.Quote(input.Context))
	writeStringList(&builder, "options_considered", input.Options)
	fmt.Fprintf(&builder, "decision: %s\n", strconv.Quote(input.Decision))
	fmt.Fprintf(&builder, "consequences: %s\n", strconv.Quote(input.Consequences))
	if input.DecidedAt == "" {
		builder.WriteString("decided_at: null\n")
	} else {
		fmt.Fprintf(&builder, "decided_at: %s\n", strconv.Quote(input.DecidedAt))
	}
	builder.WriteString("superseded_at: null\n")
	builder.WriteString("superseded_by_id: null\n")
	builder.WriteString("supersedes_id: null\n")
	writeStringList(&builder, "path_scopes", input.PathScopes)
	fmt.Fprintf(&builder, "created_at: %s\n", strconv.Quote(now))
	fmt.Fprintf(&builder, "updated_at: %s\n", strconv.Quote(now))
	builder.WriteString("---\n\n")
	fallback := "# " + input.Title + "\n\n## Context\n\n"
	if input.Context != "" {
		fallback += input.Context + "\n\n"
	}
	fallback += "## Decision\n\n"
	if input.Decision != "" {
		fallback += input.Decision + "\n\n"
	} else {
		fallback += "No decision has been recorded yet.\n\n"
	}
	fallback += "## Consequences\n\n"
	if input.Consequences != "" {
		fallback += input.Consequences + "\n"
	} else {
		fallback += "No consequences were recorded.\n"
	}
	builder.WriteString(normalizeBody(input.Title, input.Body, fallback))
	return []byte(builder.String())
}
