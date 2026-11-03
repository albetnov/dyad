package ledgersync

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/project"
)

type fakeSettings struct {
	values map[core.ProjectID]Settings
	gets   int
	upsets int
	dels   int
	err    error
}

func (f *fakeSettings) Get(_ context.Context, projectID core.ProjectID) (Settings, error) {
	f.gets++
	if f.err != nil {
		return Settings{}, f.err
	}
	value, ok := f.values[projectID]
	if !ok {
		return Settings{}, core.ErrNotFound
	}
	return value, nil
}

func (f *fakeSettings) Upsert(_ context.Context, settings Settings) error {
	f.upsets++
	if f.err != nil {
		return f.err
	}
	if f.values == nil {
		f.values = make(map[core.ProjectID]Settings)
	}
	f.values[settings.ProjectID] = settings
	return nil
}

func (f *fakeSettings) Delete(_ context.Context, projectID core.ProjectID) error {
	f.dels++
	if f.err != nil {
		return f.err
	}
	delete(f.values, projectID)
	return nil
}

type fakeProjects struct {
	project project.Project
	err     error
}

func (f fakeProjects) Get(context.Context, core.ProjectID) (project.Project, error) {
	return f.project, f.err
}

type fakeExporter struct {
	inputs []export.ExportInput
	result export.ExportResult
	err    error
}

func (f *fakeExporter) Export(_ context.Context, input export.ExportInput) (export.ExportResult, error) {
	f.inputs = append(f.inputs, input)
	if f.err != nil {
		return export.ExportResult{}, f.err
	}
	return f.result, nil
}

func syncFixture() (*fakeSettings, fakeProjects, *fakeExporter, *Service) {
	settings := &fakeSettings{}
	projects := fakeProjects{project: project.Project{ID: 1, Name: "Alpha", RootPath: "/repo"}}
	exporter := &fakeExporter{
		result: export.ExportResult{Project: projects.project, Counts: export.Counts{Tasks: 2}},
	}
	return settings, projects, exporter, NewService(settings, projects, exporter)
}

func TestEnableUsesDefaultMirrorPath(t *testing.T) {
	settings, _, exporter, service := syncFixture()

	result, err := service.Enable(context.Background(), EnableInput{ProjectID: 1})
	if err != nil {
		t.Fatalf("Enable() error = %v", err)
	}
	wantPath := filepath.Join("/repo", ".dyad", "ledger")
	if result.Settings.MirrorPath != wantPath {
		t.Fatalf("settings = %+v", result.Settings)
	}
	if len(exporter.inputs) != 1 || exporter.inputs[0].Path != wantPath ||
		!exporter.inputs[0].Raw || exporter.inputs[0].ProjectID != 1 {
		t.Fatalf("export inputs = %+v", exporter.inputs)
	}
	if settings.upsets != 1 || settings.values[1].MirrorPath != wantPath {
		t.Fatalf("settings = %+v", settings)
	}
}

func TestEnableHonorsExplicitPath(t *testing.T) {
	_, _, exporter, service := syncFixture()
	path := filepath.Join(t.TempDir(), "mirror")

	result, err := service.Enable(context.Background(), EnableInput{ProjectID: 1, Path: path})
	if err != nil {
		t.Fatalf("Enable() error = %v", err)
	}
	if result.Settings.MirrorPath != path || exporter.inputs[0].Path != path {
		t.Fatalf("settings = %+v, input = %+v", result.Settings, exporter.inputs[0])
	}
}

func TestEnableDoesNotSaveSettingsOnExportFailure(t *testing.T) {
	settings, _, exporter, service := syncFixture()
	exporter.err = errors.New("export failed")

	if _, err := service.Enable(context.Background(), EnableInput{ProjectID: 1}); err == nil {
		t.Fatal("Enable() error = nil")
	}
	if settings.upsets != 0 {
		t.Fatalf("settings upserts = %d", settings.upsets)
	}
}

func TestSyncProjectNoopWithoutSettings(t *testing.T) {
	settings, _, exporter, service := syncFixture()
	if err := service.SyncProject(context.Background(), 1); err != nil {
		t.Fatalf("SyncProject() error = %v", err)
	}
	if len(exporter.inputs) != 0 || settings.gets != 1 {
		t.Fatalf("exporter = %+v, gets = %d", exporter.inputs, settings.gets)
	}
}

func TestSyncProjectExportsWhenEnabled(t *testing.T) {
	settings, _, exporter, service := syncFixture()
	settings.values = map[core.ProjectID]Settings{
		1: {ProjectID: 1, MirrorPath: "/repo/mirror"},
	}

	if err := service.SyncProject(context.Background(), 1); err != nil {
		t.Fatalf("SyncProject() error = %v", err)
	}
	if len(exporter.inputs) != 1 || exporter.inputs[0].Path != "/repo/mirror" || !exporter.inputs[0].Raw {
		t.Fatalf("export inputs = %+v", exporter.inputs)
	}
}

func TestDisableDeletesSettingsIdempotently(t *testing.T) {
	settings, _, _, service := syncFixture()
	settings.values = map[core.ProjectID]Settings{1: {ProjectID: 1}}

	if err := service.Disable(context.Background(), 1); err != nil {
		t.Fatalf("Disable() error = %v", err)
	}
	if err := service.Disable(context.Background(), 1); err != nil {
		t.Fatalf("second Disable() error = %v", err)
	}
	if _, ok := settings.values[1]; ok || settings.dels != 2 {
		t.Fatalf("settings = %+v, deletes = %d", settings.values, settings.dels)
	}
}
