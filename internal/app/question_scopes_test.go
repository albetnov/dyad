package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTaskBundleMatchesQuestionScopes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var out, errOut bytes.Buffer
	app, err := New(&out, &errOut)
	if err != nil {
		t.Fatal(err)
	}
	runApp(t, app, &out, &errOut, "register")
	runApp(t, app, &out, &errOut, "task", "add", "Change store", "--path-scope", "internal/store/*.go")
	runApp(t, app, &out, &errOut, "question", "add", "--question", "Store question", "--path-scope", "internal/*/db.go")
	runApp(t, app, &out, &errOut, "question", "add", "--question", "Docs question", "--path-scope", "docs/**")
	runApp(t, app, &out, &errOut, "question", "add", "--question", "Global question")
	data := runApp(t, app, &out, &errOut, "task", "bundle", "TSK-1", "--json")
	var got struct {
		Questions []questionJSON `json:"questions"`
	}
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, q := range got.Questions {
		seen[q.Question] = true
	}
	if !seen["Store question"] || !seen["Global question"] || seen["Docs question"] {
		t.Fatalf("bundle questions = %+v", got.Questions)
	}
}
