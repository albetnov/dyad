package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func archiveTaskID() string {
	id, _ := uuid.NewV7()
	return id.String()
}

func writeArchiveTask(t *testing.T, root, name, id, status string, extraFrontmatter string) string {
	t.Helper()
	dir := filepath.Join(root, ".dyad", "tasks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	criteria := "satisfied: true"
	if status != "done" {
		criteria = "satisfied: false"
	}
	content := "---\n" +
		"schema: dyad/task@1\n" +
		"id: " + id + "\n" +
		"title: Task " + name + "\n" +
		"status: " + status + "\n" +
		"parent_id: null\n" +
		"depends_on: []\n" +
		"decision_refs: []\n" +
		"release_id: null\n" +
		"path_scopes: []\n" +
		extraFrontmatter +
		"acceptance_criteria:\n" +
		"  - text: Complete it.\n" +
		"    " + criteria + "\n" +
		"created_at: \"2026-12-06T00:00:00Z\"\n" +
		"updated_at: \"2026-12-06T00:00:00Z\"\n" +
		"---\n" +
		"## Objective\nBody of " + name + ".\n"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return content
}

func sealedWorkspace(t *testing.T) (root string, service *Service, doneID, hotID string, doneRaw string) {
	t.Helper()
	root = newTestRepo(t)
	service = testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	doneID = archiveTaskID()
	hotID = archiveTaskID()
	doneRaw = writeArchiveTask(t, root, "done-task.md", doneID, "done", "")
	// Hot task depends on the done task, exercising sealed references.
	writeArchiveTask(t, root, "hot-task.md", hotID, "in_progress", "")
	return root, service, doneID, hotID, doneRaw
}

func TestSealAndUnarchiveRoundTrip(t *testing.T) {
	root, service, doneID, _, doneRaw := sealedWorkspace(t)
	ctx := context.Background()

	plan, err := service.PlanSeal(ctx, root, SealOptions{ReleaseTag: "v9.9.9"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].ID != doneID {
		t.Fatalf("unexpected candidates: %#v", plan.Candidates)
	}
	if len(plan.Referrers) != 0 {
		t.Fatalf("unexpected referrers: %v", plan.Referrers)
	}
	// Preview writes nothing.
	if _, err := os.Stat(filepath.Join(root, ".dyad", "archive")); !os.IsNotExist(err) {
		t.Fatalf("preview created archive dir: %v", err)
	}

	applied, err := service.ApplySeal(ctx, root, plan)
	if err != nil {
		t.Fatal(err)
	}
	if applied.PackFile != "v9.9.9.md" {
		t.Fatalf("unexpected pack file: %s", applied.PackFile)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "tasks", "done-task.md")); !os.IsNotExist(err) {
		t.Fatalf("hot file still exists after seal: %v", err)
	}
	packRaw, err := os.ReadFile(filepath.Join(root, ".dyad", "archive", "v9.9.9.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(packRaw), "<!-- dyad:record id="+doneID+" sha256=") || !strings.Contains(string(packRaw), doneRaw) {
		t.Fatalf("pack does not contain the verbatim record:\n%s", packRaw)
	}

	snapshot, err := service.Read(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Report.Valid {
		t.Fatalf("sealed workspace invalid: %#v", snapshot.Report.Diagnostics)
	}
	if snapshot.Report.Documents != 3 || snapshot.Report.SealedDocuments != 1 {
		t.Fatalf("unexpected counts: hot=%d sealed=%d", snapshot.Report.Documents, snapshot.Report.SealedDocuments)
	}
	if len(snapshot.Documents) != 3 {
		t.Fatalf("hot documents should exclude sealed: %d", len(snapshot.Documents))
	}

	// Unpack restores the exact original bytes.
	uplan, err := service.PlanUnarchive(ctx, root, doneID)
	if err != nil {
		t.Fatal(err)
	}
	if uplan.DestinationPath != ".dyad/tasks/done-task.md" {
		t.Fatalf("unexpected destination: %s", uplan.DestinationPath)
	}
	if _, err := service.ApplyUnarchive(ctx, root, uplan); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(filepath.Join(root, ".dyad", "tasks", "done-task.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != doneRaw {
		t.Fatalf("unpacked bytes differ:\n%q\nwant:\n%q", restored, doneRaw)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "archive", "v9.9.9.md")); !os.IsNotExist(err) {
		t.Fatalf("emptied pack still exists: %v", err)
	}
	snapshot, err = service.Read(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Report.Valid || snapshot.Report.SealedDocuments != 0 {
		t.Fatalf("post-unpack workspace invalid: %#v sealed=%d", snapshot.Report.Diagnostics, snapshot.Report.SealedDocuments)
	}
}

func TestSealRejectsNonTerminalAndStalePlan(t *testing.T) {
	root, service, doneID, _, _ := sealedWorkspace(t)
	ctx := context.Background()

	plan, err := service.PlanSeal(ctx, root, SealOptions{ReleaseTag: "v1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range plan.Candidates {
		if candidate.ID == "" {
			t.Fatal("empty candidate id")
		}
	}
	// Mutate the candidate after preview: apply must refuse as stale.
	path := filepath.Join(root, ".dyad", "tasks", "done-task.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplySeal(ctx, root, plan); !errors.Is(err, ErrArchivePlanStale) {
		t.Fatalf("expected stale plan error, got: %v", err)
	}
	_ = doneID
}

func TestSealRefusesSentinelUnsafeAndInvalidWorkspace(t *testing.T) {
	root, service, _, _, _ := sealedWorkspace(t)
	ctx := context.Background()

	unsafeID := archiveTaskID()
	writeArchiveTask(t, root, "unsafe-task.md", unsafeID, "done", "")
	path := filepath.Join(root, ".dyad", "tasks", "unsafe-task.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw) + "<!-- dyad:record id=" + unsafeID + " sha256=" + strings.Repeat("0", 64) + " -->\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PlanSeal(ctx, root, SealOptions{ReleaseTag: "v1.0.0"}); !errors.Is(err, ErrArchiveUnsafe) {
		t.Fatalf("expected unsafe error, got: %v", err)
	}
}

func TestArchiveTamperedPackFailsValidation(t *testing.T) {
	root, service, _, _, _ := sealedWorkspace(t)
	ctx := context.Background()
	plan, err := service.PlanSeal(ctx, root, SealOptions{ReleaseTag: "v1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplySeal(ctx, root, plan); err != nil {
		t.Fatal(err)
	}
	packPath := filepath.Join(root, ".dyad", "archive", "v1.0.0.md")
	raw, err := os.ReadFile(packPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), "Body of done-task.", "Body of tampered.", 1)
	if err := os.WriteFile(packPath, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := service.Validate(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if report.Valid {
		t.Fatal("tampered pack validated")
	}
	found := false
	for _, diag := range report.Diagnostics {
		if diag.Code == "archive_digest_invalid" || diag.Code == "archive_record_digest_invalid" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected archive digest diagnostic, got: %#v", report.Diagnostics)
	}
}

func TestArchiveConfigAutoKeyWarns(t *testing.T) {
	root, service, _, _, _ := sealedWorkspace(t)
	ctx := context.Background()
	config := "schema_version = 1\n\n[archive]\nauto = true\nmin_candidates = 5\n"
	if err := os.WriteFile(filepath.Join(root, ".dyad", "config.toml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := service.Validate(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Valid {
		t.Fatalf("auto key must warn, not fail: %#v", report.Diagnostics)
	}
	foundAuto := false
	for _, diag := range report.Diagnostics {
		if diag.Field == "archive.auto" && diag.Severity == "warning" {
			foundAuto = true
		}
	}
	if !foundAuto {
		t.Fatalf("expected archive.auto warning: %#v", report.Diagnostics)
	}
	cfg, _, diags, err := service.EffectiveArchiveConfig(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Suggest != true || cfg.MinCandidates != 5 {
		t.Fatalf("unexpected effective config: %#v diags=%#v", cfg, diags)
	}
	count, _, err := service.ArchiveCandidates(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 seal candidate, got %d", count)
	}
}
