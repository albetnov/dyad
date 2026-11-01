package editor

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// inputField is one single-line text field with a rune cursor. It is small on
// purpose: Update stays pure and the form needs no cursor blink commands.
type inputField struct {
	label  string
	value  string
	cursor int
}

func (f *inputField) handleKey(msg tea.KeyPressMsg) {
	runes := []rune(f.value)
	switch msg.Code {
	case tea.KeyLeft:
		f.cursor = max(0, f.cursor-1)
		return
	case tea.KeyRight:
		f.cursor = min(len(runes), f.cursor+1)
		return
	case tea.KeyHome:
		f.cursor = 0
		return
	case tea.KeyEnd:
		f.cursor = len(runes)
		return
	case tea.KeyBackspace:
		if f.cursor > 0 {
			f.value = string(runes[:f.cursor-1]) + string(runes[f.cursor:])
			f.cursor--
		}
		return
	case tea.KeyDelete:
		if f.cursor < len(runes) {
			f.value = string(runes[:f.cursor]) + string(runes[f.cursor+1:])
		}
		return
	case tea.KeySpace:
		f.insert(" ")
		return
	}
	if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return
	}
	f.insert(msg.Text)
}

func (f *inputField) insert(text string) {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	if text == "" {
		return
	}
	runes := []rune(f.value)
	at := clamp(f.cursor, 0, len(runes))
	inserted := []rune(text)
	next := make([]rune, 0, len(runes)+len(inserted))
	next = append(next, runes[:at]...)
	next = append(next, inserted...)
	next = append(next, runes[at:]...)
	f.value = string(next)
	f.cursor = at + len(inserted)
}

// taskFormFields fills the shared task form from a task. A zero task yields the
// empty create form.
func taskFormFields(t task.Task) []inputField {
	parent := ""
	if t.ParentID != nil {
		parent = t.ParentID.String()
	}
	fields := []inputField{
		{label: "TITLE", value: t.Title},
		{label: "PARENT", value: parent},
		{label: "SCOPES", value: formatScopes(t.PathScopes)},
		{label: "CRITERIA", value: formatCriteria(t.AcceptanceCriteria)},
		{label: "DESC", value: t.Description},
	}
	for i := range fields {
		fields[i].cursor = len([]rune(fields[i].value))
	}
	return fields
}

func parseParentField(value string) (*core.TaskID, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parent, err := core.ParseTaskID(value)
	if err != nil {
		return nil, err
	}
	return &parent, nil
}

func splitScopes(value string) []string {
	parts := strings.Split(value, ",")
	scopes := make([]string, 0, len(parts))
	for _, part := range parts {
		if scope := strings.TrimSpace(part); scope != "" {
			scopes = append(scopes, scope)
		}
	}
	return scopes
}

func formatScopes(scopes []string) string {
	return strings.Join(scopes, ", ")
}

// parseCriteria reads the form's one-line criteria syntax:
// "[x] done thing; [ ] pending thing".
func parseCriteria(value string) []task.AcceptanceCriterion {
	parts := strings.Split(value, ";")
	criteria := make([]task.AcceptanceCriterion, 0, len(parts))
	for _, part := range parts {
		text := strings.TrimSpace(part)
		if text == "" {
			continue
		}
		satisfied := false
		switch {
		case strings.HasPrefix(strings.ToLower(text), "[x]"):
			satisfied = true
			text = strings.TrimSpace(text[3:])
		case strings.HasPrefix(text, "[ ]"):
			text = strings.TrimSpace(text[3:])
		}
		criteria = append(criteria, task.AcceptanceCriterion{Text: text, Satisfied: satisfied})
	}
	return criteria
}

func formatCriteria(criteria []task.AcceptanceCriterion) string {
	parts := make([]string, 0, len(criteria))
	for _, criterion := range criteria {
		mark := "[ ]"
		if criterion.Satisfied {
			mark = "[x]"
		}
		parts = append(parts, mark+" "+criterion.Text)
	}
	return strings.Join(parts, "; ")
}
