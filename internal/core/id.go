package core

import (
	"fmt"
	"strconv"
	"strings"
)

// ProjectID is the typed identifier for a project.
type ProjectID int64

// String returns the human-readable project identifier.
func (id ProjectID) String() string {
	return fmt.Sprintf("PROJ-%d", int64(id))
}

// Valid reports whether the identifier is positive.
func (id ProjectID) Valid() bool {
	return id > 0
}

// ParseProjectID parses "PROJ-12" or "12".
func ParseProjectID(value string) (ProjectID, error) {
	n, err := parsePrefixedID(value, "PROJ")
	if err != nil {
		return 0, fmt.Errorf("parse project id: %w", err)
	}
	return ProjectID(n), nil
}

// TaskID is the typed identifier for a task.
type TaskID int64

// String returns the human-readable task identifier.
func (id TaskID) String() string {
	return fmt.Sprintf("TSK-%d", int64(id))
}

// Valid reports whether the identifier is positive.
func (id TaskID) Valid() bool {
	return id > 0
}

// ParseTaskID parses "TSK-12" or "12".
func ParseTaskID(value string) (TaskID, error) {
	n, err := parsePrefixedID(value, "TSK")
	if err != nil {
		return 0, fmt.Errorf("parse task id: %w", err)
	}
	return TaskID(n), nil
}

// DecisionID is the typed identifier for an architectural decision.
type DecisionID int64

// String returns the human-readable decision identifier.
func (id DecisionID) String() string {
	return fmt.Sprintf("DEC-%d", int64(id))
}

// Valid reports whether the identifier is positive.
func (id DecisionID) Valid() bool {
	return id > 0
}

// ParseDecisionID parses "DEC-12" or "12".
func ParseDecisionID(value string) (DecisionID, error) {
	n, err := parsePrefixedID(value, "DEC")
	if err != nil {
		return 0, fmt.Errorf("parse decision id: %w", err)
	}
	return DecisionID(n), nil
}

// QuestionID is the typed identifier for an open question.
type QuestionID int64

// String returns the human-readable question identifier.
func (id QuestionID) String() string {
	return fmt.Sprintf("Q-%d", int64(id))
}

// Valid reports whether the identifier is positive.
func (id QuestionID) Valid() bool {
	return id > 0
}

// ParseQuestionID parses "Q-12" or "12".
func ParseQuestionID(value string) (QuestionID, error) {
	n, err := parsePrefixedID(value, "Q")
	if err != nil {
		return 0, fmt.Errorf("parse question id: %w", err)
	}
	return QuestionID(n), nil
}

// ReleaseID is the typed identifier for a release milestone.
type ReleaseID int64

// String returns the human-readable release identifier.
func (id ReleaseID) String() string {
	return fmt.Sprintf("REL-%d", int64(id))
}

// Valid reports whether the identifier is positive.
func (id ReleaseID) Valid() bool {
	return id > 0
}

// ParseReleaseID parses "REL-12" or "12".
func ParseReleaseID(value string) (ReleaseID, error) {
	n, err := parsePrefixedID(value, "REL")
	if err != nil {
		return 0, fmt.Errorf("parse release id: %w", err)
	}
	return ReleaseID(n), nil
}

// AttachmentID is the typed identifier for a stored attachment.
type AttachmentID int64

// String returns the human-readable attachment identifier.
func (id AttachmentID) String() string {
	return fmt.Sprintf("ATT-%d", int64(id))
}

// Valid reports whether the identifier is positive.
func (id AttachmentID) Valid() bool {
	return id > 0
}

// ParseAttachmentID parses "ATT-12" or "12".
func ParseAttachmentID(value string) (AttachmentID, error) {
	n, err := parsePrefixedID(value, "ATT")
	if err != nil {
		return 0, fmt.Errorf("parse attachment id: %w", err)
	}
	return AttachmentID(n), nil
}

// TaskNumber is a task's number within its project, formatted as TSK-n. It is
// the user-facing reference; TaskID is the internal storage key.
type TaskNumber int64

// String returns the human-readable task number.
func (n TaskNumber) String() string {
	return fmt.Sprintf("TSK-%d", int64(n))
}

// Valid reports whether the number is positive.
func (n TaskNumber) Valid() bool {
	return n > 0
}

// ParseTaskNumber parses "TSK-12" or "12".
func ParseTaskNumber(value string) (TaskNumber, error) {
	n, err := parsePrefixedID(value, "TSK")
	if err != nil {
		return 0, fmt.Errorf("parse task number: %w", err)
	}
	return TaskNumber(n), nil
}

// DecisionNumber is a decision's number within its project, formatted as DEC-n.
type DecisionNumber int64

// String returns the human-readable decision number.
func (n DecisionNumber) String() string {
	return fmt.Sprintf("DEC-%d", int64(n))
}

// Valid reports whether the number is positive.
func (n DecisionNumber) Valid() bool {
	return n > 0
}

// ParseDecisionNumber parses "DEC-12" or "12".
func ParseDecisionNumber(value string) (DecisionNumber, error) {
	n, err := parsePrefixedID(value, "DEC")
	if err != nil {
		return 0, fmt.Errorf("parse decision number: %w", err)
	}
	return DecisionNumber(n), nil
}

// QuestionNumber is a question's number within its project, formatted as Q-n.
type QuestionNumber int64

// String returns the human-readable question number.
func (n QuestionNumber) String() string {
	return fmt.Sprintf("Q-%d", int64(n))
}

// Valid reports whether the number is positive.
func (n QuestionNumber) Valid() bool {
	return n > 0
}

// ParseQuestionNumber parses "Q-12" or "12".
func ParseQuestionNumber(value string) (QuestionNumber, error) {
	n, err := parsePrefixedID(value, "Q")
	if err != nil {
		return 0, fmt.Errorf("parse question number: %w", err)
	}
	return QuestionNumber(n), nil
}

// ReleaseNumber is a release's number within its project, formatted as REL-n.
type ReleaseNumber int64

// String returns the human-readable release number.
func (n ReleaseNumber) String() string {
	return fmt.Sprintf("REL-%d", int64(n))
}

// Valid reports whether the number is positive.
func (n ReleaseNumber) Valid() bool {
	return n > 0
}

// ParseReleaseNumber parses "REL-12" or "12".
func ParseReleaseNumber(value string) (ReleaseNumber, error) {
	n, err := parsePrefixedID(value, "REL")
	if err != nil {
		return 0, fmt.Errorf("parse release number: %w", err)
	}
	return ReleaseNumber(n), nil
}

func parsePrefixedID(value, prefix string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, fmt.Errorf("%w: empty identifier", ErrInvalidInput)
	}

	upper := strings.ToUpper(value)
	prefix += "-"
	switch {
	case strings.HasPrefix(upper, prefix):
		value = value[len(prefix):]
	case strings.Contains(value, "-"):
		return 0, fmt.Errorf("%w: expected %s<n>, got %q", ErrInvalidInput, prefix, value)
	}

	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%w: invalid identifier %q", ErrInvalidInput, value)
	}
	return n, nil
}
