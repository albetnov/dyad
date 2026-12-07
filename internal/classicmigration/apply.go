package classicmigration

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path"
	"strings"

	"github.com/google/uuid"
)

// ApplyResult summarizes which project workspaces were created or already
// matched this source snapshot.
type ApplyResult struct {
	AppliedProjects        []string `json:"applied_projects,omitempty"`
	AlreadyAppliedProjects []string `json:"already_applied_projects,omitempty"`
}

// Apply writes a ready plan without replacing existing files. Files are
// atomically linked into place after their streamed contents match the report.
func Apply(ctx context.Context, plan Plan) (ApplyResult, error) {
	if !plan.Report.Ready || !plan.Report.Complete || len(plan.projects) == 0 || plan.source == nil {
		return ApplyResult{}, ErrPlanNotReady
	}
	result := ApplyResult{}
	for _, project := range plan.projects {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if !projectReportComplete(project.Report) {
			return result, ErrPlanNotReady
		}
		alreadyApplied, conflicts := inspectDestination(project.Root, project.Report)
		if len(conflicts) > 0 {
			return result, fmt.Errorf("apply Classic migration for %s: %s", project.Report.LegacyProjectID, conflicts[0])
		}
		if alreadyApplied {
			result.AlreadyAppliedProjects = append(result.AlreadyAppliedProjects, project.Report.LegacyProjectID)
			continue
		}
		root, err := os.OpenRoot(project.Root)
		if err != nil {
			return result, fmt.Errorf("open migration destination for %s: %w", project.Report.LegacyProjectID, err)
		}
		if err := ensureDirectories(root, ".dyad", 0o755); err != nil {
			_ = root.Close()
			return result, fmt.Errorf("prepare migration workspace for %s: %w", project.Report.LegacyProjectID, err)
		}
		projectFiles := evidenceByPath(project.Report.Files)
		for _, file := range project.DocumentFiles {
			if err := ctx.Err(); err != nil {
				_ = root.Close()
				return result, err
			}
			target := path.Join(".dyad", file.Path)
			evidence, ok := projectFiles[target]
			if !ok {
				_ = root.Close()
				return result, fmt.Errorf("migration plan is missing evidence for %s", target)
			}
			mode := os.FileMode(0o644)
			if isPrivateMigrationPath(target) {
				mode = 0o600
			}
			if err := writePlannedFile(root, target, evidence, mode, func(writer io.Writer) error {
				_, err := writer.Write(file.Content)
				return err
			}); err != nil {
				_ = root.Close()
				return result, fmt.Errorf("write Classic migration file %s: %w", target, err)
			}
		}
		for _, attachment := range project.AttachmentFiles {
			if err := ctx.Err(); err != nil {
				_ = root.Close()
				return result, err
			}
			evidence, ok := projectFiles[attachment.Path]
			if !ok {
				_ = root.Close()
				return result, fmt.Errorf("migration plan is missing evidence for attachment %s", attachment.LegacyID)
			}
			if err := writePlannedFile(root, attachment.Path, evidence, 0o600, func(writer io.Writer) error {
				return plan.source.CopyAttachment(ctx, attachment.SourceID, writer)
			}); err != nil {
				_ = root.Close()
				return result, fmt.Errorf("archive Classic attachment %s: source payload changed or became unreadable since the dry run", attachment.LegacyID)
			}
		}
		localEvidence, ok := projectFiles[project.LocalManifestPath]
		if !ok {
			_ = root.Close()
			return result, fmt.Errorf("migration plan is missing local manifest evidence")
		}
		if err := writePlannedFile(root, project.LocalManifestPath, localEvidence, 0o600, func(writer io.Writer) error {
			_, err := writer.Write(project.LocalManifest)
			return err
		}); err != nil {
			_ = root.Close()
			return result, fmt.Errorf("write local Classic migration manifest: %w", err)
		}
		reportEvidence := FileEvidence{Path: project.ReportPath, Size: int64(len(project.ReportBytes)), SHA256: hashBytes(project.ReportBytes)}
		if err := writePlannedFile(root, project.ReportPath, reportEvidence, 0o644, func(writer io.Writer) error {
			_, err := writer.Write(project.ReportBytes)
			return err
		}); err != nil {
			_ = root.Close()
			return result, fmt.Errorf("write Classic migration report: %w", err)
		}
		if err := root.Close(); err != nil {
			return result, fmt.Errorf("close migration destination for %s: %w", project.Report.LegacyProjectID, err)
		}
		result.AppliedProjects = append(result.AppliedProjects, project.Report.LegacyProjectID)
	}
	return result, nil
}

