package classicmigration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectProjectByPath(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	child := filepath.Join(root, "nested")
	sibling := filepath.Join(base, "project-other")
	for _, dir := range []string{child, sibling} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(base, "alias")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	project := Project{ID: 1, RootPath: root}
	tests := []struct {
		name      string
		projects  []Project
		path      string
		wantID    int64
		wantError string
	}{
		{"root", []Project{project}, root, 1, ""},
		{"descendant", []Project{project}, child, 1, ""},
		{"symlink current", []Project{project}, filepath.Join(link, "nested"), 1, ""},
		{"symlink registered root", []Project{{ID: 2, RootPath: link}}, child, 2, ""},
		{"prefix sibling", []Project{project}, sibling, 0, "no Classic project"},
		{"missing registration", []Project{{ID: 3, RootPath: filepath.Join(base, "missing")}}, root, 0, "no Classic project"},
		{"nested ambiguity", []Project{project, {ID: 2, RootPath: child}}, child, 0, "multiple Classic projects"},
		{"duplicate ambiguity", []Project{project, {ID: 2, RootPath: link}}, root, 0, "multiple Classic projects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectProjectByPath(tt.projects, tt.path)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("error = %v, want %q", err, tt.wantError)
				}
				return
			}
			if err != nil || len(got) != 1 || got[0].ID != tt.wantID {
				t.Fatalf("selection = %+v, error = %v", got, err)
			}
		})
	}
}

func TestBuildSelectsCurrentProject(t *testing.T) {
	root := t.TempDir()
	source := newFixtureSource(root)
	source.snapshot.Projects = append(source.snapshot.Projects, Project{ID: 999, Name: "Other", RootPath: t.TempDir()})
	plan, err := Build(context.Background(), source, Options{SelectionPath: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Report.Projects) != 1 || plan.Report.Projects[0].LegacyProjectID != projectAlias(source.snapshot.Projects[0].ID) {
		t.Fatalf("unexpected selection: %+v", plan.Report.Projects)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("dry run changed destination: %v", err)
	}
	if _, err := Build(context.Background(), source, Options{SelectionPath: root, ProjectIDs: []int64{1}}); err == nil {
		t.Fatal("combined selection path and IDs should fail")
	}
}
