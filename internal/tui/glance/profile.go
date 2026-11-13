package glance

import (
	"context"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/pathcomplete"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/tui/render"
)

// ProjectWriter replaces the project's Markdown cover.
type ProjectWriter interface {
	UpdateProjectDescription(ctx context.Context, id core.ProjectID, description string) (project.Project, error)
}

// FileAdder copies a project-owned file into the attachment store.
type FileAdder interface {
	AddProjectFile(ctx context.Context, id core.ProjectID, path, caption string) (attachment.Attachment, error)
}

// DescriptionSavedMsg reports the result of a cover edit.
type DescriptionSavedMsg struct {
	Project project.Project
	Err     error
}

// FileAddedMsg reports the result of a project file upload.
type FileAddedMsg struct {
	Attachment attachment.Attachment
	Err        error
}

// SuggestionsMsg carries one path-completion answer. The generation discards
// answers that arrived after a newer query.
type SuggestionsMsg struct {
	Generation int
	Result     pathcomplete.Result
	Err        error
}

type modalKind int

const (
	modalNone modalKind = iota
	modalProfile
	modalAddFile
)

// ModalHint is one footer hint the root renders while a glance modal owns the
// keyboard.
type ModalHint struct {
	Keys string
	Desc string
}

// OpenProfile opens the project cover editor.
func (m *Model) OpenProfile(found project.Project) {
	m.project = found
	m.modal = modalProfile
	m.profile = newField(found.Description, true)
	m.profileErr = ""
	m.profileSaving = false
	m.preview = false
	m.previewScroll = 0
}

// OpenAddFile opens the project file picker.
func (m *Model) OpenAddFile() {
	m.modal = modalAddFile
	m.path = newField("", false)
	m.caption = newField("", false)
	m.pathFocused = true
	m.suggestions = nil
	m.suggestIndex = 0
	m.suggestTotal = 0
	m.suggesting = false
	m.suggestErr = nil
	m.addErr = ""
	m.addSaving = false
}

// Modal reports whether a glance modal owns the keyboard.
func (m Model) Modal() bool {
	return m.modal != modalNone
}

// FocusAtModalCell moves focus to the project-file field under a pointer click.
// bodyY is relative to the page body, below the shell header.
func (m *Model) FocusAtModalCell(x, bodyY int) bool {
	if m.modal != modalAddFile || m.addSaving || bodyY < 0 {
		return false
	}
	width, height := m.modalWidth(), m.modalHeight()
	left := max(0, (m.width-width)/2)
	top := max(0, (m.height-2-height)/2)
	if x < left || x >= left+width || bodyY <= top || bodyY >= top+height-1 {
		return false
	}
	row := bodyY - top - 1
	captionRows := height - 2 - 3
	if m.addErr != "" {
		captionRows--
	}
	switch {
	case row < 3:
		m.pathFocused = true
		return true
	case row < 6 && captionRows >= 3 && len(m.suggestions) == 0 && !m.suggesting && m.suggestErr == nil:
		m.cancelSuggestions()
		m.pathFocused = false
		return true
	default:
		return false
	}
}

// SetPorts injects the profile writers. Either may be nil in read-only tests.
func (m *Model) SetPorts(writer ProjectWriter, adder FileAdder) {
	m.writer = writer
	m.files = adder
}

// SetProjectRoot rebuilds the path completer for a project.
func (m *Model) SetProjectRoot(root string) {
	if strings.TrimSpace(root) == "" {
		m.completer = nil
		return
	}
	m.completer = pathcomplete.New(root)
}

// CloseModal drops the open modal and its transient state.
func (m *Model) CloseModal() {
	m.cancelSuggestions()
	m.modal = modalNone
	m.preview = false
	m.previewScroll = 0
	m.profileErr = ""
	m.addErr = ""
	m.suggestions = nil
}

// ModalKey owns the keyboard while a modal is open.
func (m *Model) ModalKey(msg tea.KeyPressMsg) tea.Cmd {
	switch m.modal {
	case modalProfile:
		return m.profileKey(msg)
	case modalAddFile:
		return m.addFileKey(msg)
	default:
		return nil
	}
}

func (m *Model) profileKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.Code == 's' && msg.Mod.Contains(tea.ModCtrl) {
		return m.saveProfile()
	}
	if msg.Code == 'p' && msg.Mod.Contains(tea.ModCtrl) {
		m.preview = !m.preview
		m.previewScroll = 0
		return nil
	}
	if msg.Code == tea.KeyEscape {
		m.CloseModal()
		return nil
	}
	if m.preview {
		maximum := len(m.previewLines()) - m.profileFieldHeight()
		switch msg.Code {
		case tea.KeyUp, 'k':
			m.previewScroll = max(0, m.previewScroll-1)
		case tea.KeyDown, 'j':
			m.previewScroll = min(max(0, maximum), m.previewScroll+1)
		case tea.KeyPgUp:
			m.previewScroll = max(0, m.previewScroll-5)
		case tea.KeyPgDown:
			m.previewScroll = min(max(0, maximum), m.previewScroll+5)
		case tea.KeyHome:
			m.previewScroll = 0
		case tea.KeyEnd:
			m.previewScroll = max(0, maximum)
		}
		return nil
	}
	m.profile.HandleKey(msg, m.modalContentWidth()-4)
	return nil
}

