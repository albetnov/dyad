package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRunSyncAutoExports(t *testing.T) {
	projectRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(projectRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create repository marker: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Chdir(projectRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runApp(t, application, &out, &errOut, "register", "--name", "sync-e2e")

	syncOutput := runApp(t, application, &out, &errOut, "sync")
	if !bytes.HasPrefix([]byte(syncOutput), []byte("Sync enabled for PROJ-1")) {
		t.Fatalf("sync stdout = %q", syncOutput)
	}
	mirror := filepath.Join(projectRoot, ".dyad", "ledger")
	manifest := filepath.Join(mirror, "dyad-ledger.json")
	if _, err := os.Stat(manifest); err != nil {
		t.Fatalf("manifest missing: %v; sync stdout=%q; stderr=%q", err, syncOutput, errOut.String())
	}

	runApp(t, application, &out, &errOut, "task", "add", "Auto synced")
	taskFile := filepath.Join(mirror, "tasks", "TSK-1.json")
	content, err := os.ReadFile(taskFile)
	if err != nil {
		t.Fatalf("read task file: %v", err)
	}
	if !bytes.Contains(content, []byte(`"title": "Auto synced"`)) {
		t.Fatalf("task file = %s", content)
	}

	runApp(t, application, &out, &errOut, "project", "describe", "new cover")
	manifestContent, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if !bytes.Contains(manifestContent, []byte("new cover")) {
		t.Fatalf("manifest = %s", manifestContent)
	}

	runApp(t, application, &out, &errOut, "sync", "--off")
	runApp(t, application, &out, &errOut, "task", "add", "After off")
	if _, err := os.Stat(filepath.Join(mirror, "tasks", "TSK-2.json")); !os.IsNotExist(err) {
		t.Fatalf("TSK-2.json exists after --off: %v", err)
	}

	runApp(t, application, &out, &errOut, "sync")
	if _, err := os.Stat(filepath.Join(mirror, "tasks", "TSK-2.json")); err != nil {
		t.Fatalf("TSK-2.json missing after re-enable: %v", err)
	}
}
