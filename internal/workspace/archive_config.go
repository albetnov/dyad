package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/albetnov/dyad/internal/document"
	"github.com/pelletier/go-toml/v2"
)

// ArchiveConfig is the effective archive compaction configuration: whether
// dyad doctor may suggest sealing, and the candidate-count threshold for
// that suggestion. There is deliberately no auto-compaction setting
// (DEC-132): sealing always requires an explicit confirmed command.
type ArchiveConfig struct {
	Suggest       bool
	MinCandidates int
}

// DefaultArchiveConfig returns the built-in archive configuration.
func DefaultArchiveConfig() ArchiveConfig {
	return ArchiveConfig{Suggest: true, MinCandidates: 500}
}

// ArchivePreferences carries per-user archive overrides (from the user XDG
// config) into a workspace Service. Nil fields do not override.
type ArchivePreferences struct {
	Suggest       *bool
	MinCandidates *int
}

// SetArchivePreferences records per-user archive preferences on the service.
// They override tracked workspace config for the doctor suggestion only.
func (s *Service) SetArchivePreferences(prefs ArchivePreferences) {
	s.archivePrefs = prefs
}

type workspaceArchiveSection struct {
	Suggest       *bool `toml:"suggest"`
	MinCandidates *int  `toml:"min_candidates"`
	Auto          *bool `toml:"auto"`
}

// loadWorkspaceConfig parses .dyad/config.toml if present. A missing file
// yields defaults with no diagnostics. Malformed TOML or an unsupported
// schema_version is an error diagnostic; an [archive] auto key or unknown
// archive keys are warnings (notably: auto never has an effect).
func loadWorkspaceConfig(root string) (ArchiveConfig, []document.Diagnostic) {
	cfg := DefaultArchiveConfig()
	rel := ".dyad/config.toml"
	raw, err := os.ReadFile(filepath.Join(root, ".dyad", "config.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, []document.Diagnostic{archiveDiag("config_invalid", rel, "workspace config cannot be read: "+err.Error(), "Make .dyad/config.toml readable or remove it; defaults apply without it.")}
	}
	// Generic walk for unknown-key detection alongside the typed decode.
	var generic map[string]any
	if err := toml.Unmarshal(raw, &generic); err != nil {
		return cfg, []document.Diagnostic{archiveDiag("config_invalid", rel, "workspace config is not valid TOML: "+err.Error(), "Fix .dyad/config.toml syntax; defaults are used meanwhile.")}
	}
	var diagnostics []document.Diagnostic
	warn := func(field, message string) {
		diagnostics = append(diagnostics, document.Diagnostic{
			Code: "unknown_field", Severity: document.SeverityWarning, Path: rel, Field: field,
			Message:     message,
			Remediation: "Remove the key, or keep it knowing it has no effect.",
		})
	}
	for key := range generic {
		if key != "schema_version" && key != "archive" {
			warn(key, fmt.Sprintf("unknown workspace config key %q is ignored", key))
		}
	}
	if version, ok := generic["schema_version"]; ok {
		versionInt, isInt := tomlInt(version)
		if !isInt || versionInt != 1 {
			diagnostics = append(diagnostics, archiveDiag("config_invalid", rel, "workspace config schema_version must be 1", "Set schema_version = 1 in .dyad/config.toml."))
			return cfg, diagnostics
		}
	}
	archiveRaw, ok := generic["archive"].(map[string]any)
	if !ok {
		if _, present := generic["archive"]; present {
			diagnostics = append(diagnostics, archiveDiag("config_invalid", rel, "workspace config [archive] must be a table", "Make [archive] a TOML table in .dyad/config.toml."))
		}
		return cfg, diagnostics
	}
	for key := range archiveRaw {
		switch key {
		case "suggest", "min_candidates":
		case "auto":
			warn("archive.auto", "archive auto-compaction does not exist: sealing always requires an explicit confirmed `dyad task archive` run")
		default:
			warn("archive."+key, fmt.Sprintf("unknown archive config key %q is ignored", key))
		}
	}
	var typed struct {
		Archive *workspaceArchiveSection `toml:"archive"`
	}
	if err := toml.Unmarshal(raw, &typed); err == nil && typed.Archive != nil {
		if typed.Archive.Suggest != nil {
			cfg.Suggest = *typed.Archive.Suggest
		}
		if typed.Archive.MinCandidates != nil && *typed.Archive.MinCandidates >= 0 {
			cfg.MinCandidates = *typed.Archive.MinCandidates
		}
	}
	if _, bad := archiveRaw["min_candidates"]; bad {
		if v, isInt := tomlInt(archiveRaw["min_candidates"]); !isInt || v < 0 {
			diagnostics = append(diagnostics, archiveDiag("config_invalid", rel, "archive min_candidates must be a non-negative integer", "Set a non-negative integer or remove min_candidates; the default applies."))
			cfg.MinCandidates = DefaultArchiveConfig().MinCandidates
		}
	}
	return cfg, diagnostics
}

func tomlInt(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		if v == float64(int64(v)) {
			return int64(v), true
		}
	}
	return 0, false
}

// EffectiveArchiveConfig resolves the archive configuration for the
// workspace at start: built-in defaults < tracked workspace config <
// per-user preferences < DYAD_ARCHIVE_SUGGEST environment override. It also
// returns the workspace root and any config diagnostics.
func (s *Service) EffectiveArchiveConfig(ctx context.Context, start string) (ArchiveConfig, string, []document.Diagnostic, error) {
	root, err := s.git.TopLevel(ctx, start)
	if err != nil {
		return DefaultArchiveConfig(), "", nil, fmt.Errorf("discover Git repository: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return DefaultArchiveConfig(), "", nil, fmt.Errorf("resolve repository root: %w", err)
	}
	cfg, diagnostics := loadWorkspaceConfig(root)
	if s.archivePrefs.Suggest != nil {
		cfg.Suggest = *s.archivePrefs.Suggest
	}
	if s.archivePrefs.MinCandidates != nil && *s.archivePrefs.MinCandidates >= 0 {
		cfg.MinCandidates = *s.archivePrefs.MinCandidates
	}
	if env := strings.TrimSpace(os.Getenv("DYAD_ARCHIVE_SUGGEST")); env != "" {
		if parsed, parseErr := strconv.ParseBool(env); parseErr == nil {
			cfg.Suggest = parsed
		} else if env == "0" || strings.EqualFold(env, "no") || strings.EqualFold(env, "off") {
			cfg.Suggest = false
		} else if env == "1" || strings.EqualFold(env, "yes") || strings.EqualFold(env, "on") {
			cfg.Suggest = true
		}
	}
	return cfg, root, diagnostics, nil
}

// ArchiveCandidates counts hot terminal (done/cancelled) tasks that are
// eligible for sealing, with their total byte size, for dyad doctor.
func (s *Service) ArchiveCandidates(ctx context.Context, start string) (int, int64, error) {
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return 0, 0, err
	}
	count := 0
	var total int64
	validByPath := make(map[string]SourceFile, len(snapshot.Files))
	for _, file := range snapshot.Files {
		validByPath[file.Path] = file
	}
	for _, doc := range snapshot.Documents {
		if doc.Kind != document.KindTask {
			continue
		}
		status, _ := doc.Fields["status"].(string)
		if status != "done" && status != "cancelled" {
			continue
		}
		file, ok := validByPath[doc.Path]
		if !ok || !file.Valid {
			continue
		}
		count++
		total += file.Size
	}
	return count, total, nil
}
