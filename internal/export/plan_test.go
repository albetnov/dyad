package export

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

func baseSnapshot() Snapshot {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	return Snapshot{
		Format:     FormatName,
		Version:    FormatVersion,
		ExportedAt: now,
		Project:    ProjectSnapshot{Name: "dyad"},
		Tasks: []TaskSnapshot{{
			ID:        "TSK-1",
			Title:     "Task",
			Status:    "unassigned",
			CreatedAt: now,
			UpdatedAt: now,
		}},
	}
}

func archiveSource() snapshotSource {
	return snapshotSource{
		open: func(string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
		close: func() error { return nil },
	}
}

func TestValidateHeader(t *testing.T) {
	if err := validateHeader(baseSnapshot()); err != nil {
		t.Fatalf("validateHeader() error = %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*Snapshot)
		want   string
	}{
		{"format", func(s *Snapshot) { s.Format = "other" }, "unsupported snapshot format"},
		{"version", func(s *Snapshot) { s.Version = 2 }, "unsupported snapshot version"},
		{"project", func(s *Snapshot) { s.Project.Name = " " }, "project name is required"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := baseSnapshot()
			test.mutate(&snapshot)
			err := validateHeader(snapshot)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestParseSnapshotValidation(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		source snapshotSource
		mutate func(*Snapshot)
		want   string
	}{
		{
			name: "duplicate task",
			mutate: func(s *Snapshot) {
				s.Tasks = append(s.Tasks, s.Tasks[0])
			},
			want: "duplicate task id",
		},
		{
			name: "missing parent",
			mutate: func(s *Snapshot) {
				s.Tasks[0].ParentID = new("TSK-9")
			},
			want: "missing parent",
		},
		{
			name: "parent cycle",
			mutate: func(s *Snapshot) {
				s.Tasks[0].ParentID = new("TSK-2")
				s.Tasks = append(s.Tasks, TaskSnapshot{
					ID:        "TSK-2",
					ParentID:  new("TSK-1"),
					Title:     "Child",
					Status:    "unassigned",
					CreatedAt: now,
					UpdatedAt: now,
				})
			},
			want: "parent cycle",
		},
		{
			name: "invalid completion ratio",
			mutate: func(s *Snapshot) {
				s.Tasks[0].CompletionRatio = new(1.5)
			},
			want: "completion ratio",
		},
		{
			name: "resolved question needs decision",
			mutate: func(s *Snapshot) {
				s.Questions = []QuestionSnapshot{{
					ID:        "Q-1",
					Question:  "Which?",
					Priority:  "high",
					Status:    "resolved",
					CreatedAt: now,
					UpdatedAt: now,
				}}
			},
			want: "requires a decision",
		},
		{
			name: "json attachment payload",
			mutate: func(s *Snapshot) {
				s.Attachments = []AttachmentSnapshot{{
					ID:        "ATT-1",
					TaskID:    ptrString("TSK-1"),
					Filename:  "spec.md",
					CreatedAt: now,
				}}
			},
			want: "cannot restore attachments",
		},
		{
			name:   "unsafe attachment path",
			source: archiveSource(),
			mutate: func(s *Snapshot) {
				s.Tasks = append(s.Tasks, TaskSnapshot{
					ID:        "TSK-2",
					Title:     "Second",
					Status:    "unassigned",
					CreatedAt: now,
					UpdatedAt: now,
				})
				s.Attachments = []AttachmentSnapshot{{
					ID:        "ATT-1",
					TaskID:    ptrString("TSK-1"),
					Filename:  "spec.md",
					CreatedAt: now,
					File:      "../escape.md",
				}}
			},
			want: "unsafe snapshot path",
		},
		{
			name:   "missing archive payload",
			source: archiveSource(),
			mutate: func(s *Snapshot) {
				s.Attachments = []AttachmentSnapshot{{
					ID:        "ATT-1",
					TaskID:    ptrString("TSK-1"),
					Filename:  "spec.md",
					CreatedAt: now,
				}}
			},
			want: "has no payload",
		},
		{
			name:   "missing attachment successor",
			source: archiveSource(),
			mutate: func(s *Snapshot) {
				s.Attachments = []AttachmentSnapshot{{
					ID:           "ATT-1",
					TaskID:       ptrString("TSK-1"),
					Filename:     "spec.md",
					CreatedAt:    now,
					File:         "attachments/ATT-1-spec.md",
					SupersededBy: "ATT-9",
				}}
			},
			want: "missing successor",
		},
		{
			name:   "attachment supersedes itself",
			source: archiveSource(),
			mutate: func(s *Snapshot) {
				s.Attachments = []AttachmentSnapshot{{
					ID:           "ATT-1",
					TaskID:       ptrString("TSK-1"),
					Filename:     "spec.md",
					CreatedAt:    now,
					File:         "attachments/ATT-1-spec.md",
					SupersededBy: "ATT-1",
				}}
			},
			want: "cannot supersede itself",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := baseSnapshot()
			test.mutate(&snapshot)
			source := test.source
			_, err := parseSnapshot(snapshot, source)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestParseSnapshotValid(t *testing.T) {
	parsed, err := parseSnapshot(baseSnapshot(), snapshotSource{})
	if err != nil {
		t.Fatalf("parseSnapshot() error = %v", err)
	}
	if len(parsed.tasks) != 1 || parsed.tasks[0].ID != 1 {
		t.Fatalf("parsed tasks = %+v", parsed.tasks)
	}
}

func TestParseSnapshotPartialWithoutDecision(t *testing.T) {
	snapshot := baseSnapshot()
	snapshot.Tasks[0].Status = "in_progress"
	snapshot.Tasks[0].CompletionRatio = new(0.6)
	snapshot.Tasks[0].LastSummary = "Integration tests remain"
	parsed, err := parseSnapshot(snapshot, snapshotSource{})
	if err != nil {
		t.Fatalf("parseSnapshot() error = %v", err)
	}
	got := parsed.tasks[0]
	if got.CompletionRatio == nil || *got.CompletionRatio != 0.6 || got.PartialReasonDecisionID != nil || got.LastSummary != snapshot.Tasks[0].LastSummary {
		t.Fatalf("partial task = %+v", got)
	}
}

func TestAssignID(t *testing.T) {
	target := core.ProjectID(1)
	other := core.ProjectID(2)
	id := core.TaskID(5)

	tests := []struct {
		name     string
		owners   map[core.TaskID]core.ProjectID
		strategy Strategy
		next     int64
		wantID   core.TaskID
		wantNext int64
		want     Action
	}{
		{"missing", nil, StrategyUpsert, 10, 5, 10, ActionInsert},
		{"upsert conflict", map[core.TaskID]core.ProjectID{5: target}, StrategyUpsert, 10, 5, 10, ActionUpdate},
		{"skip conflict", map[core.TaskID]core.ProjectID{5: target}, StrategySkip, 10, 5, 10, ActionSkip},
		{"overwrite conflict", map[core.TaskID]core.ProjectID{5: target}, StrategyOverwrite, 10, 5, 10, ActionInsert},
		{"other project", map[core.TaskID]core.ProjectID{5: other}, StrategyUpsert, 10, 10, 11, ActionInsert},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			next := test.next
			gotID, gotAction := assignID(id, test.owners, target, &next, test.strategy)
			if gotID != test.wantID || gotAction != test.want || next != test.wantNext {
				t.Fatalf(
					"assignID() = (%v, %v, next %d), want (%v, %v, next %d)",
					gotID,
					gotAction,
					next,
					test.wantID,
					test.want,
					test.wantNext,
				)
			}
		})
	}
}

func TestBuildPlanRemapsForwardReferences(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	otherProject := core.ProjectID(2)

	snapshot := baseSnapshot()
	snapshot.Tasks = []TaskSnapshot{
		{
			ID:        "TSK-1",
			ParentID:  new("TSK-2"),
			Title:     "Child",
			Status:    "unassigned",
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:        "TSK-2",
			Title:     "Parent",
			Status:    "unassigned",
			CreatedAt: now,
			UpdatedAt: now,
		},
	}
	snapshot.Decisions = []DecisionSnapshot{
		{
			ID:             "DEC-1",
			Title:          "Old",
			Decision:       "old",
			Status:         "superseded",
			SupersededByID: new("DEC-2"),
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		{
			ID:           "DEC-2",
			Title:        "New",
			Decision:     "new",
			Status:       "accepted",
			SupersedesID: new("DEC-1"),
			CreatedAt:    now,
			UpdatedAt:    now,
		},
	}

	parsed, err := parseSnapshot(snapshot, snapshotSource{})
	if err != nil {
		t.Fatalf("parseSnapshot() error = %v", err)
	}

	inventory := Inventory{
		ReleaseOwners:    map[core.ReleaseID]core.ProjectID{},
		DecisionOwners:   map[core.DecisionID]core.ProjectID{1: otherProject, 2: otherProject},
		TaskOwners:       map[core.TaskID]core.ProjectID{1: otherProject, 2: otherProject},
		QuestionOwners:   map[core.QuestionID]core.ProjectID{},
		AttachmentOwners: map[core.AttachmentID]core.ProjectID{},
		MaxDecisionID:    10,
		MaxTaskID:        20,
	}
	plan, err := buildPlan(parsed, inventory, core.ProjectID(1), StrategyUpsert)
	if err != nil {
		t.Fatalf("buildPlan() error = %v", err)
	}

	if len(plan.Decisions) != 2 || plan.Decisions[0].Value.ID != 11 || plan.Decisions[1].Value.ID != 12 {
		t.Fatalf("decision IDs = %+v", plan.Decisions)
	}
	if plan.Decisions[0].Value.SupersededByID == nil || *plan.Decisions[0].Value.SupersededByID != 12 {
		t.Fatalf("old decision replacement = %v", plan.Decisions[0].Value.SupersededByID)
	}
	if plan.Decisions[1].Value.SupersedesID == nil || *plan.Decisions[1].Value.SupersedesID != 11 {
		t.Fatalf("new decision supersedes = %v", plan.Decisions[1].Value.SupersedesID)
	}

	if len(plan.Tasks) != 2 || plan.Tasks[0].Value.ID != 21 || plan.Tasks[1].Value.ID != 22 {
		t.Fatalf("task IDs = %+v", plan.Tasks)
	}
	if plan.Tasks[0].Value.ParentID == nil || *plan.Tasks[0].Value.ParentID != 22 {
		t.Fatalf("task parent = %v", plan.Tasks[0].Value.ParentID)
	}
}

func ptrString(value string) *string { return &value }
