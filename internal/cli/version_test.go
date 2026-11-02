package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/version"
)

func versionFixture() version.Info {
	return version.Info{
		Version: "0.2.0",
		Commit:  "17ce3e2aabbccddeeff00112233445566778899a",
		Date:    "2026-11-02T04:16:00Z",
		Go:      "go1.26.0",
	}
}

func TestVersionCommand(t *testing.T) {
	deps := Deps{Version: versionFixture()}

	out, errOut, err := execute(t, deps, "version")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	if want := "dyad 0.2.0 (commit 17ce3e2, 2026-11-02)\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}

	out, _, err = execute(t, deps, "--version")
	if err != nil {
		t.Fatalf("Execute(--version) error = %v", err)
	}
	if want := "dyad 0.2.0 (commit 17ce3e2, 2026-11-02)\n"; out != want {
		t.Fatalf("--version stdout = %q, want %q", out, want)
	}
}

func TestVersionCommandJSON(t *testing.T) {
	deps := Deps{Version: versionFixture()}

	out, _, err := execute(t, deps, "version", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	var output version.Info
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.Version != "0.2.0" || output.Commit != versionFixture().Commit ||
		output.Date != versionFixture().Date || output.Go != "go1.26.0" {
		t.Fatalf("output = %+v", output)
	}
	if !strings.Contains(out, `"version":"0.2.0"`) {
		t.Fatalf("JSON = %q", out)
	}
}
