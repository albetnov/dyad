// Package releases renders the project's release register and the selected
// milestone's case file, including the guarded cut.
package releases

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/render"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// Model owns the release register, the selected detail, and the forced-cut
// arming state.
type Model struct {
	styles theme.Styles
	keys   keys.Map

	releases []release.Detail
	tasks    []task.Task

	index  int
	detail int

	focus bool // the register owns the keyboard

	loaded bool
	err    error
	armed  bool

	width, rows int
}

// New builds an empty release page.
func New(styles theme.Styles, binds keys.Map) Model {
	return Model{styles: styles, keys: binds, width: 1, rows: 1}
}

// SetStyles swaps the tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// SetGeometry sets the page's width and body rows.
func (m *Model) SetGeometry(width, rows int) {
	m.width = width
	m.rows = rows
	m.ensureVisible()
}

// SetFocus records whether the register owns the keyboard.
func (m *Model) SetFocus(focused bool) {
	m.focus = focused
	m.ensureVisible()
}

// SetTasks replaces the task snapshot used by a release's work set.
func (m *Model) SetTasks(tasks []task.Task) {
	m.tasks = tasks
}

// SetRecords replaces the register, keeping the selected release when it still
// exists. Planned milestones sort before cut ones, then by ID.
func (m *Model) SetRecords(items []release.Detail, err error) {
	selected := core.ReleaseID(0)
	if current, ok := m.Selected(); ok {
		selected = current.Release.ID
	}
	m.loaded = true
	m.err = err
	if err != nil {
		m.releases = nil
		m.armed = false
		return
	}
	m.releases = append([]release.Detail(nil), items...)
	for i := 1; i < len(m.releases); i++ {
		for j := i; j > 0 && less(m.releases[j], m.releases[j-1]); j-- {
			m.releases[j], m.releases[j-1] = m.releases[j-1], m.releases[j]
		}
	}
	m.armed = false
	m.index = clamp(m.index, 0, max(0, len(m.releases)-1))
	if selected.Valid() {
		for index, item := range m.releases {
			if item.Release.ID == selected {
				m.index = index
				break
			}
		}
	}
	m.detail = 0
	m.ensureVisible()
}

func less(a, b release.Detail) bool {
	if a.Release.Status != b.Release.Status {
		return a.Release.Status == release.StatusPlanned
	}
	return a.Release.ID < b.Release.ID
}

// Loaded reports whether the register has an answer.
func (m *Model) Loaded() bool {
	return m.loaded
}

// SetError keeps a reload failure in the detail card.
func (m *Model) SetError(err error) {
	m.loaded = true
	m.err = err
}

// Len is the number of releases.
func (m *Model) Len() int {
	return len(m.releases)
}

// Move changes the selected release and disarms a forced cut.
func (m *Model) Move(delta int) bool {
	if len(m.releases) == 0 {
		return false
	}
	next := clamp(m.index+delta, 0, len(m.releases)-1)
	if next == m.index {
		return false
	}
	m.index = next
	m.detail = 0
	m.armed = false
	m.ensureVisible()
	return true
}

// ScrollDetail moves the detail window.
func (m *Model) ScrollDetail(delta int) {
	m.detail = max(0, m.detail+delta)
}

// Selected returns the selected release.
func (m *Model) Selected() (release.Detail, bool) {
	if m.index < 0 || m.index >= len(m.releases) {
		return release.Detail{}, false
	}
	return m.releases[m.index], true
}

// SelectIndex focuses one register row.
func (m *Model) SelectIndex(index int) bool {
	if index < 0 || index >= len(m.releases) {
		return false
	}
	if index == m.index {
		return false
	}
	m.index = index
	m.detail = 0
	m.armed = false
	m.ensureVisible()
	return true
}

// SelectID focuses one release when it is in the register.
func (m *Model) SelectID(id core.ReleaseID) bool {
	for index, item := range m.releases {
		if item.Release.ID == id {
			m.index = index
			m.detail = 0
			m.armed = false
			m.ensureVisible()
			return true
		}
	}
	return false
}

// CutArmed reports whether a forced cut waits for its confirming Enter.
func (m *Model) CutArmed() bool {
	return m.armed
}

// SetCutArmed records the forced-cut confirmation state.
func (m *Model) SetCutArmed(armed bool) {
	m.armed = armed
}

