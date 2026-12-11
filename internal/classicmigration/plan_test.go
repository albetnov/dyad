package classicmigration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
)

type fakeSource struct {
	snapshot    Snapshot
	attachments map[int64][]byte
	copyErrors  map[int64]error
}

func (f *fakeSource) Snapshot(_ context.Context, archives map[string]string) (Snapshot, error) {
	snapshot := f.snapshot
	snapshot.UnknownRows = append([]UnknownTable(nil), f.snapshot.UnknownRows...)
	for index := range snapshot.UnknownRows {
		snapshot.UnknownRows[index].Exclusion = archives[snapshot.UnknownRows[index].Name]
	}
	return snapshot, nil
}

func (f *fakeSource) CopyAttachment(_ context.Context, id int64, dst io.Writer) error {
	if err := f.copyErrors[id]; err != nil {
		return err
	}
	_, err := dst.Write(f.attachments[id])
	return err
}

func (f *fakeSource) Close() error { return nil }

func TestBuildAndApplyClassicMigrationIsStableAndNonDestructive(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	source := newFixtureSource(root)
	options := Options{Destination: root}

	first, err := Build(ctx, source, options)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if !first.Report.Ready || !first.Report.Complete {
		t.Fatalf("migration plan is not ready: %+v", first.Report.Projects[0].Diagnostics)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("dry run created .dyad: stat error = %v", err)
	}

	second, err := Build(ctx, source, options)
	if err != nil {
		t.Fatalf("second Build() error = %v", err)
	}
	firstPlan, secondPlan := first.projects[0], second.projects[0]
	if firstPlan.SourceDigest != secondPlan.SourceDigest || firstPlan.Report.WorkspaceID != secondPlan.Report.WorkspaceID {
		t.Fatal("repeated dry runs did not preserve the source digest and workspace identity")
	}
	if len(firstPlan.DocumentFiles) != len(secondPlan.DocumentFiles) {
		t.Fatal("repeated dry runs produced different document counts")
	}
	for index := range firstPlan.DocumentFiles {
		if firstPlan.DocumentFiles[index].Path != secondPlan.DocumentFiles[index].Path || !bytes.Equal(firstPlan.DocumentFiles[index].Content, secondPlan.DocumentFiles[index].Content) {
			t.Fatalf("repeated dry runs changed output %q", firstPlan.DocumentFiles[index].Path)
		}
	}
	for _, file := range firstPlan.DocumentFiles {
		if strings.Contains(string(file.Content), "private-claim-marker") {
			t.Fatalf("private claim metadata appeared in shared document %s", file.Path)
		}
	}

	for _, mapping := range firstPlan.Report.Mappings {
		if mapping.Family == "task" || mapping.Family == "decision" {
			parsed, err := uuid.Parse(mapping.CanonicalID)
			if err != nil || parsed.Version() != 7 {
				t.Fatalf("mapping %s has non-UUIDv7 canonical ID %q", mapping.SourceID, mapping.CanonicalID)
			}
		}
	}

	result, err := Apply(ctx, first)
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if len(result.AppliedProjects) != 1 || result.AppliedProjects[0] != "PROJ-1" {
		t.Fatalf("Apply() result = %+v", result)
	}
	attachment := source.attachments[8]
	attachmentPath := filepath.Join(root, filepath.FromSlash(firstPlan.AttachmentFiles[0].Path))
	if actual, err := os.ReadFile(attachmentPath); err != nil || !bytes.Equal(actual, attachment) {
		t.Fatalf("archived attachment = %q, %v; want %q", actual, err, attachment)
	}
	taskPath := filepath.Join(root, ".dyad", "tasks", "TSK-9.md")
	taskDoc, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(taskDoc), "private-claim-marker") {
		t.Fatal("shared task document contains private claim metadata")
	}
	localBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(firstPlan.LocalManifestPath)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(localBytes, []byte("private-claim-marker")) {
		t.Fatal("local migration manifest omitted historical claim metadata")
	}
	retryResult, err := Apply(ctx, second)
	if err != nil {
		t.Fatalf("repeat Apply() error = %v", err)
	}
	if len(retryResult.AppliedProjects) != 0 || len(retryResult.AlreadyAppliedProjects) != 1 {
		t.Fatalf("repeat Apply() result = %+v, want a no-op", retryResult)
	}
	if err := os.WriteFile(taskPath, []byte("user edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	retry, err := Build(ctx, source, options)
	if err != nil {
		t.Fatalf("Build() after apply error = %v", err)
	}
	if retry.Report.Ready || len(retry.Report.Projects[0].Conflicts) == 0 {
		t.Fatal("changed migration target did not block a retry")
	}
	if _, err := Apply(ctx, retry); !errors.Is(err, ErrPlanNotReady) {
		t.Fatalf("Apply() with changed target error = %v, want ErrPlanNotReady", err)
	}
}

func TestBuildWarnsOnOversizedAttachmentAndKeepsItQuarantined(t *testing.T) {
	root := t.TempDir()
	source := newFixtureSource(root)
	payload := bytes.Repeat([]byte("x"), workspace.MaxDurableArtifactBytes+1)
	source.attachments[8] = payload
	source.snapshot.Projects[0].Attachments[0].Size = int64(len(payload))

	plan, err := Build(context.Background(), source, Options{Destination: root})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if !plan.Report.Ready {
		t.Fatalf("oversized attachment warning blocked the plan: %+v", plan.Report.Projects[0].Diagnostics)
	}
	warned := false
	for _, diag := range plan.Report.Projects[0].Diagnostics {
		if diag.Code == "artifact_too_large" && diag.Severity == document.SeverityWarning {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("oversized attachment produced no warning: %+v", plan.Report.Projects[0].Diagnostics)
	}
	if len(plan.projects[0].AttachmentFiles) != 1 || !strings.HasPrefix(plan.projects[0].AttachmentFiles[0].Path, ".dyad/local/migrations/") {
		t.Fatalf("oversized attachment was not quarantined locally: %+v", plan.projects[0].AttachmentFiles)
	}
}

func TestApplyResumesMatchingPartialMigration(t *testing.T) {
	root := t.TempDir()
	source := newFixtureSource(root)
	plan, err := Build(context.Background(), source, Options{Destination: root})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if !plan.Report.Ready || len(plan.projects[0].DocumentFiles) == 0 {
		t.Fatal("fixture did not produce a complete migration plan")
	}

	firstFile := plan.projects[0].DocumentFiles[0]
	partialPath := filepath.Join(root, ".dyad", filepath.FromSlash(firstFile.Path))
	if err := os.MkdirAll(filepath.Dir(partialPath), 0o755); err != nil {
		t.Fatalf("create partial migration directory: %v", err)
	}
	if err := os.WriteFile(partialPath, firstFile.Content, 0o644); err != nil {
		t.Fatalf("write partial migration file: %v", err)
	}

	result, err := Apply(context.Background(), plan)
	if err != nil {
		t.Fatalf("Apply() after partial run error = %v", err)
	}
	if len(result.AppliedProjects) != 1 || result.AppliedProjects[0] != "PROJ-1" {
		t.Fatalf("Apply() result = %+v, want resumed project", result)
	}
	for _, file := range plan.projects[0].DocumentFiles {
		path := filepath.Join(root, ".dyad", filepath.FromSlash(file.Path))
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read resumed file %s: %v", file.Path, err)
		}
		if !bytes.Equal(content, file.Content) {
			t.Fatalf("resumed file %s differs from the migration plan", file.Path)
		}
	}
}

func TestApplyRejectsSymlinkDestinationWithoutFollowingIt(t *testing.T) {
	root := t.TempDir()
	plan, err := Build(context.Background(), newFixtureSource(root), Options{Destination: root})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	external := filepath.Join(t.TempDir(), "external")
	if err := os.Mkdir(external, 0o755); err != nil {
		t.Fatalf("create external directory: %v", err)
	}
	sentinel := filepath.Join(external, "preserve.txt")
	const content = "outside the migration target\n"
	if err := os.WriteFile(sentinel, []byte(content), 0o600); err != nil {
		t.Fatalf("write external sentinel: %v", err)
	}
	if err := os.Symlink(external, filepath.Join(root, ".dyad")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if _, err := Apply(context.Background(), plan); err == nil {
		t.Fatal("Apply() followed a symlinked .dyad destination")
	}
	actual, err := os.ReadFile(sentinel)
	if err != nil {
		t.Fatalf("read external sentinel: %v", err)
	}
	if string(actual) != content {
		t.Fatalf("external sentinel changed to %q", actual)
	}
	entries, err := os.ReadDir(external)
	if err != nil {
		t.Fatalf("list external directory: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "preserve.txt" {
		t.Fatalf("external directory received migration files: %#v", entries)
	}
}

func TestBuildRequiresUnknownTableDisposition(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	source := newFixtureSource(root)
	source.snapshot.UnknownRows = []UnknownTable{{
		Name: "future_records", Count: 1, Rows: []json.RawMessage{json.RawMessage(`{"value":"kept locally"}`)},
	}}
	plan, err := Build(ctx, source, Options{Destination: root})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if plan.Report.Ready || plan.Report.UnknownTables[0].Disposition != "unsupported" {
		t.Fatal("unknown source table was not called out as unsupported")
	}

	plan, err = Build(ctx, source, Options{Destination: root, ArchiveTables: map[string]string{"future_records": "preserve this extension for later review"}})
	if err != nil {
		t.Fatalf("Build() with explicit archive error = %v", err)
	}
	if !plan.Report.Ready || plan.Report.UnknownTables[0].Disposition != "archived" {
		t.Fatalf("explicit table archive is not ready: %+v", plan.Report.UnknownTables)
	}
	manifest := plan.projects[0].LocalManifest
	if !bytes.Contains(manifest, []byte("kept locally")) {
		t.Fatal("local source manifest omitted explicitly archived unknown rows")
	}
}

func TestBuildRejectsAttachmentPayloadThatDoesNotMatchMetadata(t *testing.T) {
	root := t.TempDir()
	source := newFixtureSource(root)
	source.attachments[8] = []byte("changed size")
	plan, err := Build(context.Background(), source, Options{Destination: root})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if plan.Report.Ready {
		t.Fatal("migration with a mismatched attachment payload was marked ready")
	}
	if got := plan.Report.Projects[0].Coverage[10]; got.Family != "attachments" || got.Balanced {
		t.Fatalf("attachment coverage = %+v, want unbalanced", got)
	}
}

func TestBuildPreservesTasksWithoutCriteriaAndBlocksApply(t *testing.T) {
	for _, test := range []struct {
		name   string
		index  int
		legacy string
		status string
	}{
		{name: "unassigned", index: 0, legacy: "TSK-9", status: "unassigned"},
		{name: "historically done", index: 1, legacy: "TSK-10", status: "done"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			source := newFixtureSource(root)
			source.snapshot.Projects[0].Tasks[test.index].AcceptanceCriteria = nil
			if test.index == 0 {
				source.snapshot.Projects[0].TaskCriterionRows = nil
			}

			plan, err := Build(context.Background(), source, Options{Destination: root})
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			if plan.Report.Ready {
				t.Fatal("plan with a task missing criteria was marked ready")
			}

			var taskDoc string
			for _, file := range plan.projects[0].DocumentFiles {
				if file.Kind == "task" && file.LegacyID == test.legacy {
					taskDoc = string(file.Content)
					break
				}
			}
			if taskDoc == "" {
				t.Fatalf("task %s was omitted from the migration plan", test.legacy)
			}
			if !strings.Contains(taskDoc, "status: \""+test.status+"\"\n") {
				t.Fatalf("task status changed in generated document:\n%s", taskDoc)
			}
			if !strings.Contains(taskDoc, "acceptance_criteria: []\n") || strings.Contains(taskDoc, "satisfied: true") {
				t.Fatalf("migration synthesized acceptance criteria:\n%s", taskDoc)
			}

			if _, err := Apply(context.Background(), plan); !errors.Is(err, ErrPlanNotReady) {
				t.Fatalf("Apply() error = %v, want ErrPlanNotReady", err)
			}
			if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
				t.Fatalf("blocked apply wrote .dyad: stat error = %v", err)
			}
		})
	}
}

func newFixtureSource(root string) *fakeSource {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	claimedBy := "private-claim-marker"
	claimedSession := "private-session-marker"
	parent := int64(1)
	releaseID := int64(5)
	decisionID := int64(3)
	taskID := int64(1)
	return &fakeSource{
		attachments: map[int64][]byte{8: []byte("fixture attachment")},
		copyErrors:  map[int64]error{},
		snapshot: Snapshot{
			Source: SourceInfo{DatabasePath: filepath.Join(root, "classic.db"), AttachmentsDir: filepath.Join(root, "attachments")},
			Projects: []Project{{
				ID: 1, Name: "Fixture project", Description: "A migration fixture.", RootPath: root, CreatedAt: created,
				Tasks: []Task{{
					ID: 1, Number: 9, Title: "Parent task", Description: "Preserve task detail.", Status: "unassigned",
					ClaimedBy: &claimedBy, ClaimedBySession: &claimedSession, ClaimedAt: &created,
					CreatedAt: created, UpdatedAt: created, PathScopes: []string{"src/**"},
					AcceptanceCriteria: []Criterion{{Text: "Keep the task context.", Satisfied: false}},
					DecisionIDs:        []int64{3}, ReleaseID: &releaseID,
				}, {
					ID: 2, Number: 10, Title: "Child task", Status: "done", ParentID: &parent,
					CreatedAt: created, UpdatedAt: created,
					AcceptanceCriteria: []Criterion{{Text: "Complete the child task.", Satisfied: true}},
				}},
				Decisions: []Decision{{
					ID: 3, Number: 11, Title: "Use the new protocol", Context: "Migration context.",
					Options: []string{"Keep Classic", "Migrate"}, Decision: "Migrate", Consequences: "Keep the source.",
					Status: "accepted", CreatedAt: created, UpdatedAt: created,
				}},
				Questions: []Question{{
					ID: 4, Number: 2, TaskID: &taskID, ReleaseID: &releaseID, Text: "Review the export?", Context: "Fixture question.",
					Priority: "medium", Status: "open", CreatedAt: created, UpdatedAt: created,
				}},
				Releases: []Release{{
					ID: 5, Number: 1, Name: "First preview", VersionTag: "0.1.0", Status: "planned",
					GitRemoteURL: "https://user:token@example.test/repo", CreatedAt: created, UpdatedAt: created,
				}},
				Attachments: []Attachment{{
					ID: 8, TaskID: &taskID, Filename: "notes.txt", MediaType: "text/plain", Size: int64(len("fixture attachment")),
					Caption: "Fixture notes", CreatedAt: created, StorageKind: "full",
				}},
				TaskScopeRows:     []ScopeRow{{ID: 1, OwnerID: 1, Scope: "src/**"}},
				TaskCriterionRows: []CriterionRow{{ID: 1, TaskID: 1, Text: "Keep the task context.", Satisfied: false}},
				DecisionScopeRows: []ScopeRow{{ID: 2, OwnerID: 3, Scope: "docs/**"}},
				QuestionScopeRows: []ScopeRow{{ID: 3, OwnerID: 4, Scope: "docs/**"}},
				TaskDecisionRefs:  []TaskDecisionRef{{TaskID: 1, DecisionID: decisionID}},
			}},
		},
	}
}
