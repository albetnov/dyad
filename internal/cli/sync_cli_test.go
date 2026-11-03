package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/ledgersync"
	"github.com/albetnov/dyad/internal/project"
)

func TestSyncEnableCommand(t *testing.T) {
	var got ledgersync.EnableInput
	deps := Deps{
		Sync: SyncDeps{
			Enable: func(_ context.Context, input ledgersync.EnableInput) (ledgersync.EnableResult, error) {
				got = input
				return ledgersync.EnableResult{
					Project: project.Project{ID: 1, Name: "dyad"},
					Settings: ledgersync.Settings{
						MirrorPath: "/repo/.dyad/ledger",
					},
					Result: export.ExportResult{Counts: export.Counts{Tasks: 2}},
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "sync")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Path != "" {
		t.Fatalf("EnableInput = %+v", got)
	}
	if !strings.Contains(out, "Sync enabled for PROJ-1 (dyad) at /repo/.dyad/ledger") ||
		!strings.Contains(out, "2 task(s)") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestSyncEnableHonorsPath(t *testing.T) {
	var got ledgersync.EnableInput
	deps := Deps{
		Sync: SyncDeps{
			Enable: func(_ context.Context, input ledgersync.EnableInput) (ledgersync.EnableResult, error) {
				got = input
				return ledgersync.EnableResult{
					Project:  project.Project{ID: 1, Name: "dyad"},
					Settings: ledgersync.Settings{MirrorPath: input.Path},
					Result:   export.ExportResult{},
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "sync", "mirror")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Path != "mirror" {
		t.Fatalf("EnableInput = %+v", got)
	}
	if !strings.Contains(out, "0 release(s)") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestSyncEnableJSON(t *testing.T) {
	deps := Deps{
		Sync: SyncDeps{
			Enable: func(_ context.Context, input ledgersync.EnableInput) (ledgersync.EnableResult, error) {
				return ledgersync.EnableResult{
					Project:  project.Project{ID: 2, Name: "ledger"},
					Settings: ledgersync.Settings{MirrorPath: input.Path},
					Result:   export.ExportResult{Counts: export.Counts{Tasks: 1}},
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "sync", "mirror", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	var result syncEnableOutput
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if result.ProjectID != "PROJ-2" || !result.Enabled || result.Path != "mirror" ||
		result.Counts.Tasks != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func TestSyncDisableCommand(t *testing.T) {
	deps := Deps{
		Sync: SyncDeps{
			Disable: func(context.Context) (project.Project, error) {
				return project.Project{ID: 1, Name: "dyad"}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "sync", "--off")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !strings.Contains(out, "Sync disabled for PROJ-1 (dyad).") {
		t.Fatalf("stdout = %q", out)
	}

	out, _, err = execute(t, deps, "sync", "--off", "--json")
	if err != nil {
		t.Fatalf("Execute() JSON error = %v", err)
	}
	var result syncDisableOutput
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if result.ProjectID != "PROJ-1" || result.ProjectName != "dyad" || result.Enabled {
		t.Fatalf("result = %+v", result)
	}
}

func TestSyncOffRejectsPath(t *testing.T) {
	_, _, err := execute(t, Deps{}, "sync", "--off", "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), "--off") {
		t.Fatalf("error = %v", err)
	}
}