// Content renders the two-card page, or the one card the narrow shell shows.
func (m *Model) Content() []string {
	if m.width <= 0 || m.rows <= 0 {
		return nil
	}
	listWidth, detailWidth := m.columnWidths()
	if m.width < 80 {
		if m.focus {
			spec, content := m.listCard(m.width)
			return render.CardLines(m.styles, spec, content)
		}
		spec, content := m.detailCard(m.width)
		return render.CardLines(m.styles, spec, content)
	}

	listSpec, listContent := m.listCard(listWidth)
	detailSpec, detailContent := m.detailCard(detailWidth)
	left := render.CardLines(m.styles, listSpec, listContent)
	right := render.CardLines(m.styles, detailSpec, detailContent)
	lines := make([]string, 0, len(left))
	for i := range left {
		lines = append(lines, render.PadRight(left[i], listWidth)+" "+right[i])
	}
	return lines
}

func (m *Model) columnWidths() (int, int) {
	if m.width < 80 {
		return m.width, m.width
	}
	list := clamp(m.width*40/100, 36, 56)
	return list, m.width - list - 1
}

func (m *Model) listCard(width int) (render.CardSpec, []string) {
	focused := m.focus
	spec := render.CardSpec{
		Title:   "RELEASES",
		Right:   fmt.Sprint(len(m.releases)),
		Focused: focused,
		Width:   width,
		Height:  m.rows,
		Marker:  -1,
	}
	contentWidth := max(1, width-4)
	rows := m.visibleRows()

	if !m.loaded {
		return spec, []string{m.styles.Muted.Render("loading")}
	}
	if len(m.releases) == 0 {
		lines := []string{m.styles.Ink.Render("No releases declared."), ""}
		for _, line := range render.Wrap("dyad release declare --name NAME --version TAG", contentWidth) {
			lines = append(lines, m.styles.Muted.Render(line))
		}
		return spec, lines
	}

	start := m.start(rows)
	if focused {
		spec.Marker = m.index - start
	}
	content := make([]string, 0, rows)
	for row := range rows {
		index := start + row
		if index >= len(m.releases) {
			content = append(content, "")
			continue
		}
		base := lipgloss.NewStyle()
		if focused && index == m.index {
			base = m.styles.SelectedRow
		}
		content = append(content, m.releaseRow(contentWidth, base, m.releases[index]))
	}
	return spec, content
}

func (m *Model) releaseRow(width int, base lipgloss.Style, item release.Detail) string {
	chip := render.ReleaseChip(m.styles, item.Release.Status)
	if len(item.Blockers) > 0 {
		chip = render.Chip("BLOCKED", m.styles.ChipHeld)
	}
	title := item.Release.Name
	if width >= 40 {
		title = strings.TrimSpace(item.Release.VersionTag + "  " + item.Release.Name)
	}
	id := fmt.Sprintf("%-*s", m.idWidth(), item.Release.Number.String())
	left := render.Spans(width-lipgloss.Width(chip.Text)-2, base,
		render.Span{Text: id, Style: m.styles.Muted},
		render.Span{Text: "  " + title},
	)
	return left + base.Render("  ") + chip.Style.Inherit(base).Render(chip.Text)
}

func (m *Model) detailCard(width int) (render.CardSpec, []string) {
	spec := render.CardSpec{
		Title:   "RELEASE",
		Width:   width,
		Height:  m.rows,
		Focused: !m.focus,
		Marker:  -1,
	}
	if m.err != nil {
		return spec, []string{m.styles.Held.Render("! " + m.err.Error())}
	}
	item, ok := m.Selected()
	if !ok {
		return spec, []string{m.styles.Muted.Render("Select a release.")}
	}
	spec.Title = item.Release.Number.String() + "  " + item.Release.Name
	lines := m.detailLines(item, max(1, width-4))
	return spec, m.window(lines, m.visibleRows())
}

