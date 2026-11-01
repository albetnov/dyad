package pathcomplete

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent of %s: %v", relative, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", relative, err)
	}
}

func suggest(t *testing.T, completer *Completer, query string, limit int) []Suggestion {
	t.Helper()
	result, err := completer.Suggest(context.Background(), query, limit)
	if err != nil {
		t.Fatalf("Suggest(%q) error = %v", query, err)
	}
	return result.Suggestions
}

func names(suggestions []Suggestion) []string {
	out := make([]string, 0, len(suggestions))
	for _, item := range suggestions {
		out = append(out, item.Path)
	}
	return out
}

func TestSuggestOrderHiddenAndDefaults(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "")
	write(t, root, "spec.md", "")
	write(t, root, ".env", "")
	write(t, root, "src/main.go", "")
	write(t, root, "node_modules/lodash/index.js", "")
	write(t, root, ".git/config", "")

	completer := New(root)
	got := names(suggest(t, completer, "", 10))
	want := []string{"README.md", "spec.md", "src"}
	if len(got) != len(want) {
		t.Fatalf("suggestions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("suggestions = %v, want %v", got, want)
		}
	}
}

func TestSuggestDirectoryQuery(t *testing.T) {
	root := t.TempDir()
	write(t, root, "src/main.go", "")
	write(t, root, "src/util.go", "")

	got := names(suggest(t, New(root), "src/", 10))
	if len(got) != 2 || got[0] != "src/main.go" || got[1] != "src/util.go" {
		t.Fatalf("suggestions = %v", got)
	}
}

func TestDefaultIgnoreExplicitEscape(t *testing.T) {
	root := t.TempDir()
	write(t, root, "node_modules/lodash/index.js", "")

	completer := New(root)
	if got := names(suggest(t, completer, "", 10)); len(got) != 0 {
		t.Fatalf("root suggestions = %v, want none", got)
	}
	got := names(suggest(t, completer, "node_modules/", 10))
	if len(got) != 1 || got[0] != "node_modules/lodash" {
		t.Fatalf("explicit suggestions = %v", got)
	}
}

func TestGitignoreRules(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore", "*.log\n!keep.log\nbuild/\n/anchored.txt\n")
	write(t, root, "app.log", "")
	write(t, root, "keep.log", "")
	write(t, root, "build/out.bin", "")
	write(t, root, "anchored.txt", "")
	write(t, root, "sub/anchored.txt", "")

	completer := New(root)
	got := names(suggest(t, completer, "", 20))
	if !contains(got, "keep.log") {
		t.Fatalf("keep.log missing from %v", got)
	}
	for _, hidden := range []string{"app.log", "build", "anchored.txt"} {
		if contains(got, hidden) {
			t.Fatalf("%s should be ignored: %v", hidden, got)
		}
	}

	sub := names(suggest(t, completer, "sub/", 20))
	if !contains(sub, "sub/anchored.txt") {
		t.Fatalf("sub suggestions = %v", sub)
	}
}

func TestNestedGitignorePrecedence(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore", "*.tmp\n")
	write(t, root, "sub/.gitignore", "!keep.tmp\n")
	write(t, root, "sub/other.tmp", "")
	write(t, root, "sub/keep.tmp", "")

	got := names(suggest(t, New(root), "sub/", 20))
	if !contains(got, "sub/keep.tmp") {
		t.Fatalf("keep.tmp missing from %v", got)
	}
	if contains(got, "sub/other.tmp") {
		t.Fatalf("other.tmp should be ignored: %v", got)
	}
}

func TestSymlinksOnlyFiles(t *testing.T) {
	root := t.TempDir()
	write(t, root, "real.md", "text")
	if err := os.Symlink(filepath.Join(root, "real.md"), filepath.Join(root, "linked.md")); err != nil {
		t.Fatalf("link file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "dir"), filepath.Join(root, "linked-dir")); err != nil {
		t.Fatalf("link dir: %v", err)
	}

	got := names(suggest(t, New(root), "", 20))
	if !contains(got, "linked.md") {
		t.Fatalf("symlinked file missing from %v", got)
	}
	if contains(got, "linked-dir") {
		t.Fatalf("symlinked directory should be skipped: %v", got)
	}
}

func TestLimitAndTotal(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"} {
		write(t, root, name, "")
	}

	result, err := New(root).Suggest(context.Background(), "", 2)
	if err != nil {
		t.Fatalf("Suggest() error = %v", err)
	}
	if len(result.Suggestions) != 2 {
		t.Fatalf("suggestions = %v", result.Suggestions)
	}
	if result.Total != 5 {
		t.Fatalf("total = %d, want 5", result.Total)
	}
}

func TestAbsoluteQuery(t *testing.T) {
	root := t.TempDir()
	write(t, root, "src/main.go", "")
	absolute := filepath.Join(root, "src") + string(filepath.Separator)

	got := names(suggest(t, New(root), absolute, 10))
	want := filepath.Join(root, "src", "main.go")
	if len(got) != 1 || got[0] != want {
		t.Fatalf("suggestions = %v, want %v", got, want)
	}
}

func TestCanceledContext(t *testing.T) {
	root := t.TempDir()
	write(t, root, "file.txt", "")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New(root).Suggest(ctx, "", 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("Suggest() error = %v, want context.Canceled", err)
	}
}

func TestMissingDirectoryIsEmpty(t *testing.T) {
	result, err := New(t.TempDir()).Suggest(context.Background(), "missing/", 10)
	if err != nil {
		t.Fatalf("Suggest() error = %v", err)
	}
	if len(result.Suggestions) != 0 || result.Total != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestCacheRefreshesAfterChange(t *testing.T) {
	root := t.TempDir()
	write(t, root, "first.txt", "")
	completer := New(root)
	if got := names(suggest(t, completer, "", 10)); len(got) != 1 {
		t.Fatalf("initial suggestions = %v", got)
	}

	write(t, root, "second.txt", "")
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(root, future, future); err != nil {
		t.Fatalf("touch root: %v", err)
	}
	if got := names(suggest(t, completer, "", 10)); len(got) != 2 {
		t.Fatalf("refreshed suggestions = %v", got)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
