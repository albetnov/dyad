package setup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestGeneratedInstructionsMatchV2Catalog(t *testing.T) {
	h := newHarness(t, Config{})
	if _, err := h.service.AddInstructions(context.Background()); err != nil {
		t.Fatal(err)
	}
	generated, err := os.ReadFile(filepath.Join(h.root, instructionsName))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := os.ReadFile(filepath.Join("..", "mcp", "testdata", "v2_tool_catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(catalog, &entries); err != nil {
		t.Fatal(err)
	}
	names := make(map[string]bool)
	for _, entry := range entries {
		names[entry.Name] = true
	}
	refs := regexp.MustCompile("`([a-z][a-z0-9_]*)`").FindAllStringSubmatch(string(generated), -1)
	if len(refs) == 0 {
		t.Fatal("generated instructions contain no tool references")
	}
	for _, ref := range refs {
		if !names[ref[1]] {
			t.Errorf("instruction references unavailable v2 tool %q", ref[1])
		}
	}
	for _, required := range []string{"`start_task`", "`record_decision`", "`complete_task`", "request_id", "acceptance criterion"} {
		if !strings.Contains(string(generated), required) {
			t.Errorf("missing workflow guidance %q", required)
		}
	}
}
