package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseStatusPorcelainZ(t *testing.T) {
	output := []byte(" M .dyad/tasks/a.md\x00?? .dyad/tasks/b.md\x00R  .dyad/tasks/new.md\x00.dyad/tasks/old.md\x00 D .dyad/tasks/gone.md\x00")
	want := []string{
		".dyad/tasks/a.md",
		".dyad/tasks/b.md",
		".dyad/tasks/new.md",
		".dyad/tasks/old.md",
		".dyad/tasks/gone.md",
	}
	if got := ParseStatusPorcelainZ(output); !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseStatusPorcelainZ = %v, want %v", got, want)
	}
	if got := ParseStatusPorcelainZ(nil); len(got) != 0 {
		t.Fatalf("empty output parsed to %v", got)
	}
}

func TestIgnoredBatchWithRealGit(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.log\nignored dir/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := GitCLI{}.Ignored(context.Background(), root, []string{"a.log", "b.txt", "ignored dir/x.md", "c.md"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"a.log": true, "ignored dir/x.md": true}
	for path, ignored := range want {
		if got[path] != ignored {
			t.Fatalf("Ignored[%q] = %v, want %v (all: %v)", path, got[path], ignored, got)
		}
	}
	if got["b.txt"] || got["c.md"] {
		t.Fatalf("non-ignored paths reported ignored: %v", got)
	}
	empty, err := GitCLI{}.Ignored(context.Background(), root, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty batch = (%v, %v)", empty, err)
	}
}
