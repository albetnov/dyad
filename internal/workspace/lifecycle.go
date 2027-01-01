package workspace

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
)

var (
	// ErrDecisionNotFound reports a missing decision document.
	ErrDecisionNotFound = errors.New("decision not found")
	// ErrDecisionTransition reports an invalid decision lifecycle change.
	ErrDecisionTransition = errors.New("decision lifecycle transition is not allowed")
	// ErrReleaseNotFound reports a missing release document.
	ErrReleaseNotFound = errors.New("release not found")
	// ErrReleaseTransition reports an invalid release lifecycle change.
	ErrReleaseTransition = errors.New("release lifecycle transition is not allowed")
)

// DecisionRecord is the resolved view of one decision document.
type DecisionRecord struct {
	ID                string   `json:"id"`
	Path              string   `json:"path"`
	Title             string   `json:"title"`
	Status            string   `json:"status"`
	Context           string   `json:"context,omitempty"`
	OptionsConsidered []string `json:"options_considered,omitempty"`
	Decision          string   `json:"decision"`
	Consequences      string   `json:"consequences,omitempty"`
	PathScopes        []string `json:"path_scopes,omitempty"`
	DecidedAt         string   `json:"decided_at,omitempty"`
	SupersededAt      string   `json:"superseded_at,omitempty"`
	SupersedesID      string   `json:"supersedes_id,omitempty"`
	SupersededByID    string   `json:"superseded_by_id,omitempty"`
	CreatedAt         string   `json:"created_at,omitempty"`
	UpdatedAt         string   `json:"updated_at,omitempty"`
}

// SupersedeDecisionInput describes a decision supersession. Accepted asserts
// explicit human agreement for the successor, recording it as accepted when it
// is still proposed.
type SupersedeDecisionInput struct {
	Accepted bool
}

// SupersedeResult is the outcome of replacing one decision with another.
type SupersedeResult struct {
	Previous  DecisionRecord `json:"previous"`
	Successor DecisionRecord `json:"successor"`
}

