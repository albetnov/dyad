package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/project"
)

func TestExportCommand(t *testing.T) {
	var got export.ExportInput
	deps := Deps{
		Portability: PortabilityDeps{
			Export: func(_ context.Context, input export.ExportInput) (export.ExportResult, error) {
				got = input
				return export.ExportResult{
					Project: project.Project{ID: 1, Name: "dyad"},
					Path:    input.Path,
					Counts:  export.Counts{Releases: 1, Decisions: 2, Tasks: 3, Questions: 4, Attachments: 5},
				}, nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "export", "--output", "/tmp/snapshot.dyadpack")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	if got.Path != "/tmp/snapshot.dyadpack" || got.JSON || got.Raw || got.Writer == nil {
		t.Fatalf("ExportInput = %+v", got)
	}
	if !strings.Contains(out, "Exported PROJ-1 (dyad) to /tmp/snapshot.dyadpack") ||
		!strings.Contains(out, "3 task(s)") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestExportCommandJSONResult(t *testing.T) {
	deps := Deps{
		Portability: PortabilityDeps{
			Export: func(_ context.Context, input export.ExportInput) (export.ExportResult, error) {
				return export.ExportResult{
					Project: project.Project{ID: 2, Name: "ledger"},
					Path:    input.Path,
					Counts:  export.Counts{Tasks: 1},
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "export", "graph.json", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	var result exportResultOutput
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if result.ProjectID != "PROJ-2" || result.Format != "json" || result.Path != "graph.json" || result.Counts.Tasks != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func TestExportCommandRejectsPathAndOutput(t *testing.T) {
	_, _, err := execute(t, Deps{}, "export", "graph.json", "--output", "other.dyadpack")
	if err == nil || !strings.Contains(err.Error(), "either PATH or --output") {
		t.Fatalf("error = %v", err)
	}
}

func TestExportCommandRawResult(t *testing.T) {
	var got export.ExportInput
	deps := Deps{
		Portability: PortabilityDeps{
			Export: func(_ context.Context, input export.ExportInput) (export.ExportResult, error) {
				got = input
				return export.ExportResult{
					Project: project.Project{ID: 3, Name: "mirror"},
					Path:    input.Path,
					Counts:  export.Counts{Tasks: 2, Attachments: 1},
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "export", "--raw", "/tmp/ledger")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !got.Raw || got.JSON || got.Path != "/tmp/ledger" {
		t.Fatalf("ExportInput = %+v", got)
	}
	if !strings.Contains(out, "Raw exported PROJ-3 (mirror) to /tmp/ledger") ||
		!strings.Contains(out, "2 task(s)") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestExportCommandRawRequiresPath(t *testing.T) {
	_, _, err := execute(t, Deps{}, "export", "--raw")
	if err == nil || !strings.Contains(err.Error(), "destination directory") {
		t.Fatalf("error = %v", err)
	}
}

func TestExportCommandRawRejectsJSON(t *testing.T) {
	_, _, err := execute(t, Deps{}, "export", "--raw", "--json", "/tmp/ledger")
	if err == nil || !strings.Contains(err.Error(), "--json") {
		t.Fatalf("error = %v", err)
	}
}

func TestImportCommand(t *testing.T) {
	var got export.ImportInput
	deps := Deps{
		Portability: PortabilityDeps{
			Import: func(_ context.Context, input export.ImportInput) (export.ImportResult, error) {
				got = input
				return export.ImportResult{
					Project:     project.Project{ID: 1, Name: "dyad"},
					Strategy:    input.Strategy,
					Created:     3,
					Updated:     1,
					Skipped:     2,
					Deleted:     4,
					Attachments: 1,
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "import", "snapshot.dyadpack", "--strategy", "overwrite", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Path != "snapshot.dyadpack" || got.Strategy != export.StrategyOverwrite {
		t.Fatalf("ImportInput = %+v", got)
	}

	var result importResultOutput
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if result.ProjectID != "PROJ-1" || result.Strategy != "overwrite" || result.Created != 3 ||
		result.Updated != 1 || result.Skipped != 2 || result.Deleted != 4 || result.Attachments != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func TestImportCommandDefaultStrategy(t *testing.T) {
	var got export.Strategy
	deps := Deps{
		Portability: PortabilityDeps{
			Import: func(_ context.Context, input export.ImportInput) (export.ImportResult, error) {
				got = input.Strategy
				return export.ImportResult{
					Project:  project.Project{ID: 1, Name: "dyad"},
					Strategy: input.Strategy,
				}, nil
			},
		},
	}

	if _, _, err := execute(t, deps, "import", "snapshot.dyadpack"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got != export.StrategyUpsert {
		t.Fatalf("strategy = %q, want upsert", got)
	}
}

func TestImportCommandRejectsInvalidStrategy(t *testing.T) {
	_, _, err := execute(t, Deps{}, "import", "snapshot.dyadpack", "--strategy", "merge")
	if err == nil || !strings.Contains(err.Error(), "invalid import strategy") {
		t.Fatalf("error = %v", err)
	}
}