func (m *Model) addFileKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.Code == 's' && msg.Mod.Contains(tea.ModCtrl) {
		return m.saveFile()
	}
	if msg.Code == tea.KeyEscape {
		if len(m.suggestions) > 0 || m.suggesting {
			m.cancelSuggestions()
			return nil
		}
		m.CloseModal()
		return nil
	}

	if m.pathFocused {
		switch msg.Code {
		case tea.KeyUp:
			if len(m.suggestions) > 0 {
				m.suggestIndex = clamp(m.suggestIndex-1, 0, len(m.suggestions)-1)
				return nil
			}
			return nil
		case tea.KeyDown:
			if len(m.suggestions) > 0 {
				m.suggestIndex = clamp(m.suggestIndex+1, 0, len(m.suggestions)-1)
				return nil
			}
			return nil
		case tea.KeyEnter:
			if len(m.suggestions) > 0 {
				return m.acceptSuggestion()
			}
			if m.suggesting {
				return nil
			}
			m.pathFocused = false
			return nil
		case tea.KeyTab:
			if len(m.suggestions) > 0 {
				return m.acceptSuggestion()
			}
			if m.suggesting {
				return nil
			}
			m.pathFocused = false
			return nil
		}
		if m.path.HandleKey(msg, m.modalContentWidth()-4) {
			return m.requestSuggestions()
		}
		return nil
	}

	if msg.Code == tea.KeyEnter {
		return m.saveFile()
	}
	if msg.Code == tea.KeyTab {
		m.pathFocused = true
		return nil
	}
	m.caption.HandleKey(msg, m.modalContentWidth()-4)
	return nil
}

// ModalPaste inserts pasted text into the active modal field.
func (m *Model) ModalPaste(text string) tea.Cmd {
	switch m.modal {
	case modalProfile:
		if !m.preview {
			m.profile.insert(text)
		}
	case modalAddFile:
		if m.pathFocused {
			m.path.insert(text)
			return m.requestSuggestions()
		}
		m.caption.insert(text)
	}
	return nil
}

// ApplySuggestions stores a completion answer unless a newer query superseded
// it.
func (m *Model) ApplySuggestions(msg SuggestionsMsg) {
	if msg.Generation != m.suggestGen {
		return
	}
	m.suggesting = false
	m.suggestErr = msg.Err
	m.suggestions = msg.Result.Suggestions
	m.suggestTotal = msg.Result.Total
	m.suggestIndex = clamp(m.suggestIndex, 0, max(0, len(m.suggestions)-1))
}

// FinishDescription folds a cover save back into the page.
func (m *Model) FinishDescription(found project.Project, err error) {
	m.profileSaving = false
	if err != nil {
		m.profileErr = err.Error()
		return
	}
	m.project = found
	m.CloseModal()
}

// FinishFile folds a project upload back into the files queue.
func (m *Model) FinishFile(item attachment.Attachment, err error) {
	m.addSaving = false
	if err != nil {
		m.addErr = err.Error()
		return
	}
	m.attachments = append(m.attachments, item)
	m.rebuild()
	for index, candidate := range m.rankedAttachments {
		if candidate.ID == item.ID {
			m.index[KindFiles] = index
			break
		}
	}
	m.focus = KindFiles
	m.CloseModal()
}

// Hints returns the footer hints for the open modal.
func (m Model) Hints() []ModalHint {
	switch m.modal {
	case modalProfile:
		if m.preview {
			return []ModalHint{
				{Keys: "j/k", Desc: "scroll"},
				{Keys: "ctrl+p", Desc: "write"},
				{Keys: "ctrl+s", Desc: "save"},
				{Keys: "esc", Desc: "cancel"},
			}
		}
		return []ModalHint{
			{Keys: "ctrl+p", Desc: "preview"},
			{Keys: "ctrl+s", Desc: "save"},
			{Keys: "esc", Desc: "cancel"},
		}
	case modalAddFile:
		if len(m.suggestions) > 0 || m.suggesting {
			return []ModalHint{
				{Keys: "type", Desc: "path"},
				{Keys: "↑/↓", Desc: "move"},
				{Keys: "tab", Desc: "complete"},
				{Keys: "enter", Desc: "choose"},
				{Keys: "esc", Desc: "close"},
			}
		}
		if m.pathFocused {
			return []ModalHint{
				{Keys: "type", Desc: "path"},
				{Keys: "tab", Desc: "complete"},
				{Keys: "enter", Desc: "next"},
				{Keys: "ctrl+s", Desc: "save"},
				{Keys: "esc", Desc: "cancel"},
			}
		}
		return []ModalHint{
			{Keys: "type", Desc: "caption"},
			{Keys: "enter", Desc: "save"},
			{Keys: "tab", Desc: "path"},
			{Keys: "esc", Desc: "cancel"},
		}
	default:
		return nil
	}
}