// ReleaseRecord is the resolved view of one release document.
type ReleaseRecord struct {
	ID           string   `json:"id"`
	Path         string   `json:"path"`
	Name         string   `json:"name"`
	VersionTag   string   `json:"version_tag"`
	Status       string   `json:"status"`
	TaskIDs      []string `json:"task_ids"`
	QuestionIDs  []string `json:"question_ids"`
	Forced       bool     `json:"forced"`
	CutAt        string   `json:"cut_at,omitempty"`
	GitCommit    string   `json:"git_commit,omitempty"`
	GitTag       string   `json:"git_tag,omitempty"`
	GitRemoteURL string   `json:"git_remote_url,omitempty"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

// CutReleaseInput carries the Git metadata recorded when a release is cut.
type CutReleaseInput struct {
	GitCommit    string
	GitTag       string
	GitRemoteURL string
}

// GetDecision returns one decision by canonical UUIDv7 identity.
func (s *Service) GetDecision(ctx context.Context, start, id string) (DecisionRecord, error) {
	if err := checkCanonicalID(id, "decision_id"); err != nil {
		return DecisionRecord{}, err
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return DecisionRecord{}, err
	}
	doc, err := findDocument(snapshot, document.KindDecision, id, ErrDecisionNotFound)
	if err != nil {
		return DecisionRecord{}, err
	}
	return decisionRecordFromDocument(doc), nil
}

// AcceptDecision marks a proposed decision accepted and records decided_at.
func (s *Service) AcceptDecision(ctx context.Context, start, id string) (DecisionRecord, error) {
	return s.decide(ctx, start, id, "accepted")
}

// RejectDecision marks a proposed decision rejected and records decided_at.
func (s *Service) RejectDecision(ctx context.Context, start, id string) (DecisionRecord, error) {
	return s.decide(ctx, start, id, "rejected")
}

func (s *Service) decide(ctx context.Context, start, id, target string) (DecisionRecord, error) {
	if err := checkCanonicalID(id, "decision_id"); err != nil {
		return DecisionRecord{}, err
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return DecisionRecord{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return DecisionRecord{}, err
	}
	doc, err := findDocument(snapshot, document.KindDecision, id, ErrDecisionNotFound)
	if err != nil {
		return DecisionRecord{}, err
	}
	status := fieldString(doc, "status")
	if status != "proposed" {
		return DecisionRecord{}, fmt.Errorf("%w: decision %s is %s", ErrDecisionTransition, id, status)
	}
	root := snapshot.Report.Root
	raw, digest, err := readManagedFile(ctx, root, doc.Path, "decisions")
	if err != nil {
		return DecisionRecord{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	updated := raw
	for _, update := range []struct{ field, value string }{
		{"status", strconv.Quote(target)},
		{"decided_at", strconv.Quote(now)},
		{"updated_at", strconv.Quote(now)},
	} {
		updated, err = setOrInsertScalar(updated, doc.Path, update.field, update.value)
		if err != nil {
			return DecisionRecord{}, err
		}
	}
	if _, diagnostics := document.ParseMarkdown(doc.Path, updated); hasErrors(diagnostics) {
		return DecisionRecord{}, fmt.Errorf("updated decision is invalid: %s", diagnostics[0].Message)
	}
	if _, err := writeManagedFile(ctx, root, doc.Path, digest, updated, "decisions"); err != nil {
		return DecisionRecord{}, err
	}
	parsed, _ := document.ParseMarkdown(doc.Path, updated)
	return decisionRecordFromDocument(parsed), nil
}

// SupersedeDecision replaces an active decision with its successor, preserving
// reciprocal links and event timestamps. A successor that replaces an accepted
// decision must itself be accepted; Accepted records that explicit agreement.
func (s *Service) SupersedeDecision(ctx context.Context, start, id, successorID string, input SupersedeDecisionInput) (SupersedeResult, error) {
	if err := checkCanonicalID(id, "decision_id"); err != nil {
		return SupersedeResult{}, err
	}
	if err := checkCanonicalID(successorID, "successor_id"); err != nil {
		return SupersedeResult{}, err
	}
	if id == successorID {
		return SupersedeResult{}, fmt.Errorf("%w: a decision cannot supersede itself", ErrDecisionTransition)
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return SupersedeResult{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return SupersedeResult{}, err
	}
	previousDoc, err := findDocument(snapshot, document.KindDecision, id, ErrDecisionNotFound)
	if err != nil {
		return SupersedeResult{}, err
	}
	successorDoc, err := findDocument(snapshot, document.KindDecision, successorID, ErrDecisionNotFound)
	if err != nil {
		return SupersedeResult{}, err
	}
	previousStatus := fieldString(previousDoc, "status")
	if previousStatus != "proposed" && previousStatus != "accepted" {
		return SupersedeResult{}, fmt.Errorf("%w: decision %s is %s", ErrDecisionTransition, id, previousStatus)
	}
	successorStatus := fieldString(successorDoc, "status")
	if successorStatus != "proposed" && successorStatus != "accepted" {
		return SupersedeResult{}, fmt.Errorf("%w: successor decision %s is %s", ErrDecisionTransition, successorID, successorStatus)
	}
	if existing := fieldString(successorDoc, "supersedes_id"); existing != "" && existing != id {
		return SupersedeResult{}, fmt.Errorf("%w: successor decision %s already supersedes %s", ErrDecisionTransition, successorID, existing)
	}
	if input.Accepted && successorStatus != "accepted" {
		successorStatus = "accepted"
	}
	if previousStatus == "accepted" && successorStatus != "accepted" {
		return SupersedeResult{}, fmt.Errorf("%w: successor decision %s must be accepted before it replaces an accepted decision", ErrDecisionTransition, successorID)
	}
	root := snapshot.Report.Root
	previousRaw, previousDigest, err := readManagedFile(ctx, root, previousDoc.Path, "decisions")
	if err != nil {
		return SupersedeResult{}, err
	}
	successorRaw, successorDigest, err := readManagedFile(ctx, root, successorDoc.Path, "decisions")
	if err != nil {
		return SupersedeResult{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	updatedPrevious := previousRaw
	for _, update := range []struct{ field, value string }{
		{"status", strconv.Quote("superseded")},
		{"superseded_at", strconv.Quote(now)},
		{"superseded_by_id", strconv.Quote(successorID)},
		{"updated_at", strconv.Quote(now)},
	} {
		updatedPrevious, err = setOrInsertScalar(updatedPrevious, previousDoc.Path, update.field, update.value)
		if err != nil {
			return SupersedeResult{}, err
		}
	}
	updatedSuccessor := successorRaw
	var updates []struct{ field, value string }
	if successorStatus != fieldString(successorDoc, "status") {
		updates = append(updates, struct{ field, value string }{"status", strconv.Quote(successorStatus)})
		if fieldString(successorDoc, "decided_at") == "" {
			updates = append(updates, struct{ field, value string }{"decided_at", strconv.Quote(now)})
		}
	}
	updates = append(updates,
		struct{ field, value string }{"supersedes_id", strconv.Quote(id)},
		struct{ field, value string }{"updated_at", strconv.Quote(now)},
	)
	for _, update := range updates {
		updatedSuccessor, err = setOrInsertScalar(updatedSuccessor, successorDoc.Path, update.field, update.value)
		if err != nil {
			return SupersedeResult{}, err
		}
	}
	if _, diagnostics := document.ParseMarkdown(previousDoc.Path, updatedPrevious); hasErrors(diagnostics) {
		return SupersedeResult{}, fmt.Errorf("updated decision is invalid: %s", diagnostics[0].Message)
	}
	if _, diagnostics := document.ParseMarkdown(successorDoc.Path, updatedSuccessor); hasErrors(diagnostics) {
		return SupersedeResult{}, fmt.Errorf("updated successor decision is invalid: %s", diagnostics[0].Message)
	}
	if _, err := writeManagedFile(ctx, root, successorDoc.Path, successorDigest, updatedSuccessor, "decisions"); err != nil {
		return SupersedeResult{}, fmt.Errorf("link successor decision: %w", err)
	}
	if _, err := writeManagedFile(ctx, root, previousDoc.Path, previousDigest, updatedPrevious, "decisions"); err != nil {
		return SupersedeResult{}, fmt.Errorf("successor %s now references %s but the previous decision could not be updated: %w", successorID, id, err)
	}
	previousParsed, _ := document.ParseMarkdown(previousDoc.Path, updatedPrevious)
	successorParsed, _ := document.ParseMarkdown(successorDoc.Path, updatedSuccessor)
	result := SupersedeResult{
		Previous:  decisionRecordFromDocument(previousParsed),
		Successor: decisionRecordFromDocument(successorParsed),
	}
	if report, validateErr := s.Validate(ctx, root); validateErr == nil && !report.Valid && len(report.Diagnostics) > 0 {
		return result, fmt.Errorf("superseded decisions produced an invalid workspace: %s [%s]", report.Diagnostics[0].Message, report.Diagnostics[0].Code)
	}
	return result, nil
}

// CutRelease marks a planned release cut, recording cut_at and Git metadata.
// Open critical blockers require a recorded forced override, matching the
// release gate.
func (s *Service) CutRelease(ctx context.Context, start, id string, input CutReleaseInput) (ReleaseRecord, error) {
	if err := checkCanonicalID(id, "release_id"); err != nil {
		return ReleaseRecord{}, err
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return ReleaseRecord{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return ReleaseRecord{}, err
	}
	doc, err := findDocument(snapshot, document.KindRelease, id, ErrReleaseNotFound)
	if err != nil {
		return ReleaseRecord{}, err
	}
	status := fieldString(doc, "status")
	if status != "planned" {
		return ReleaseRecord{}, fmt.Errorf("%w: release %s is %s", ErrReleaseTransition, id, status)
	}
	blockers, _, err := releaseBlockers(snapshot, id)
	if err != nil {
		return ReleaseRecord{}, err
	}
	forced, _ := doc.Fields["forced"].(bool)
	if len(blockers.Blockers) > 0 && !forced {
		return ReleaseRecord{}, fmt.Errorf("%w: %d open critical question(s) anchor release %s", ErrReleaseBlocked, len(blockers.Blockers), id)
	}
	root := snapshot.Report.Root
	raw, digest, err := readManagedFile(ctx, root, doc.Path, "releases")
	if err != nil {
		return ReleaseRecord{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	updated := raw
	for _, update := range []struct{ field, value string }{
		{"status", strconv.Quote("cut")},
		{"cut_at", strconv.Quote(now)},
		{"git_commit", strconv.Quote(strings.TrimSpace(input.GitCommit))},
		{"git_tag", strconv.Quote(strings.TrimSpace(input.GitTag))},
		{"git_remote_url", strconv.Quote(strings.TrimSpace(input.GitRemoteURL))},
		{"updated_at", strconv.Quote(now)},
	} {
		updated, err = setOrInsertScalar(updated, doc.Path, update.field, update.value)
		if err != nil {
			return ReleaseRecord{}, err
		}
	}
	if _, diagnostics := document.ParseMarkdown(doc.Path, updated); hasErrors(diagnostics) {
		return ReleaseRecord{}, fmt.Errorf("updated release is invalid: %s", diagnostics[0].Message)
	}
	if _, err := writeManagedFile(ctx, root, doc.Path, digest, updated, "releases"); err != nil {
		return ReleaseRecord{}, err
	}
	parsed, _ := document.ParseMarkdown(doc.Path, updated)
	return releaseRecordFromDocument(parsed), nil
}

func findDocument(snapshot Snapshot, kind document.Kind, id string, notFound error) (document.Document, error) {
	for _, doc := range snapshot.Documents {
		if doc.Kind == kind && doc.ID == id {
			return doc, nil
		}
	}
	return document.Document{}, fmt.Errorf("%w: %s", notFound, id)
}

func decisionRecordFromDocument(doc document.Document) DecisionRecord {
	return DecisionRecord{
		ID:                doc.ID,
		Path:              doc.Path,
		Title:             fieldString(doc, "title"),
		Status:            fieldString(doc, "status"),
		Context:           fieldString(doc, "context"),
		OptionsConsidered: fieldStringSlice(doc, "options_considered"),
		Decision:          fieldString(doc, "decision"),
		Consequences:      fieldString(doc, "consequences"),
		PathScopes:        fieldStringSlice(doc, "path_scopes"),
		DecidedAt:         fieldString(doc, "decided_at"),
		SupersededAt:      fieldString(doc, "superseded_at"),
		SupersedesID:      fieldString(doc, "supersedes_id"),
		SupersededByID:    fieldString(doc, "superseded_by_id"),
		CreatedAt:         fieldString(doc, "created_at"),
		UpdatedAt:         fieldString(doc, "updated_at"),
	}
}

func releaseRecordFromDocument(doc document.Document) ReleaseRecord {
	forced, _ := doc.Fields["forced"].(bool)
	return ReleaseRecord{
		ID:           doc.ID,
		Path:         doc.Path,
		Name:         fieldString(doc, "name"),
		VersionTag:   fieldString(doc, "version_tag"),
		Status:       fieldString(doc, "status"),
		TaskIDs:      fieldStringSlice(doc, "task_ids"),
		QuestionIDs:  fieldStringSlice(doc, "question_ids"),
		Forced:       forced,
		CutAt:        fieldString(doc, "cut_at"),
		GitCommit:    fieldString(doc, "git_commit"),
		GitTag:       fieldString(doc, "git_tag"),
		GitRemoteURL: fieldString(doc, "git_remote_url"),
		CreatedAt:    fieldString(doc, "created_at"),
		UpdatedAt:    fieldString(doc, "updated_at"),
	}
}
