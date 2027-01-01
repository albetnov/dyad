package contextresolve

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
)

type testGit struct{ root string }

func (g testGit) TopLevel(context.Context, string) (string, error)      { return g.root, nil }
func (testGit) IsIgnored(context.Context, string, string) (bool, error) { return false, nil }

func TestResolveReturnsBoundedProgressivePlan(t *testing.T) {
	root := t.TempDir()
	service := workspace.NewService(testGit{root: root})
	if _, err := service.Init(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	initial, err := service.Read(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	rootContext := findKind(initial.Documents, document.KindContext)
	if rootContext.ID == "" {
		t.Fatal("root context was not initialized")
	}

	parentID, assignmentID, dependencyID := newID(t), newID(t), newID(t)
	oldDecisionID, currentDecisionID, releaseID, questionID := newID(t), newID(t), newID(t), newID(t)
	childContextID, unrelatedContextID := newID(t), newID(t)
	writeManaged(t, root, ".dyad/contexts/backend.md", contextDoc(childContextID, rootContext.ID, "internal/**"))
	writeManaged(t, root, ".dyad/contexts/design.md", contextDoc(unrelatedContextID, rootContext.ID, "docs/**"))
	writeManaged(t, root, ".dyad/tasks/parent.md", taskDoc(parentID, "Program", "null", "[]", "[]", "null", "[]"))
	writeManaged(t, root, ".dyad/tasks/assignment.md", taskDoc(assignmentID, "Implement resolver", parentID, `[
  "`+dependencyID+`"
]`, `[
  "`+oldDecisionID+`"
]`, releaseID, "[\"internal/cli/**\"]"))
	writeManaged(t, root, ".dyad/tasks/dependency.md", taskDoc(dependencyID, "Build parser", "null", "[]", "[]", "null", "[]"))
	writeManaged(t, root, ".dyad/decisions/old.md", decisionDoc(oldDecisionID, "Use parser A", "superseded", "", currentDecisionID))
	writeManaged(t, root, ".dyad/decisions/current.md", decisionDoc(currentDecisionID, "Use parser B", "accepted", oldDecisionID, ""))
	writeManaged(t, root, ".dyad/releases/preview.md", releaseDoc(releaseID))
	writeManaged(t, root, ".dyad/questions/question.md", questionDoc(questionID, assignmentID, releaseID, currentDecisionID))
	report, err := service.Validate(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Valid {
		t.Fatalf("test workspace invalid: %#v", report.Diagnostics)
	}

	plan, err := NewService(service).Resolve(t.Context(), root, assignmentID, nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	paths := make(map[string]bool, len(plan.Items))
	for _, item := range plan.Items {
		paths[item.Path] = true
	}
	for _, want := range []string{
		".dyad/CONTEXT.md",
		".dyad/contexts/backend.md",
		".dyad/tasks/parent.md",
		".dyad/tasks/assignment.md",
		".dyad/tasks/dependency.md",
		".dyad/decisions/old.md",
		".dyad/decisions/current.md",
		".dyad/releases/preview.md",
		".dyad/questions/question.md",
	} {
		if !paths[want] {
			t.Errorf("context plan did not include %s: %#v", want, plan.Items)
		}
	}
	if paths[".dyad/contexts/design.md"] {
		t.Errorf("unrelated directory context was included: %#v", plan.Items)
	}
	if plan.Truncated {
		t.Fatal("unexpectedly truncated plan")
	}
}

func TestResolveDoesNotFollowDependencyReferencesTransitively(t *testing.T) {
	root := t.TempDir()
	service := workspace.NewService(testGit{root: root})
	if _, err := service.Init(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	assignmentID, firstDependencyID, secondDependencyID := newID(t), newID(t), newID(t)
	writeManaged(t, root, ".dyad/tasks/assignment.md", taskDoc(assignmentID, "Assignment", "null", "[\""+firstDependencyID+"\"]", "[]", "null", "[]"))
	writeManaged(t, root, ".dyad/tasks/first.md", taskDoc(firstDependencyID, "First dependency", "null", "[\""+secondDependencyID+"\"]", "[]", "null", "[]"))
	writeManaged(t, root, ".dyad/tasks/second.md", taskDoc(secondDependencyID, "Second dependency", "null", "[]", "[]", "null", "[]"))

	plan, err := NewService(service).Resolve(t.Context(), root, assignmentID, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Truncated || len(plan.Items) != 1 {
		t.Fatalf("expected bounded one-item plan, got %#v", plan)
	}
	for _, item := range plan.Items {
		if strings.Contains(item.Title, "Second dependency") {
			t.Fatal("transitive dependency was included")
		}
	}
	full, err := NewService(service).Resolve(t.Context(), root, assignmentID, nil, 20)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range full.Items {
		if item.ID == secondDependencyID {
			t.Fatal("resolver followed dependency references transitively")
		}
	}
}

func TestResolveRejectsMissingTaskAndUnsafePath(t *testing.T) {
	root := t.TempDir()
	service := workspace.NewService(testGit{root: root})
	if _, err := service.Init(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	resolver := NewService(service)
	if _, err := resolver.Resolve(t.Context(), root, newID(t), nil, 0); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("missing task error = %v", err)
	}
	if _, err := resolver.Resolve(t.Context(), root, "", []string{"../outside"}, 0); !errors.Is(err, ErrInvalidTargetPath) {
		t.Fatalf("unsafe path error = %v", err)
	}
}

func findKind(docs []document.Document, kind document.Kind) document.Document {
	for _, doc := range docs {
		if doc.Kind == kind && doc.Path == ".dyad/CONTEXT.md" {
			return doc
		}
	}
	return document.Document{}
}

func newID(t *testing.T) string {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	return id.String()
}

func writeManaged(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contextDoc(id, parent, scope string) string {
	return "---\nschema: dyad/context@1\nid: " + id + "\nscope: directory\nparent_id: " + parent + "\npath_scopes:\n  - " + scope + "\n---\n\nBackend instructions.\n"
}

func taskDoc(id, title, parent, dependencies, decisions, release, scopes string) string {
	return "---\nschema: dyad/task@1\nid: " + id + "\ntitle: " + title + "\nstatus: unassigned\nparent_id: " + parent + "\ndepends_on: " + dependencies + "\ndecision_refs: " + decisions + "\nrelease_id: " + release + "\npath_scopes: " + scopes + "\nacceptance_criteria:\n  - text: Preserve the behavior.\n    satisfied: false\ncreated_at: \"2026-12-07T00:00:00Z\"\nupdated_at: \"2026-12-07T00:00:00Z\"\n---\n\nAssignment details.\n"
}

func decisionDoc(id, title, status, predecessor, successor string) string {
	decidedAt, supersededAt := "null", "null"
	if status == "accepted" || status == "rejected" {
		decidedAt = "\"2026-12-07T00:00:00Z\""
	}
	if status == "superseded" {
		supersededAt = "\"2026-12-07T00:00:00Z\""
	}
	return "---\nschema: dyad/decision@1\nid: " + id + "\ntitle: " + title + "\nstatus: " + status + "\ncontext: A context.\noptions_considered: []\ndecision: Chosen.\nconsequences: Consequences.\ndecided_at: " + decidedAt + "\nsuperseded_at: " + supersededAt + "\nsupersedes_id: " + yamlNull(predecessor) + "\nsuperseded_by_id: " + yamlNull(successor) + "\npath_scopes: []\ncreated_at: \"2026-12-07T00:00:00Z\"\nupdated_at: \"2026-12-07T00:00:00Z\"\n---\n\nDecision details.\n"
}

func yamlNull(value string) string {
	if value == "" {
		return "null"
	}
	return value
}

func questionDoc(id, taskID, releaseID, decisionID string) string {
	return "---\nschema: dyad/question@1\nid: " + id + "\nquestion: Which behavior?\npriority: medium\nstatus: resolved\ntask_id: " + taskID + "\nrelease_id: " + releaseID + "\npath_scopes: []\nresolution_decision_id: " + decisionID + "\nresolved_at: \"2026-12-07T00:00:00Z\"\ncreated_at: \"2026-12-07T00:00:00Z\"\nupdated_at: \"2026-12-07T00:00:00Z\"\n---\n\nQuestion context.\n"
}

func releaseDoc(id string) string {
	return "---\nschema: dyad/release@1\nid: " + id + "\nname: Preview\nversion_tag: 0.1.0\nstatus: planned\ntask_ids: []\nquestion_ids: []\nforced: false\ncut_at: null\ngit_commit: \"\"\ngit_tag: \"\"\ngit_remote_url: \"\"\ncreated_at: \"2026-12-07T00:00:00Z\"\nupdated_at: \"2026-12-07T00:00:00Z\"\n---\n\nRelease goal.\n"
}
