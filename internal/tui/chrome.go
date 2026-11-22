package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/drawer"
	"github.com/albetnov/dyad/internal/tui/editor"
	"github.com/albetnov/dyad/internal/tui/render"
)

// action is a footer hint or keyboard command the shell can run.
type action int

const (
	actionNone action = iota
	actionQuit
	actionPane
	actionRefresh
)

type hint struct {
	keys, desc string
	action     action
}

// hintSpan is the cell range a footer hint occupies, [start, end).
type hintSpan struct {
	start, end int
	action     action
}

// header is the docket desk's one painted bar: identity on the left, live state
// as stamps on the right. Trailing stamps drop before the bar loses its gap.
func (m Model) header() string {
	if m.width <= 0 {
		return ""
	}
	left := m.styles.Header.Render(" ") + m.styles.HeaderName.Render("Dyad")
	if m.project.ID.Valid() {
		left += m.styles.Header.Render("  ") + m.styles.HeaderInk.Render(m.project.Name)
	}

	separator := m.styles.Header.Render("  ")
	segments := m.headerSegments()
	for {
		right := strings.Join(segments, separator)
		room := m.width - lipgloss.Width(left) - lipgloss.Width(right)
		if room >= 2 {
			return left + m.styles.Header.Render(strings.Repeat(" ", room)) + right
		}
		if len(segments) > 1 {
			segments = segments[:len(segments)-1]
			continue
		}
		// The last state segment stays, truncated to what the bar can hold: a
		// load error must not vanish just because the terminal is narrow.
		if space := m.width - lipgloss.Width(left) - 2; space >= 4 {
			truncated := ansi.Truncate(right, space, "...")
			return left + separator + truncated +
				m.styles.Header.Render(strings.Repeat(" ", max(0, space-lipgloss.Width(truncated))))
		}
		truncated := ansi.Truncate(left, m.width, "...")
		return truncated + m.styles.Header.Render(strings.Repeat(" ", max(0, m.width-lipgloss.Width(truncated))))
	}
}

// headerSegments lists the header's right-hand state, most important first.
func (m Model) headerSegments() []string {
	switch {
	case m.loadErr != nil:
		return []string{render.Chip("! "+m.loadErr.Error(), m.styles.ChipHeld).Render()}
	case !m.loaded:
		return []string{m.styles.HeaderMuted.Render("loading")}
	case m.refreshing:
		if m.options.Motion && m.spinnerFrame >= 2 {
			return []string{m.styles.HeaderInk.Render(spinnerFrames[m.spinnerFrame%len(spinnerFrames)]) +
				m.styles.HeaderMuted.Render(" loading")}
		}
		return []string{m.styles.HeaderMuted.Render("loading")}
	}

	segments := make([]string, 0, 5)
	if fresh := m.freshness(); fresh != "" {
		segments = append(segments, m.styles.HeaderMuted.Render(fresh))
	}
	segments = append(segments,
		render.CountChip(m.styles, m.inFlight(), "in flight", m.styles.ChipMotion),
		render.CountChip(m.styles, m.held(), "held", m.styles.ChipHeld),
	)
	if m.width >= narrowWidth {
		segments = append(segments, render.Chip(fmt.Sprintf("%d records", len(m.tasks)), m.styles.ChipMuted).Render())
	}
	if !m.options.Color {
		segments = append(segments, m.styles.HeaderMuted.Render("mono"))
	}
	return segments
}

func (m Model) footer() string {
	if m.keymap.IsOpen() && !m.keymap.Full() {
		return render.PadRight(m.keymap.Line(m.width), m.width)
	}
	line, _ := m.footerLayout()
	if len(line) == 0 {
		return strings.Repeat(" ", m.width)
	}
	return render.PadRight(m.footerRendered(), m.width)
}

// footerRendered draws the fitted hint line with keycaps in accent ink and
// descriptions muted.
func (m Model) footerRendered() string {
	var builder strings.Builder
	builder.WriteString(" ")
	for i, h := range m.fittedHints() {
		if i > 0 {
			builder.WriteString("  ")
		}
		builder.WriteString(m.styles.Accent.Render(h.keys))
		builder.WriteString(" ")
		builder.WriteString(m.styles.Muted.Render(h.desc))
	}
	return builder.String()
}

