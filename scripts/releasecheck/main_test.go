package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

func TestFindRelease(t *testing.T) {
	doc := document.Document{Kind: document.KindRelease, Path: ".dyad/releases/preview.md", Fields: map[string]any{"version_tag": "v1.0.0-preview.1", "status": "planned", "git_commit": "", "git_tag": ""}}
	cases := []struct {
		name                string
		snapshot            workspace.Snapshot
		want, errorContains string
	}{
		{"valid", workspace.Snapshot{Report: workspace.Report{Valid: true}, Documents: []document.Document{doc}}, doc.Path, ""},
		{"missing", workspace.Snapshot{Report: workspace.Report{Valid: true}}, "", "found 0"},
		{"duplicate", workspace.Snapshot{Report: workspace.Report{Valid: true}, Documents: []document.Document{doc, doc}}, "", "found 2"},
		{"invalid workspace", workspace.Snapshot{Report: workspace.Report{Valid: false}}, "", "workspace is invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := findRelease(tc.snapshot, "v1.0.0-preview.1")
			if tc.errorContains != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorContains) {
					t.Fatalf("got %q, %v", got, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
	for _, tc := range []struct {
		field   string
		value   any
		message string
	}{{"status", "cut", "planned status"}, {"git_tag", "v0.0.1", "different git_tag"}, {"git_commit", "12345", "must leave git_commit empty"}} {
		t.Run(tc.field, func(t *testing.T) {
			fields := map[string]any{}
			for k, v := range doc.Fields {
				fields[k] = v
			}
			fields[tc.field] = tc.value
			changed := doc
			changed.Fields = fields
			_, err := findRelease(workspace.Snapshot{Report: workspace.Report{Valid: true}, Documents: []document.Document{changed}}, "v1.0.0-preview.1")
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestReleaseCheckReadsWorkspaceDocuments(t *testing.T) {
	root := t.TempDir()
	if output, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	service := workspace.NewService(git{})
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".dyad", "releases")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	data := `---
schema: dyad/release@1
id: 0190a219-7c00-7000-8000-000000000040
name: First preview
version_tag: v1.0.0-preview.1
status: planned
task_ids: []
question_ids: []
forced: false
cut_at: null
git_commit: ""
git_tag: ""
git_remote_url: ""
created_at: "2026-12-06T00:00:00Z"
updated_at: "2026-12-06T00:00:00Z"
---
`
	if err := os.WriteFile(filepath.Join(dir, "preview.md"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.Read(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	path, err := findRelease(snapshot, "v1.0.0-preview.1")
	if err != nil || path != ".dyad/releases/preview.md" {
		t.Fatalf("got %q, %v; diagnostics: %+v", path, err, snapshot.Report.Diagnostics)
	}
}
