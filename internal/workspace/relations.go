package workspace

import (
	"fmt"

	"github.com/albetnov/dyad/internal/document"
)

type indexedDocument struct {
	doc document.Document
}

func validateRelations(docs []document.Document) []document.Diagnostic {
	byID := make(map[string]indexedDocument, len(docs))
	var diagnostics []document.Diagnostic
	for _, doc := range docs {
		if previous, exists := byID[doc.ID]; exists {
			diagnostics = append(diagnostics, document.Diagnostic{Code: "id_duplicate", Severity: document.SeverityError, Path: doc.Path, Field: "id", Message: fmt.Sprintf("document ID %s is already used by %s", doc.ID, previous.doc.Path), Remediation: "Give each document a unique UUIDv7 while preserving IDs for moves and revisions."})
			continue
		}
		byID[doc.ID] = indexedDocument{doc: doc}
	}

	taskParents := make(map[string][]string)
	contextParents := make(map[string][]string)
	taskDependencies := make(map[string][]string)
	decisionSupersession := make(map[string][]string)
	for _, doc := range docs {
		fields := doc.Fields
		switch doc.Kind {
		case document.KindContext:
			scope, _ := fields["scope"].(string)
			parent, _ := fields["parent_id"].(string)
			if doc.Path == ".dyad/CONTEXT.md" && (scope != "workspace" || parent != "") {
				diagnostics = append(diagnostics, relationDiag(doc, "reference_type", "the root context must have workspace scope and no parent", "Set scope to workspace and parent_id to null."))
			}
			if doc.Path != ".dyad/CONTEXT.md" && scope != "directory" {
				diagnostics = append(diagnostics, relationDiag(doc, "reference_type", "nested context documents must have directory scope", "Set scope to directory."))
			}
			if scope == "directory" && parent == "" {
				diagnostics = append(diagnostics, relationDiag(doc, "reference_missing", "directory context requires a parent context ID", "Set parent_id to the enclosing context document UUIDv7."))
			}
			if parent != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "parent_id", parent, document.KindContext, byID)...)
				contextParents[doc.ID] = []string{parent}
			}
		case document.KindTask:
			if parent, ok := fields["parent_id"].(string); ok && parent != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "parent_id", parent, document.KindTask, byID)...)
				taskParents[doc.ID] = []string{parent}
			}
			for _, dependency := range stringValues(fields["depends_on"]) {
				diagnostics = append(diagnostics, resolveReference(doc, "depends_on", dependency, document.KindTask, byID)...)
				taskDependencies[doc.ID] = append(taskDependencies[doc.ID], dependency)
			}
			for _, decision := range stringValues(fields["decision_refs"]) {
				diagnostics = append(diagnostics, resolveReference(doc, "decision_refs", decision, document.KindDecision, byID)...)
			}
			if release, ok := fields["release_id"].(string); ok && release != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "release_id", release, document.KindRelease, byID)...)
			}
			if fields["status"] == "done" {
				if !criteriaComplete(fields["acceptance_criteria"]) {
					diagnostics = append(diagnostics, relationDiag(doc, "lifecycle_invalid", "a done task must have every acceptance criterion satisfied", "Satisfy all criteria or keep the task in a non-terminal state."))
				}
			}
		case document.KindDecision:
			if predecessor, ok := fields["supersedes_id"].(string); ok && predecessor != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "supersedes_id", predecessor, document.KindDecision, byID)...)
			}
			if successor, ok := fields["superseded_by_id"].(string); ok && successor != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "superseded_by_id", successor, document.KindDecision, byID)...)
				decisionSupersession[doc.ID] = []string{successor}
			}
			status, _ := fields["status"].(string)
			successor, _ := fields["superseded_by_id"].(string)
			if status == "superseded" && successor == "" {
				diagnostics = append(diagnostics, relationDiag(doc, "decision_supersession_invalid", "a superseded decision must identify its successor", "Set superseded_by_id to the replacing decision UUIDv7."))
			}
		case document.KindQuestion:
			if task, ok := fields["task_id"].(string); ok && task != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "task_id", task, document.KindTask, byID)...)
			}
			if release, ok := fields["release_id"].(string); ok && release != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "release_id", release, document.KindRelease, byID)...)
			}
			if decision, ok := fields["resolution_decision_id"].(string); ok && decision != "" {
				diagnostics = append(diagnostics, resolveReference(doc, "resolution_decision_id", decision, document.KindDecision, byID)...)
			}
		case document.KindRelease:
			for _, task := range stringValues(fields["task_ids"]) {
				diagnostics = append(diagnostics, resolveReference(doc, "task_ids", task, document.KindTask, byID)...)
			}
			for _, question := range stringValues(fields["question_ids"]) {
				diagnostics = append(diagnostics, resolveReference(doc, "question_ids", question, document.KindQuestion, byID)...)
			}
			if fields["status"] == "cut" {
				if cutAt, ok := fields["cut_at"].(string); !ok || cutAt == "" {
					diagnostics = append(diagnostics, relationDiag(doc, "release_reference_invalid", "a cut release requires cut_at", "Set cut_at to the recorded UTC release cut time."))
				}
			}
		}
	}
	diagnostics = append(diagnostics, validateCycles(docs, taskParents, "parent_cycle", "parent_id")...)
	diagnostics = append(diagnostics, validateCycles(docs, contextParents, "parent_cycle", "parent_id")...)
	diagnostics = append(diagnostics, validateCycles(docs, taskDependencies, "dependency_cycle", "depends_on")...)
	diagnostics = append(diagnostics, validateCycles(docs, decisionSupersession, "decision_supersession_invalid", "superseded_by_id")...)
	diagnostics = append(diagnostics, validateSupersession(docs, byID)...)
	return diagnostics
}

