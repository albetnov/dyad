package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/render"
)

// bodyLines renders the card deck: two cards side by side, or the one card the
// narrow layout can show. The task modal overlays that deck.
func (m Model) bodyLines() []string {
	if m.form.Modal() {
		return m.modalBody()
	}
	if m.projectDrawerOpen() {
		return m.projectDrawerBody()
	}
	if m.keymap.Full() {
		return m.keymapBody()
	}
	return m.pageBody()
}

// keymapBody centers the key index over the dimmed deck, using the same
// protected-card grammar as the task modal. The desk stays readable around it.
func (m Model) keymapBody() []string {
	deck := m.pageBody()
	width := clamp(m.width-12, 44, 108)
	rows := max(1, min(m.bodyHeight()-2, m.keymap.DesiredRows(width-4)))
	content := m.keymap.Content(width-4, rows)
	spec := render.CardSpec{
		Title:   m.keymap.Title(),
		Focused: true,
		Width:   width,
		Height:  rows + 2,
		Marker:  -1,
		Right:   "esc close",
	}
	card := render.CardLines(m.styles, spec, content)
	top := max(0, (m.bodyHeight()-len(card))/2)
	left := max(0, (m.width-width)/2)
	lines := make([]string, 0, m.bodyHeight())
	for i := range m.bodyHeight() {
		if i < top || i >= top+len(card) {
			lines = append(lines, render.Dim(deck[i]))
			continue
		}
		prefix := render.Dim(ansi.Cut(deck[i], 0, left))
		suffix := render.Dim(ansi.Cut(deck[i], left+width, m.width))
		lines = append(lines, prefix+card[i-top]+suffix)
	}
	return lines
}

// pageBody renders the routed surface without the task modal overlay.
func (m Model) pageBody() []string {
	switch m.page {
	case PageGlance:
		return m.glance.Content()
	case PageReleases:
		return m.releases.Content()
	default:
		return m.deckBody()
	}
}

// deckBody renders the desk: the two cards side by side, or the one card the
// narrow layout can show. The modal draws over this, so it may stay live
// underneath.
func (m Model) deckBody() []string {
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

// modalBody splices the task form over the live desk: the deck keeps the rows
// above and below the card and the columns at its sides, while every cell the
// card covers is replaced by the card itself. The header and footer never move.
func (m Model) modalBody() []string {
	spec := render.CardSpec{
		Title:   m.form.Title(),
		Right:   m.form.ModalRight(),
		Focused: true,
		Width:   m.modalWidth(),
		Height:  m.modalHeight(),
		Marker:  -1,
	}
	return m.overlayCard(spec, m.form.Content())
}

// projectDrawerBody centers the project-file attachment drawer over Glance.
func (m Model) projectDrawerBody() []string {
	spec := render.CardSpec{
		Title:   m.drawer.Title(),
		Right:   m.drawer.RightLabel(),
		Focused: true,
		Width:   m.projectDrawerWidth(),
		Height:  m.projectDrawerHeight(),
		Marker:  m.drawer.Marker(),
	}
	return m.overlayCard(spec, m.drawer.Content())
}

// overlayCard splices a focused card over the live page: the deck keeps the
// rows above and below the card and the columns at its sides, while every cell
// the card covers is replaced by the card itself.
func (m Model) overlayCard(spec render.CardSpec, content []string) []string {
	deck := m.pageBody()
	width, height := spec.Width, spec.Height
	card := render.CardLines(m.styles, spec, content)

	top := max(0, (m.bodyHeight()-height)/2)
	left := max(0, (m.width-width)/2)

	lines := make([]string, 0, m.bodyHeight())
	for i := range m.bodyHeight() {
		if i < top || i >= top+len(card) {
			lines = append(lines, render.Dim(deck[i]))
			continue
		}
		if m.narrow() {
			// One card at a time leaves no room for a readable slice of the deck
			// beside the card, so it sits on a clear ground while the deck stays
			// visible above and below.
			lines = append(lines, strings.Repeat(" ", left)+card[i-top]+
				strings.Repeat(" ", max(0, m.width-left-width)))
			continue
		}
		// A blank cell on each side keeps the card's frame off the deck's cut
		// glyphs; the rest of the desk recedes behind the focused card.
		prefixEnd := max(0, left-1)
		suffixStart := min(m.width, left+width+1)
		prefix := render.Dim(ansi.Cut(deck[i], 0, prefixEnd)) + strings.Repeat(" ", left-prefixEnd)
		suffix := strings.Repeat(" ", max(0, suffixStart-left-width)) +
			render.Dim(ansi.Cut(deck[i], suffixStart, m.width))
		lines = append(lines, prefix+card[i-top]+suffix)
	}
	return lines
}

// deckFocused reports whether the deck card owns the keyboard. While the task
// modal is open it owns it, so no card behind it may render as focused.
func (m Model) deckFocused(f Focus) bool {
	return !m.form.Modal() && m.focus == f
}

// treeCard is the task file: rows on the left, the idle meter on the right.
func (m Model) treeCard() (render.CardSpec, []string) {
	title, right := "TASKS", m.tree.RailLabel()
	if m.tree.FilterOpen() {
		title, right = m.tree.FilterTitle(), m.tree.FilterRight()
	}
	spec := render.CardSpec{
		Title:   title,
		Focused: m.deckFocused(FocusTree),
		Width:   m.treeWidth,
		Height:  m.bodyHeight(),
		Marker:  m.tree.Marker(),
		Right:   right,
	}
	return spec, m.tree.Content()
}

// inspectorCard is the case file for the selected record, or the form or drawer
// that has taken its place.
func (m Model) inspectorCard() (render.CardSpec, []string) {
	spec := render.CardSpec{
		Focused: m.deckFocused(FocusInspector),
		Width:   m.inspectorWidth(),
		Height:  m.bodyHeight(),
		Marker:  -1,
	}
	switch {
	case m.form.Open() && !m.form.Modal():
		spec.Title = m.form.Title()
		spec.Marker = m.form.Marker()
		return spec, m.form.Content()
	case m.finder.IsOpen():
		spec.Title = m.finder.Title()
		spec.Right = m.finder.RightLabel()
		spec.Marker = m.finder.Marker()
		return spec, m.finder.Content()
	case m.drawer.Open():
		spec.Title = m.drawer.Title()
		spec.Marker = m.drawer.Marker()
		spec.Right = m.drawer.RightLabel()
		return spec, m.drawer.Content()
	default:
		selected, ok := m.tree.Selected()
		if ok {
			spec.Title = selected.Number.String() + "  " + selected.Title
		} else {
			spec.Title = "RECORD"
		}
		return spec, m.inspect.Content()
	}
}

// narrowCard is the single card the narrow layout shows. It follows the focus,
// so the card on screen is the card that owns the keyboard; while the modal owns
// it, the card stays rounded behind the form.
func (m Model) narrowCard() (render.CardSpec, []string) {
	spec, content := m.inspectorCard()
	if m.focus == FocusTree {
		spec, content = m.treeCard()
	}
	spec.Width = m.width
	spec.Focused = !m.form.Modal()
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
