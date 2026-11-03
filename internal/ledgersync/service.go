// Package ledgersync keeps a project's raw ledger directory synchronized.
package ledgersync

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/project"
)

// Exporter writes the project's raw ledger directory.
type Exporter interface {
	Export(ctx context.Context, input export.ExportInput) (export.ExportResult, error)
}

// ProjectLookup resolves the project whose ledger is synchronized.
type ProjectLookup interface {
	Get(ctx context.Context, id core.ProjectID) (project.Project, error)
}

// Service enables, disables, and runs raw-ledger synchronization.
type Service struct {
	settings SettingsRepository
	projects ProjectLookup
	exporter Exporter
}

// NewService constructs a ledger synchronization service.
func NewService(settings SettingsRepository, projects ProjectLookup, exporter Exporter) *Service {
	return &Service{settings: settings, projects: projects, exporter: exporter}
}

// EnableInput selects where a project's raw ledger mirror lives.
type EnableInput struct {
	ProjectID core.ProjectID
	// Path is an absolute or working-directory-relative mirror directory. An
	// empty path uses .dyad/ledger under the project root.
	Path string
}

// EnableResult reports the first synchronized export.
type EnableResult struct {
	Project  project.Project
	Settings Settings
	Result   export.ExportResult
}

// Enable writes the initial mirror and records the project's sync settings.
// A failed initial export leaves the settings untouched.
func (s *Service) Enable(ctx context.Context, input EnableInput) (EnableResult, error) {
	if !input.ProjectID.Valid() {
		return EnableResult{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}

	found, err := s.projects.Get(ctx, input.ProjectID)
	if err != nil {
		return EnableResult{}, fmt.Errorf("load project %s: %w", input.ProjectID, err)
	}

	mirrorPath := strings.TrimSpace(input.Path)
	if mirrorPath == "" {
		mirrorPath = filepath.Join(found.RootPath, ".dyad", "ledger")
	} else {
		mirrorPath, err = filepath.Abs(mirrorPath)
		if err != nil {
			return EnableResult{}, fmt.Errorf("resolve mirror path: %w", err)
		}
	}
	mirrorPath = filepath.Clean(mirrorPath)
	if mirrorPath == "." {
		return EnableResult{}, fmt.Errorf("%w: mirror path is required", core.ErrInvalidInput)
	}

	settings := Settings{ProjectID: found.ID, MirrorPath: mirrorPath}
	result, err := s.sync(ctx, settings)
	if err != nil {
		return EnableResult{}, err
	}
	if err := s.settings.Upsert(ctx, settings); err != nil {
		return EnableResult{}, fmt.Errorf("save sync settings: %w", err)
	}
	return EnableResult{
		Project:  found,
		Settings: settings,
		Result:   result,
	}, nil
}

// Disable stops automatic synchronization and leaves the mirror untouched. It
// is idempotent.
func (s *Service) Disable(ctx context.Context, projectID core.ProjectID) error {
	if !projectID.Valid() {
		return fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if err := s.settings.Delete(ctx, projectID); err != nil {
		return fmt.Errorf("delete sync settings: %w", err)
	}
	return nil
}

// SyncProject exports the project's mirror when synchronization is enabled. A
// project without settings is not an error.
func (s *Service) SyncProject(ctx context.Context, projectID core.ProjectID) error {
	if !projectID.Valid() {
		return fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}

	settings, err := s.settings.Get(ctx, projectID)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load sync settings: %w", err)
	}
	_, err = s.sync(ctx, settings)
	return err
}

func (s *Service) sync(ctx context.Context, settings Settings) (export.ExportResult, error) {
	result, err := s.exporter.Export(ctx, export.ExportInput{
		ProjectID: settings.ProjectID,
		Path:      settings.MirrorPath,
		Raw:       true,
	})
	if err != nil {
		return export.ExportResult{}, fmt.Errorf("export raw ledger: %w", err)
	}
	return result, nil
}
