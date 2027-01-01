package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDecisionFixture(t *testing.T, root, name, id, status, decidedAt string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "decisions"), 0o755); err != nil {
		t.Fatal(err)
	}
	decided := "null"
	if decidedAt != "" {
		decided = `"` + decidedAt + `"`
	}
	content := "---\nschema: dyad/decision@1\nid: " + id + "\ntitle: " + name + "\nstatus: " + status + "\ncontext: Context.\noptions_considered: []\ndecision: Chosen.\nconsequences: Consequences.\ndecided_at: " + decided + "\nsuperseded_at: null\nsupersedes_id: null\nsuperseded_by_id: null\npath_scopes: []\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n"
	if err := os.WriteFile(filepath.Join(root, ".dyad", "decisions", name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeReleaseFixture(t *testing.T, root, name, id string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "releases"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nschema: dyad/release@1\nid: " + id + "\nname: Preview\nversion_tag: v1.0.0-preview.1\nstatus: planned\ntask_ids: []\nquestion_ids: []\nforced: false\ncut_at: null\ngit_commit: \"\"\ngit_tag: \"\"\ngit_remote_url: \"\"\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n"
	if err := os.WriteFile(filepath.Join(root, ".dyad", "releases", name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDecisionLifecycleAndSupersession(t *testing.T) {
	root := newTestRepo(t)
	service := questionTestService(root)
	ctx := context.Background()
	if _, err := service.Init(ctx, root, false); err != nil {
		t.Fatal(err)
	}
	const firstID = "0190a219-7c00-7000-8000-0000000000b1"
	const secondID = "0190a219-7c00-7000-8000-0000000000b2"
	writeDecisionFixture(t, root, "first.md", firstID, "proposed", "")

	accepted, err := service.AcceptDecision(ctx, root, firstID)
	if err != nil {
		t.Fatal(err)
	}
	if accepted.Status != "accepted" || accepted.DecidedAt == "" || accepted.UpdatedAt == "" {
		t.Fatalf("accepted decision = %+v", accepted)
	}
	if _, err := service.RejectDecision(ctx, root, firstID); !errors.Is(err, ErrDecisionTransition) {
		t.Fatalf("reject accepted decision error = %v, want ErrDecisionTransition", err)
	}

	writeDecisionFixture(t, root, "second.md", secondID, "proposed", "")
	if _, err := service.SupersedeDecision(ctx, root, firstID, secondID, SupersedeDecisionInput{}); !errors.Is(err, ErrDecisionTransition) {
		t.Fatalf("supersede accepted decision with proposed successor error = %v, want ErrDecisionTransition", err)
	}
	result, err := service.SupersedeDecision(ctx, root, firstID, secondID, SupersedeDecisionInput{Accepted: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Previous.Status != "superseded" || result.Previous.SupersededByID != secondID || result.Previous.SupersededAt == "" {
		t.Fatalf("previous decision = %+v", result.Previous)
	}
	if result.Successor.Status != "accepted" || result.Successor.SupersedesID != firstID || result.Successor.DecidedAt == "" {
		t.Fatalf("successor decision = %+v", result.Successor)
	}
	if report, err := service.Validate(ctx, root); err != nil || !report.Valid {
		t.Fatalf("workspace invalid after supersession: %+v %v", report.Diagnostics, err)
	}

	const thirdID = "0190a219-7c00-7000-8000-0000000000b3"
	writeDecisionFixture(t, root, "third.md", thirdID, "proposed", "")
	rejected, err := service.RejectDecision(ctx, root, thirdID)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Status != "rejected" || rejected.DecidedAt == "" {
		t.Fatalf("rejected decision = %+v", rejected)
	}
	got, err := service.GetDecision(ctx, root, thirdID)
	if err != nil || got.Status != "rejected" {
		t.Fatalf("get decision = %+v, %v", got, err)
	}
}

func TestCutReleaseRequiresResolvedBlockersAndRecordsMetadata(t *testing.T) {
	root := newTestRepo(t)
	service := questionTestService(root)
	ctx := context.Background()
	if _, err := service.Init(ctx, root, false); err != nil {
		t.Fatal(err)
	}
	const releaseID = "0190a219-7c00-7000-8000-0000000000c1"
	writeReleaseFixture(t, root, "preview.md", releaseID)
	if _, err := service.RaiseQuestion(ctx, root, QuestionInput{
		Question: "Ship without migration warning?", Context: "Blocks release.", Priority: "critical", ReleaseID: releaseID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CutRelease(ctx, root, releaseID, CutReleaseInput{}); !errors.Is(err, ErrReleaseBlocked) {
		t.Fatalf("cut with blocker error = %v, want ErrReleaseBlocked", err)
	}
	if _, err := service.CheckRelease(ctx, root, releaseID, true); err != nil {
		t.Fatal(err)
	}
	cut, err := service.CutRelease(ctx, root, releaseID, CutReleaseInput{
		GitCommit: "abc123", GitTag: "v1.0.0-preview.1", GitRemoteURL: "https://example.invalid/dyad.git",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cut.Status != "cut" || cut.CutAt == "" || cut.GitCommit != "abc123" || cut.GitTag != "v1.0.0-preview.1" || cut.GitRemoteURL != "https://example.invalid/dyad.git" {
		t.Fatalf("cut release = %+v", cut)
	}
	if _, err := service.CutRelease(ctx, root, releaseID, CutReleaseInput{}); !errors.Is(err, ErrReleaseTransition) {
		t.Fatalf("second cut error = %v, want ErrReleaseTransition", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".dyad", "releases", "preview.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "forced: true") || !strings.Contains(string(raw), `status: "cut"`) {
		t.Fatalf("cut release frontmatter = %s", raw)
	}
	if report, err := service.Validate(ctx, root); err != nil || !report.Valid {
		t.Fatalf("workspace invalid after cut: %+v %v", report.Diagnostics, err)
	}
}
