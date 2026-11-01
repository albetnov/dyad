package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/tui/render"
)

// bodyLines renders the card deck: two cards side by side, or the one card the
// narrow layout can show.
func (m Model) bodyLines() []string {
	if m.narrow() {
		spec, content := m.narrowCard()
		return render.CardLines(m.styles, spec, content)
	}

	leftSpec, leftContent := m.treeCard()
	rightSpec, rightContent := m.inspectorCard()
	left := render.CardLines(m.styles, leftSpec, leftContent)
	right := render.CardLines(m.styles, rightSpec, rightContent)
	lines := make([]string, 0, m.bodyHeight())
	for i := range len(left) {
		lines = append(lines, render.PadRight(left[i], leftSpec.Width)+" "+right[i])
	}
	return lines
}

// treeCard is the task file: rows on the left, the idle meter on the right.
func (m Model) treeCard() (render.CardSpec, []string) {
	spec := render.CardSpec{
		Title:   "TASKS",
		Focused: m.focus == FocusTree,
		Width:   m.treeWidth,
		Height:  m.bodyHeight(),
		Marker:  m.tree.Marker(),
		Right:   m.tree.RailLabel(),
	}
	return spec, m.tree.Content()
}

// inspectorCard is the case file for the selected record, or the form or drawer
// that has taken its place.
func (m Model) inspectorCard() (render.CardSpec, []string) {
	spec := render.CardSpec{
		Focused: m.focus == FocusInspector,
		Width:   m.inspectorWidth(),
		Height:  m.bodyHeight(),
		Marker:  -1,
	}
	switch {
	case m.form.Open():
		spec.Title = m.form.Title()
		spec.Marker = m.form.Marker()
		return spec, m.form.Content()
	case m.drawer.Open():
		spec.Title = m.drawer.Title()
		spec.Marker = m.drawer.Marker()
		if m.drawer.Loaded() {
			spec.Right = fmt.Sprint(m.drawer.Len())
		}
		return spec, m.drawer.Content()
	default:
		selected, ok := m.tree.Selected()
		if ok {
			spec.Title = selected.ID.String() + "  " + selected.Title
		} else {
			spec.Title = "RECORD"
		}
		return spec, m.inspect.Content()
	}
}

// narrowCard is the single card the narrow layout shows. It always follows the
// focus, so the card on screen is the card that owns the keyboard, and it is
// always the double-ruled one.
func (m Model) narrowCard() (render.CardSpec, []string) {
	spec, content := m.inspectorCard()
	if m.focus == FocusTree {
		spec, content = m.treeCard()
	}
	spec.Width = m.width
	spec.Focused = true
	return spec, content
}

// render assembles a full frame of exactly m.height lines: one header bar, the
// card deck, and one hint line.
func (m Model) render() string {
	if m.width == 0 {
		return "loading..."
	}
	if m.tooSmall() {
		return render.Frame(m.tooSmallLines(), m.width, m.height)
	}
	lines := []string{m.header()}
	lines = append(lines, m.bodyLines()...)
	lines = append(lines, m.footer())
	return render.Frame(lines, m.width, m.height)
}

func (m Model) tooSmallLines() []string {
	lines := []string{
		fmt.Sprintf("terminal too small: need %dx%d", minWidth, minHeight),
		fmt.Sprintf("current: %dx%d", m.width, m.height),
		"",
		"resize the window, or press q to quit",
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		pad := max(0, (m.width-lipgloss.Width(line))/2)
		out = append(out, strings.Repeat(" ", pad)+line)
	}
	return out
}

// View renders the shell.
func (m Model) View() tea.View {
	view := tea.View{
		Content:     m.render(),
		AltScreen:   true,
		WindowTitle: "dyad",
	}
	if m.options.Mouse {
		view.MouseMode = tea.MouseModeCellMotion
	}
	return view
}