// ValidateDocuments checks duplicate identities and typed relationships among
// already parsed managed documents. It is useful to validate an in-memory
// migration plan before any workspace files are written.
func ValidateDocuments(docs []document.Document) []document.Diagnostic {
	return validateRelations(docs)
}

func resolveReference(source document.Document, field, id string, kind document.Kind, byID map[string]indexedDocument) []document.Diagnostic {
	target, exists := byID[id]
	if !exists {
		return []document.Diagnostic{{Code: "reference_missing", Severity: document.SeverityError, Path: source.Path, Field: field, Line: source.FieldLines[field], Message: fmt.Sprintf("%s references missing document %s", field, id), Remediation: "Create the referenced document or remove/update the stale ID."}}
	}
	if target.doc.Kind != kind {
		return []document.Diagnostic{{Code: "reference_type", Severity: document.SeverityError, Path: source.Path, Field: field, Line: source.FieldLines[field], Message: fmt.Sprintf("%s must reference a %s document; %s is %s", field, kind, id, target.doc.Kind), Remediation: "Reference a document of the required kind."}}
	}
	return nil
}

func validateCycles(docs []document.Document, edges map[string][]string, code, field string) []document.Diagnostic {
	state := make(map[string]uint8, len(edges))
	var diagnostics []document.Diagnostic
	var visit func(string, map[string]bool)
	visit = func(id string, stack map[string]bool) {
		if state[id] == 2 {
			return
		}
		if state[id] == 1 {
			if item, ok := findDoc(docs, id); ok {
				diagnostics = append(diagnostics, relationDiag(item, code, fmt.Sprintf("%s relationships contain a cycle", field), "Remove one edge from the cycle."))
			}
			return
		}
		state[id] = 1
		stack[id] = true
		for _, next := range edges[id] {
			if stack[next] {
				if item, ok := findDoc(docs, id); ok {
					diagnostics = append(diagnostics, relationDiag(item, code, fmt.Sprintf("%s relationships contain a cycle", field), "Remove one edge from the cycle."))
				}
				continue
			}
			visit(next, stack)
		}
		delete(stack, id)
		state[id] = 2
	}
	for id := range edges {
		visit(id, make(map[string]bool))
	}
	return diagnostics
}

func validateSupersession(docs []document.Document, byID map[string]indexedDocument) []document.Diagnostic {
	var diagnostics []document.Diagnostic
	for _, doc := range docs {
		if doc.Kind != document.KindDecision {
			continue
		}
		predecessor, _ := doc.Fields["supersedes_id"].(string)
		successor, _ := doc.Fields["superseded_by_id"].(string)
		if predecessor != "" {
			previous, exists := byID[predecessor]
			if !exists || previous.doc.Kind != document.KindDecision {
				continue
			}
			if previous.doc.Fields["superseded_by_id"] != doc.ID || previous.doc.Fields["status"] != "superseded" {
				diagnostics = append(diagnostics, relationDiag(doc, "decision_supersession_invalid", "supersedes_id is not reciprocal with the previous decision", "Set the previous decision's superseded_by_id to this decision ID."))
			}
		}
		if successor != "" {
			next, exists := byID[successor]
			if !exists || next.doc.Kind != document.KindDecision {
				continue
			}
			if next.doc.Fields["supersedes_id"] != doc.ID || doc.Fields["status"] != "superseded" {
				diagnostics = append(diagnostics, relationDiag(doc, "decision_supersession_invalid", "superseded_by_id is not reciprocal with the next decision", "Set the successor's supersedes_id to this decision ID."))
			}
		}
	}
	return diagnostics
}

func relationDiag(doc document.Document, code, message, remediation string) document.Diagnostic {
	return document.Diagnostic{Code: code, Severity: document.SeverityError, Path: doc.Path, Message: message, Remediation: remediation}
}

func stringValues(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func criteriaComplete(value any) bool {
	criteria, ok := value.([]any)
	if !ok || len(criteria) == 0 {
		return false
	}
	for _, item := range criteria {
		criterion, ok := item.(map[string]any)
		if !ok || criterion["satisfied"] != true {
			return false
		}
	}
	return true
}

func findDoc(docs []document.Document, id string) (document.Document, bool) {
	for _, doc := range docs {
		if doc.ID == id {
			return doc, true
		}
	}
	return document.Document{}, false
}