func evidenceByPath(files []FileEvidence) map[string]FileEvidence {
	result := make(map[string]FileEvidence, len(files))
	for _, file := range files {
		result[file.Path] = file
	}
	return result
}

func ensureDirectories(root *os.Root, relative string, mode os.FileMode) error {
	if !safeMigrationPath(relative) {
		return fmt.Errorf("unsafe migration directory path")
	}
	parts := strings.Split(filepathSlash(relative), "/")
	current := ""
	for _, part := range parts {
		if current == "" {
			current = part
		} else {
			current = path.Join(current, part)
		}
		info, err := root.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			dirMode := mode
			if isPrivateMigrationPath(current) {
				dirMode = 0o700
			}
			if err := root.Mkdir(current, dirMode); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			info, err = root.Lstat(current)
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("migration directory contains a symlink or non-directory")
		}
	}
	return nil
}

func writePlannedFile(root *os.Root, target string, expected FileEvidence, mode os.FileMode, write func(io.Writer) error) error {
	target = filepathSlash(target)
	if !safeMigrationPath(target) {
		return fmt.Errorf("unsafe migration output path")
	}
	directory := path.Dir(target)
	if err := ensureDirectories(root, directory, 0o755); err != nil {
		return err
	}
	if _, err := root.Lstat(target); err == nil {
		matches, matchErr := rootFileMatches(root, target, expected)
		if matchErr != nil {
			return matchErr
		}
		if matches {
			return nil
		}
		return fmt.Errorf("destination file already exists with different content")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	tempID, err := uuid.NewRandom()
	if err != nil {
		return fmt.Errorf("create migration temporary file ID: %w", err)
	}
	temp := path.Join(directory, ".dyad-migrate-"+tempID.String()+".tmp")
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("create temporary migration file: %w", err)
	}
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = root.Remove(temp)
		}
	}()
	tracker := &writeTracker{writer: file, hash: sha256.New()}
	if err := write(tracker); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync temporary migration file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary migration file: %w", err)
	}
	if tracker.size != expected.Size || tracker.digest() != expected.SHA256 {
		return fmt.Errorf("written content does not match the migration report")
	}
	if err := root.Link(temp, target); err != nil {
		if matches, matchErr := rootFileMatches(root, target, expected); matchErr == nil && matches {
			return nil
		}
		return fmt.Errorf("install migration file without overwriting: %w", err)
	}
	if err := root.Remove(temp); err != nil {
		return fmt.Errorf("remove temporary migration file: %w", err)
	}
	removeTemp = false
	return nil
}

type writeTracker struct {
	writer io.Writer
	hash   hash.Hash
	size   int64
}

func (w *writeTracker) Write(data []byte) (int, error) {
	written, err := w.writer.Write(data)
	if written > 0 {
		_, _ = w.hash.Write(data[:written])
		w.size += int64(written)
	}
	return written, err
}

func (w *writeTracker) digest() string { return fmt.Sprintf("%x", w.hash.Sum(nil)) }

func rootFileMatches(root *os.Root, name string, expected FileEvidence) (bool, error) {
	info, err := root.Lstat(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, fmt.Errorf("migration output path is not a regular file")
	}
	file, err := root.Open(name)
	if err != nil {
		return false, err
	}
	h := sha256.New()
	size, copyErr := io.Copy(h, file)
	closeErr := file.Close()
	if copyErr != nil {
		return false, copyErr
	}
	if closeErr != nil {
		return false, closeErr
	}
	return size == expected.Size && fmt.Sprintf("%x", h.Sum(nil)) == expected.SHA256, nil
}

func safeMigrationPath(value string) bool {
	return value != "" && value != "." && !path.IsAbs(value) && path.Clean(value) == value && value != ".." && !strings.HasPrefix(value, "../") && !strings.Contains(value, "\\")
}

func filepathSlash(value string) string { return strings.ReplaceAll(value, "\\", "/") }

func isPrivateMigrationPath(value string) bool {
	clean := filepathSlash(value)
	return clean == ".dyad/local" || strings.HasPrefix(clean, ".dyad/local/")
}