func (m *Model) detailLines(item release.Detail, width int) []string {
	r := item.Release
	lines := make([]string, 0, 24)
	lines = append(lines, detailStampValue(m.styles, "STATUS", render.ReleaseChip(m.styles, r.Status), r.VersionTag))
	if r.Forced {
		lines = append(lines, detailStamp(m.styles, "OVERRIDE", render.Chip("FORCED", m.styles.ChipAccent)))
	}

	switch {
	case r.Status == release.StatusCut:
		lines = append(lines, m.styles.Muted.Render("Cut recorded."))
	case len(item.Blockers) > 0 && m.armed:
		lines = append(lines, m.styles.Held.Render("Forced cut armed. Enter again to cut."))
	case len(item.Blockers) > 0:
		lines = append(lines, m.styles.Held.Render("Blocked. Enter arms a forced cut."))
	default:
		lines = append(lines, m.styles.Accent.Render("Ready. Enter cuts."))
	}

	if len(item.Blockers) > 0 {
		lines = append(lines, m.styles.Muted.Render("BLOCKERS"))
		for _, blocker := range item.Blockers {
			for i, line := range render.Wrap(blocker.QuestionID.String()+"  "+blocker.Question, max(1, width-2)) {
				if i == 0 {
					lines = append(lines, "  "+m.styles.Held.Render(line))
					continue
				}
				lines = append(lines, "  "+line)
			}
		}
	} else if r.Status == release.StatusPlanned {
		lines = append(lines, detailText(m.styles, "BLOCKERS", "none", width)...)
	}

	assigned := m.releaseTasks(r.ID)
	if len(assigned) > 0 {
		lines = append(lines, m.styles.Muted.Render("TASKS"))
		idWidth := 0
		for _, item := range assigned {
			idWidth = max(idWidth, len(item.Number.String()))
		}
		for _, item := range assigned {
			lines = append(lines, fmt.Sprintf("  %-*s  %s  %s",
				idWidth, item.Number.String(), item.Title, m.styles.Muted.Render(item.Status.String())))
		}
	} else {
		lines = append(lines, detailText(m.styles, "TASKS", "none", width)...)
	}

	lines = append(lines, detailText(m.styles, "COMMIT", r.GitCommit, width)...)
	lines = append(lines, detailText(m.styles, "TAG", r.GitTag, width)...)
	lines = append(lines, detailText(m.styles, "REMOTE", r.GitRemoteURL, width)...)
	if r.CutAt != nil {
		lines = append(lines, detailText(m.styles, "CUT", r.CutAt.UTC().Format("2006-01-02 15:04"), width)...)
	}
	return lines
}

func (m *Model) releaseTasks(id core.ReleaseID) []task.Task {
	tasks := make([]task.Task, 0)
	for _, item := range m.tasks {
		if item.ReleaseID != nil && *item.ReleaseID == id {
			tasks = append(tasks, item)
		}
	}
	return tasks
}

func (m *Model) window(lines []string, rows int) []string {
	if len(lines) <= rows {
		return lines
	}
	start := clamp(m.detail, 0, len(lines)-rows)
	return lines[start : start+rows]
}

func (m *Model) visibleRows() int {
	return max(1, m.rows-2)
}

func (m *Model) start(rows int) int {
	if len(m.releases) <= rows {
		return 0
	}
	start := m.index - rows/2
	return clamp(start, 0, len(m.releases)-rows)
}

func (m *Model) idWidth() int {
	width := 5
	for _, item := range m.releases {
		width = max(width, len(item.Release.Number.String()))
	}
	return width
}

func (m *Model) ensureVisible() {
	m.index = clamp(m.index, 0, max(0, len(m.releases)-1))
}

// DetailMaxScroll is the largest detail offset for the current card.
func (m *Model) DetailMaxScroll() int {
	item, ok := m.Selected()
	if !ok {
		return 0
	}
	_, width := m.columnWidths()
	lines := m.detailLines(item, max(1, width-4))
	return max(0, len(lines)-m.visibleRows())
}

// Hit maps a body-relative cell to the register or the detail.
func (m *Model) Hit(x, y int) (row int, list bool, ok bool) {
	listWidth, _ := m.columnWidths()
	detailX := listWidth + 1
	if m.width < 80 {
		if !m.focus {
			return -1, false, true
		}
		row = y - 1
		if row < 0 || row >= m.visibleRows() {
			return -1, false, false
		}
		return m.start(m.visibleRows()) + row, true, true
	}
	if x < listWidth {
		row = y - 1
		if row < 0 || row >= m.visibleRows() {
			return -1, false, false
		}
		return m.start(m.visibleRows()) + row, true, true
	}
	if x >= detailX {
		return -1, false, true
	}
	return -1, false, false
}

func detailStamp(styles theme.Styles, label string, chip render.Span) string {
	return styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, label)) + "  " + chip.Render()
}

func detailStampValue(styles theme.Styles, label string, chip render.Span, value string) string {
	line := detailStamp(styles, label, chip)
	if strings.TrimSpace(value) == "" {
		return line
	}
	return line + "  " + styles.Muted.Render(value)
}

func detailText(styles theme.Styles, label, value string, width int) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	valueWidth := max(1, width-render.LabelWidth-2)
	wrapped := render.Wrap(value, valueWidth)
	lines := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, label))+"  "+line)
			continue
		}
		lines = append(lines, strings.Repeat(" ", render.LabelWidth+2)+line)
	}
	return lines
}

func clamp(value, low, high int) int {
	if high < low {
		return low
	}
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
