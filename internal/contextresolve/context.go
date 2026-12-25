// Package contextresolve builds small, deterministic reading plans for a
// workspace assignment. It returns document references; callers decide which
// documents to read or inject.
package contextresolve

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/pathscope"
	"github.com/albetnov/dyad/internal/workspace"
)

const DefaultLimit = 80
const MaxLimit = 500

var ErrTaskNotFound = errors.New("context task not found")
var ErrInvalidTargetPath = errors.New("context target path is invalid")

// Item is a document or artifact a fresh agent may choose to read.
type Item struct {
	ID       string `json:"id,omitempty"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Title    string `json:"title,omitempty"`
	LegacyID string `json:"legacy_id,omitempty"`
	Reason   string `json:"reason"`
	Sealed   bool   `json:"sealed,omitempty"`
}

// Plan is a bounded list of document references. It never embeds document
// bodies or follows arbitrary transitive references.
type Plan struct {
	Root        string                `json:"root"`
	WorkspaceID string                `json:"workspace_id,omitempty"`
	TaskID      string                `json:"task_id,omitempty"`
	TargetPaths []string              `json:"target_paths,omitempty"`
	Items       []Item                `json:"items"`
	Diagnostics []document.Diagnostic `json:"diagnostics,omitempty"`
	Truncated   bool                  `json:"truncated,omitempty"`
}

// Service resolves context against one current workspace filesystem view.
type Service struct {
	workspace *workspace.Service
}

// NewService constructs a resolver over the workspace reader.
func NewService(workspaceService *workspace.Service) *Service {
	return &Service{workspace: workspaceService}
}

// Resolve returns the root context, directory context applicable to target
// paths, the assigned task and its parent/dependency records, and directly
// linked decisions, releases, questions, and artifacts. If targetPaths is
// empty, task path scopes are used to find directory context. No bodies are
// concatenated and linked documents are not recursively expanded.
func (s *Service) Resolve(ctx context.Context, start, taskID string, targetPaths []string, limit int) (Plan, error) {
	if s == nil || s.workspace == nil {
		return Plan{}, fmt.Errorf("resolve context: workspace service is required")
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	snapshot, err := s.workspace.Read(ctx, start)
	if err != nil {
		return Plan{}, fmt.Errorf("read workspace for context resolution: %w", err)
	}
	plan := Plan{
		Root:        snapshot.Report.Root,
		WorkspaceID: snapshot.Report.WorkspaceID,
		Items:       []Item{},
		Diagnostics: append([]document.Diagnostic(nil), snapshot.Report.Diagnostics...),
	}

	paths := make([]string, 0, len(targetPaths))
	for _, target := range targetPaths {
		normalized, normalizeErr := pathscope.NormalizeFile(snapshot.Report.Root, target)
		if normalizeErr != nil {
			return plan, fmt.Errorf("%w: %q: %v", ErrInvalidTargetPath, target, normalizeErr)
		}
		paths = append(paths, normalized)
	}
	sort.Strings(paths)
	paths = compact(paths)
	plan.TargetPaths = paths

	docs := make([]document.Document, 0, len(snapshot.Files))
	byID := make(map[string]document.Document, len(snapshot.Files))
	for _, file := range snapshot.Files {
		if !file.Valid || file.Document.ID == "" {
			continue
		}
		doc := file.Document
		docs = append(docs, doc)
		byID[doc.ID] = doc
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Path < docs[j].Path })

	var assigned *document.Document
	if taskID != "" {
		// Accept a canonical UUIDv7 or a .dyad/tasks/<slug>.md path
		// (optionally @-prefixed, as pasted from the TUI). The plan always
		// reports the canonical UUID.
		resolved, resolveErr := workspace.ResolveTaskRefFromSnapshot(snapshot, taskID)
		if resolveErr != nil {
			return plan, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
		}
		taskID = resolved
		plan.TaskID = taskID
		doc, ok := byID[taskID]
		if !ok || doc.Kind != document.KindTask {
			return plan, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
		}
		assigned = &doc
	}

	items := make([]Item, 0, min(limit, len(docs)+8))
	itemByID := make(map[string]int, cap(items))
	itemByPath := make(map[string]int, cap(items))
	addDoc := func(doc document.Document, reason string) {
		if doc.ID == "" {
			return
		}
		if _, exists := itemByID[doc.ID]; exists {
			return
		}
		if _, exists := itemByPath[doc.Path]; exists {
			return
		}
		itemPath := doc.Path
		sealed := false
		if strings.HasPrefix(doc.Path, ".dyad/archive/") {
			sealed = true
			if idx := strings.Index(itemPath, "#"); idx >= 0 {
				itemPath = itemPath[:idx]
			}
		}
		item := Item{ID: doc.ID, Kind: string(doc.Kind), Path: itemPath, Title: titleFor(doc), Reason: reason, Sealed: sealed}
		if legacy, ok := doc.Fields["legacy_id"].(string); ok {
			item.LegacyID = legacy
		}
		itemByID[doc.ID] = len(items)
		itemByPath[doc.Path] = len(items)
		items = append(items, item)
	}
	addPath := func(name, reason string) {
		if name == "" {
			return
		}
		if _, exists := itemByPath[name]; exists {
			return
		}
		itemByPath[name] = len(items)
		items = append(items, Item{Kind: "artifact", Path: name, Title: path.Base(name), Reason: reason})
	}
	for _, doc := range docs {
		if doc.Kind == document.KindContext && fieldString(doc, "scope") == "workspace" {
			addDoc(doc, "workspace instructions")
		}
	}

	contextScopes := []string(nil)
	if assigned != nil {
		contextScopes = stringValues(assigned.Fields["path_scopes"])
	}
	for _, doc := range docs {
		if doc.Kind != document.KindContext || fieldString(doc, "scope") != "directory" {
			continue
		}
		scopes := stringValues(doc.Fields["path_scopes"])
		matches := false
		if len(paths) > 0 {
			for _, target := range paths {
				if pathscope.MatchesAny(scopes, target) {
					matches = true
					break
				}
			}
		} else if assigned != nil {
			matches = pathscope.Overlaps(scopes, contextScopes)
		}
		if matches {
			addContextChain(doc, byID, addDoc)
		}
	}

	if assigned != nil {
		addTaskChain(*assigned, byID, addDoc)
		for _, id := range stringValues(assigned.Fields["depends_on"]) {
			if dep, ok := byID[id]; ok && dep.Kind == document.KindTask {
				addDoc(dep, "direct task dependency")
			}
		}
		for _, id := range stringValues(assigned.Fields["decision_refs"]) {
			addDecisionChain(id, byID, addDoc)
		}
		if releaseID := fieldString(*assigned, "release_id"); releaseID != "" {
			if release, ok := byID[releaseID]; ok && release.Kind == document.KindRelease {
				addDoc(release, "task release")
			}
		}
		for _, doc := range docs {
			if doc.Kind != document.KindQuestion {
				continue
			}
			if fieldString(doc, "task_id") == assigned.ID || (fieldString(doc, "release_id") != "" && fieldString(doc, "release_id") == fieldString(*assigned, "release_id")) {
				addDoc(doc, "question linked to task or release")
				if decisionID := fieldString(doc, "resolution_decision_id"); decisionID != "" {
					addDecisionChain(decisionID, byID, addDoc)
				}
			}
		}
	} else if len(paths) > 0 {
		for _, doc := range docs {
			if doc.Kind != document.KindDecision && doc.Kind != document.KindQuestion {
				continue
			}
			if fieldString(doc, "status") == "superseded" || fieldString(doc, "status") == "resolved" {
				continue
			}
			if pathscope.Overlaps(stringValues(doc.Fields["path_scopes"]), pathScopesForPaths(paths)) {
				addDoc(doc, "active document scoped to target path")
			}
		}
	}

	for _, item := range append([]Item(nil), items...) {
		if item.ID == "" {
			continue
		}
		if doc, ok := byID[item.ID]; ok {
			for _, artifact := range artifactPaths(doc.Fields["artifact_refs"]) {
				addPath(artifact, "artifact referenced by "+string(doc.Kind))
			}
		}
	}

	if len(items) > limit {
		plan.Truncated = true
		items = items[:limit]
	}
	plan.Items = items
	return plan, nil
}

func addContextChain(doc document.Document, byID map[string]document.Document, add func(document.Document, string)) {
	chain := make([]document.Document, 0, 4)
	seen := make(map[string]bool)
	for current := doc; current.ID != "" && !seen[current.ID]; {
		seen[current.ID] = true
		chain = append(chain, current)
		parent := fieldString(current, "parent_id")
		if parent == "" {
			break
		}
		current, _ = byID[parent]
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if i == 0 {
			add(chain[i], "directory context matches target")
		} else {
			add(chain[i], "parent context for matching directory scope")
		}
	}
}

func addTaskChain(task document.Document, byID map[string]document.Document, add func(document.Document, string)) {
	chain := make([]document.Document, 0, 4)
	seen := make(map[string]bool)
	for current := task; current.ID != "" && !seen[current.ID]; {
		seen[current.ID] = true
		chain = append(chain, current)
		parent := fieldString(current, "parent_id")
		if parent == "" {
			break
		}
		current, _ = byID[parent]
	}
	for i := len(chain) - 1; i >= 0; i-- {
		reason := "task assignment"
		if i != 0 {
			reason = "parent task context"
		}
		add(chain[i], reason)
	}
}

func addDecisionChain(id string, byID map[string]document.Document, add func(document.Document, string)) {
	seen := make(map[string]bool)
	for id != "" && !seen[id] {
		seen[id] = true
		doc, ok := byID[id]
		if !ok || doc.Kind != document.KindDecision {
			return
		}
		add(doc, "task or question decision reference")
		id = fieldString(doc, "superseded_by_id")
	}
}

func titleFor(doc document.Document) string {
	for _, field := range []string{"title", "question", "name"} {
		if value := fieldString(doc, field); value != "" {
			return value
		}
	}
	return doc.Path
}

func fieldString(doc document.Document, name string) string {
	value, _ := doc.Fields[name].(string)
	return value
}

func stringValues(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && text != "" {
			result = append(result, text)
		}
	}
	return result
}

func artifactPaths(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	var result []string
	for _, item := range items {
		ref, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name, ok := ref["path"].(string); ok && name != "" {
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return compact(result)
}

func pathScopesForPaths(paths []string) []string {
	result := make([]string, 0, len(paths))
	for _, target := range paths {
		result = append(result, strings.TrimSuffix(target, "/")+"/**")
	}
	return result
}

func compact(values []string) []string {
	if len(values) < 2 {
		return values
	}
	result := values[:1]
	for _, value := range values[1:] {
		if value != result[len(result)-1] {
			result = append(result, value)
		}
	}
	return result
}