func (m *Model) saveProfile() tea.Cmd {
	if m.writer == nil {
		m.profileErr = "the project profile is unavailable"
		return nil
	}
	if m.profileSaving {
		return nil
	}
	m.profileSaving = true
	m.profileErr = ""
	writer := m.writer
	id := m.project.ID
	value := m.profile.Value()
	return func() tea.Msg {
		updated, err := writer.UpdateProjectDescription(context.Background(), id, value)
		return DescriptionSavedMsg{Project: updated, Err: err}
	}
}

func (m *Model) saveFile() tea.Cmd {
	if m.files == nil {
		m.addErr = "project files are unavailable"
		return nil
	}
	if m.addSaving {
		return nil
	}
	path := strings.TrimSpace(m.path.Value())
	if path == "" {
		m.addErr = "a file path is required"
		return nil
	}
	if !filepath.IsAbs(path) && strings.TrimSpace(m.project.RootPath) != "" {
		path = filepath.Join(m.project.RootPath, path)
	}
	m.addSaving = true
	m.addErr = ""
	adder := m.files
	id := m.project.ID
	caption := strings.TrimSpace(m.caption.Value())
	return func() tea.Msg {
		created, err := adder.AddProjectFile(context.Background(), id, path, caption)
		return FileAddedMsg{Attachment: created, Err: err}
	}
}

func (m *Model) acceptSuggestion() tea.Cmd {
	if len(m.suggestions) == 0 {
		return nil
	}
	item := m.suggestions[clamp(m.suggestIndex, 0, len(m.suggestions)-1)]
	if item.Dir {
		m.path.SetValue(strings.TrimRight(item.Path, "/") + "/")
		m.suggestIndex = 0
		return m.requestSuggestions()
	}
	m.path.SetValue(item.Path)
	m.cancelSuggestions()
	m.pathFocused = false
	return nil
}

// cancelSuggestions drops the open sheet and invalidates any in-flight answer.
func (m *Model) cancelSuggestions() {
	if m.suggestCancel != nil {
		m.suggestCancel()
		m.suggestCancel = nil
	}
	m.suggestGen++
	m.suggesting = false
	m.suggestions = nil
	m.suggestTotal = 0
	m.suggestErr = nil
}

func (m *Model) requestSuggestions() tea.Cmd {
	if m.completer == nil {
		m.suggestions = nil
		m.suggestTotal = 0
		m.suggesting = false
		return nil
	}
	if m.suggestCancel != nil {
		m.suggestCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.suggestCancel = cancel
	m.suggestGen++
	generation := m.suggestGen
	m.suggesting = true
	m.suggestErr = nil
	m.suggestIndex = 0
	completer := m.completer
	query := m.path.Value()
	return func() tea.Msg {
		result, err := completer.Suggest(ctx, query, pathcomplete.DefaultLimit)
		return SuggestionsMsg{Generation: generation, Result: result, Err: err}
	}
}

// previewLines renders the description draft with the shared stylesheet.
func (m *Model) previewLines() []string {
	value := m.profile.Value()
	if strings.TrimSpace(value) == "" {
		return []string{m.styles.Muted.Render("nothing to preview yet")}
	}
	lines, err := render.Markdown(value, m.modalContentWidth()-4, m.styles.Markdown)
	if err != nil {
		return []string{m.styles.Held.Render("! " + err.Error())}
	}
	return lines
}

func (m Model) profileFieldHeight() int {
	field := m.modalHeight() - 2
	if m.profileErr != "" {
		field--
	}
	return max(1, field-2)
}

func (m Model) modalContentWidth() int {
	return max(1, m.modalWidth()-4)
}

func (m Model) modalWidth() int {
	if m.width < 80 {
		return clamp(m.width-4, 40, 84)
	}
	return clamp(m.width-12, 50, 84)
}

func (m Model) modalHeight() int {
	body := m.height - 2
	switch m.modal {
	case modalProfile:
		return clamp(body-4, 8, 18)
	case modalAddFile:
		return clamp(body-2, 10, 18)
	default:
		return clamp(body-6, 8, 14)
	}
}

func (m Model) modalTitle() string {
	switch m.modal {
	case modalProfile:
		return "DESCRIBE"
	case modalAddFile:
		return "ADD FILE"
	default:
		return ""
	}
}

func (m Model) modalRight() string {
	switch m.modal {
	case modalProfile:
		if m.profileSaving {
			return "saving"
		}
	case modalAddFile:
		if m.addSaving {
			return "saving"
		}
	}
	return ""
}