// footerHints returns the hints for the current state. Hints are dropped from
// the end when the line does not fit, so the pane toggle stays visible at the
// narrow widths.
func (m Model) footerHints() []hint {
	switch {
	case m.keymap.Full():
		return []hint{
			{keys: "j/k", desc: "scroll"},
			{keys: "pgup/dn", desc: "page"},
			{keys: "esc", desc: "close"},
		}
	case m.finder.IsOpen():
		return []hint{
			{keys: "type", desc: "find"},
			{keys: "↑/↓", desc: "move"},
			{keys: "enter", desc: "open task"},
			{keys: "esc", desc: "close"},
		}
	case m.tree.FilterSheet():
		return []hint{
			{keys: "j/k", desc: "move"},
			{keys: "space", desc: "toggle"},
			{keys: "x", desc: "clear facet"},
			{keys: "h", desc: "back"},
			{keys: "esc", desc: "close"},
		}
	case m.tree.FilterOpen():
		return []hint{
			{keys: "j/k", desc: "facet"},
			{keys: "enter", desc: "open"},
			{keys: "x", desc: "clear all"},
			{keys: "esc", desc: "close"},
		}
	case m.tree.Editing():
		return []hint{
			{keys: "enter", desc: "apply"},
			{keys: "esc", desc: "clear"},
		}
	case m.form.Picking():
		return []hint{
			{keys: "type", desc: "find"},
			{keys: "\u2191/\u2193", desc: "move"},
			{keys: "enter", desc: "choose"},
			{keys: "esc", desc: "close"},
		}
	case m.form.Previewing():
		return []hint{
			{keys: "j/k", desc: "scroll"},
			{keys: "ctrl+p", desc: "write"},
			{keys: "ctrl+s", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.ChecklistFocused():
		return []hint{
			{keys: "tab", desc: "field"},
			{keys: "enter", desc: "newline"},
			{keys: "ctrl+t", desc: "check"},
			{keys: "ctrl+s", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.DescriptionFocused():
		return []hint{
			{keys: "tab", desc: "field"},
			{keys: "enter", desc: "newline"},
			{keys: "ctrl+p", desc: "preview"},
			{keys: "ctrl+s", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.TextareaFocused():
		return []hint{
			{keys: "tab", desc: "field"},
			{keys: "shift+tab", desc: "back"},
			{keys: "enter", desc: "newline"},
			{keys: "ctrl+s", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.OnSelectField():
		return []hint{
			{keys: "space", desc: "pick"},
			{keys: "tab", desc: "field"},
			{keys: "enter", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.Kind() == editor.KindNew || m.form.Kind() == editor.KindEdit:
		return []hint{
			{keys: "tab", desc: "field"},
			{keys: "shift+tab", desc: "back"},
			{keys: "enter", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.Kind() == editor.KindDelete:
		if m.form.DeleteBlocked() {
			return []hint{{keys: "esc", desc: "close"}}
		}
		if m.form.Confirming() {
			return []hint{
				{keys: "enter", desc: "confirm"},
				{keys: "esc", desc: "cancel"},
			}
		}
		return []hint{
			{keys: "enter", desc: "delete"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.Kind() == editor.KindStatus:
		return []hint{
			{keys: "j/k", desc: "status"},
			{keys: "tab", desc: "summary"},
			{keys: "enter", desc: "apply"},
			{keys: "esc", desc: "cancel"},
		}
	}
	if m.projectDrawerOpen() {
		return m.attachmentDrawerHints(false)
	}
	if m.page == PageGlance && m.glance.Modal() {
		hints := make([]hint, 0, 5)
		for _, item := range m.glance.Hints() {
			hints = append(hints, hint{keys: item.Keys, desc: item.Desc})
		}
		return hints
	}
	if !m.loaded || (m.loadErr != nil && m.tree.Len() == 0) {
		return []hint{
			{keys: "q", desc: "quit", action: actionQuit},
			{keys: "r", desc: "refresh", action: actionRefresh},
		}
	}
	if m.page == PageGlance {
		return m.glanceHints()
	}
	if m.page == PageReleases {
		return m.releasesHints()
	}
	if m.drawer.Open() && m.focus == FocusInspector &&
		m.drawer.Kind() == drawer.KindAttachments {
		return m.attachmentDrawerHints(true)
	}
	if m.drawer.Open() && m.focus == FocusInspector {
		if m.drawer.ControlsOpen() {
			return []hint{
				{keys: "j/k", desc: "move"},
				{keys: "enter", desc: "apply"},
				{keys: "esc", desc: "back"},
			}
		}
		if m.drawer.Kind() == drawer.KindQuestions || m.drawer.Kind() == drawer.KindDecisions {
			return []hint{
				{keys: "space", desc: "keys"},
				{keys: "f", desc: "filter"},
				{keys: "s", desc: "sort"},
				{keys: "j/k", desc: "move"},
				{keys: "esc", desc: "close"},
			}
		}
		return []hint{
			{keys: "space", desc: "keys"},
			{keys: "j/k", desc: "move"},
			{keys: "g/G", desc: "ends"},
			{keys: "pgup/dn", desc: "detail"},
			{keys: "esc", desc: "close"},
		}
	}
	paneLabel := "pane"
	if m.narrow() {
		if m.focus == FocusTree {
			paneLabel = "inspector"
		} else {
			paneLabel = "tasks"
		}
	}
	if m.focus == FocusInspector {
		return []hint{
			{keys: "space", desc: "keys"},
			{keys: "?", desc: "all keys"},
			{keys: "tab", desc: paneLabel, action: actionPane},
			{keys: "j/k", desc: "scroll"},
			{keys: "q", desc: "quit", action: actionQuit},
		}
	}
	return []hint{
		{keys: "space", desc: "keys"},
		{keys: "?", desc: "all keys"},
		{keys: "/", desc: "search"},
		{keys: "tab", desc: paneLabel, action: actionPane},
		{keys: "q", desc: "quit", action: actionQuit},
	}
}

// attachmentDrawerHints describes the attachment list or reader. The project
// overlay omits the leader hint because the overlay owns every key.
func (m Model) attachmentDrawerHints(withKeys bool) []hint {
	if m.drawer.Previewing() {
		if m.drawer.ImageMode() {
			return []hint{
				{keys: "o", desc: "system"},
				{keys: "esc", desc: "back"},
			}
		}
		if m.drawer.TOCMode() {
			return []hint{
				{keys: "j/k", desc: "section"},
				{keys: "enter", desc: "read"},
				{keys: "esc", desc: "back"},
			}
		}
		hints := []hint{{keys: "j/k", desc: "scroll"}}
		if m.drawer.HasSections() {
			hints = append(hints,
				hint{keys: "h/l", desc: "section"},
				hint{keys: "t", desc: "contents"},
			)
		} else {
			hints = append(hints, hint{keys: "pgup/dn", desc: "page"})
		}
		return append(hints,
			hint{keys: "o", desc: "system"},
			hint{keys: "esc", desc: "back"},
		)
	}
	hints := make([]hint, 0, 5)
	if withKeys {
		hints = append(hints, hint{keys: "space", desc: "keys"})
	}
	if item, ok := m.drawer.SelectedAttachment(); ok && m.attachmentPreviews(item) {
		hints = append(hints, hint{keys: "enter", desc: "preview"})
	} else if ok {
		hints = append(hints, hint{keys: "enter", desc: "open"})
	}
	return append(hints,
		hint{keys: "o", desc: "system"},
		hint{keys: "j/k", desc: "move"},
		hint{keys: "esc", desc: "close"},
	)
}

// fittedHints drops hints from the end until the line fits the frame.
func (m Model) fittedHints() []hint {
	hints := m.footerHints()
	for len(hints) > 1 {
		line, _ := layoutHints(hints)
		if lipgloss.Width(line) <= m.width {
			return hints
		}
		hints = hints[:len(hints)-1]
	}
	return hints
}

// footerLayout returns the fitted footer line and the cell spans of its
// actionable hints. The line includes the single leading space the footer
// draws.
func (m Model) footerLayout() (string, []hintSpan) {
	if m.keymap.IsOpen() && !m.keymap.Full() {
		return m.keymap.Line(m.width), nil
	}
	line, spans := layoutHints(m.fittedHints())
	if lipgloss.Width(line) > m.width {
		return ansi.Truncate(line, m.width, ""), nil
	}
	return line, spans
}

func layoutHints(hints []hint) (string, []hintSpan) {
	var (
		builder strings.Builder
		spans   []hintSpan
		offset  = 1
	)
	builder.WriteString(" ")
	for i, h := range hints {
		if i > 0 {
			builder.WriteString("  ")
			offset += 2
		}
		text := h.keys + " " + h.desc
		start := offset
		builder.WriteString(text)
		offset += lipgloss.Width(text)
		if h.action != actionNone {
			spans = append(spans, hintSpan{start: start, end: offset, action: h.action})
		}
	}
	return builder.String(), spans
}

// openNewForm shows an empty task form. It returns no command; the mutation
// only runs when the form is submitted.
func (m *Model) openNewForm() tea.Cmd {
	if !m.loaded || !m.project.ID.Valid() {
		return nil
	}
	m.finder.Close()
	m.inspect.SetActionError("")
	m.closeDrawer()
	m.form.OpenNew()
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// openEditForm shows the selected task's editable metadata.
func (m *Model) openEditForm() tea.Cmd {
	selected, ok := m.tree.Selected()
	if !ok {
		return nil
	}
	m.finder.Close()
	m.inspect.SetActionError("")
	m.closeDrawer()
	m.form.OpenEdit(selected)
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// openStatusForm shows the allowed transitions for the selected task and a
// status summary field. A terminal record keeps the drawer and the error line it
// already had.
func (m *Model) openStatusForm() tea.Cmd {
	selected, ok := m.tree.Selected()
	if !ok {
		return nil
	}
	m.finder.Close()
	if err := m.form.OpenStatus(selected); err != nil {
		m.inspect.SetActionError(err.Error())
		return nil
	}
	m.inspect.SetActionError("")
	m.closeDrawer()
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// openDeleteForm shows the guarded deletion card for the selected task. Direct
// children found in the loaded snapshot block the action before the service is
// called; the service remains the final authority.
func (m *Model) openDeleteForm() tea.Cmd {
	selected, ok := m.tree.Selected()
	if !ok {
		return nil
	}
	children := 0
	for _, t := range m.tasks {
		if t.ParentID != nil && *t.ParentID == selected.ID {
			children++
		}
	}
	m.finder.Close()
	m.inspect.SetActionError("")
	m.closeDrawer()
	m.form.OpenDelete(selected, children)
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// claimCmd records the configured self-reported agent identity on the selected
// task. The service decides whether the lifecycle allows it.
func (m *Model) claimCmd() tea.Cmd {
	selected, ok := m.tree.Selected()
	if !ok || m.editor == nil {
		if !ok {
			return nil
		}
		m.inspect.SetActionError("claiming is unavailable")
		return nil
	}
	m.inspect.SetActionError("")
	m.finder.Close()
	m.closeDrawer()
	mutator, ctx, agent := m.editor, m.ctx, m.options.Agent
	created := selected.ID
	return func() tea.Msg {
		claimed, err := mutator.ClaimTask(ctx, task.ClaimInput{TaskID: created, Agent: agent})
		return claimMsg{task: claimed, err: err}
	}
}

// unclaimCmd forcibly clears the selected task's self-reported claim and
// returns it to unassigned. The service rejects finished work.
func (m *Model) unclaimCmd() tea.Cmd {
	selected, ok := m.tree.Selected()
	if !ok || m.editor == nil {
		if !ok {
			return nil
		}
		m.inspect.SetActionError("unclaiming is unavailable")
		return nil
	}
	m.inspect.SetActionError("")
	m.finder.Close()
	m.closeDrawer()
	mutator, ctx := m.editor, m.ctx
	created := selected.ID
	return func() tea.Msg {
		cleared, err := mutator.UnclaimTask(ctx, created)
		return unclaimMsg{task: cleared, err: err}
	}
}
