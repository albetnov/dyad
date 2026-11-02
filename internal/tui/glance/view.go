package glance

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/render"
)

var barRamp = []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// Content renders the page's card deck as exactly height-2 lines, with any
// open profile modal drawn over it.
func (m *Model) Content() []string {
	lines := m.pageLines()
	if m.modal != modalNone {
		return m.overlayModal(lines)
	}
	return lines
}

// pageLines renders the routed page without a modal overlay.
func (m *Model) pageLines() []string {
	if m.width <= 0 || m.height <= 2 {
		return nil
	}
	body := m.height - 2
	headerRect, listRects, ledgerRect := m.rects()
	headerSpec, headerContent := m.headerCard(headerRect)
	headerLines := render.CardLines(m.styles, headerSpec, headerContent)

	switch m.mode() {
	case modeWide:
		lines := make([]string, 0, body)
		lines = append(lines, headerLines...)
		lines = append(lines, blankLine(m.width))

		leftSpec, leftContent := m.listCard(KindTasks, listRects[KindTasks])
		rightSpec, rightContent := m.listCard(KindQuestions, listRects[KindQuestions])
		left := render.CardLines(m.styles, leftSpec, leftContent)
		right := render.CardLines(m.styles, rightSpec, rightContent)
		lines = append(lines, sideBySide(left, right, listRects[KindTasks].w)...)
		lines = append(lines, blankLine(m.width))

		leftSpec, leftContent = m.listCard(KindReleases, listRects[KindReleases])
		rightSpec, rightContent = m.listCard(KindFiles, listRects[KindFiles])
		left = render.CardLines(m.styles, leftSpec, leftContent)
		right = render.CardLines(m.styles, rightSpec, rightContent)
		lines = append(lines, sideBySide(left, right, listRects[KindReleases].w)...)
		return fit(lines, body)
	case modeCompact, modeNarrow:
		lines := make([]string, 0, body)
		lines = append(lines, headerLines...)
		lines = append(lines, blankLine(m.width))
		spec, content := m.ledgerCard(ledgerRect)
		lines = append(lines, render.CardLines(m.styles, spec, content)...)
		return fit(lines, body)
	default:
		spec, content := m.ledgerCard(ledgerRect)
		return fit(render.CardLines(m.styles, spec, content), body)
	}
}

// headerCard combines the project cover and the intake tally into one card.
// The card is sized by its content; the queues below use the rest of the page.
func (m Model) headerCard(box rect) (render.CardSpec, []string) {
	spec := render.CardSpec{
		Title:  "GLANCE",
		Right:  fmt.Sprintf("14D +%d", m.activity.Total),
		Width:  box.w,
		Height: box.h,
		Marker: -1,
	}
	if m.mode() == modeNarrow {
		return spec, m.coverCardContent(box.w-4, box.h-2)
	}

	contentWidth := max(1, box.w-4)
	contentHeight := max(0, box.h-2)
	if contentHeight == 0 {
		return spec, nil
	}
	leftWidth := m.headerSplit(contentWidth)
	rightWidth := contentWidth - leftWidth - 1
	if rightWidth < 4 {
		leftWidth = max(1, contentWidth/2)
		rightWidth = max(1, contentWidth-leftWidth-1)
	}
	left := m.coverColumn(leftWidth, contentHeight)
	right := m.chartLines(rightWidth, contentHeight)
	return spec, sideBySide(left, right, leftWidth)
}

// coverColumn renders the cover's description and band inside the combined
// card. The band sits on the last row.
func (m Model) coverColumn(width, height int) []string {
	lines := make([]string, 0, height)
	if height >= 2 {
		maxDescription := height - 2
		description := m.clampedDescription(width, maxDescription)
		lines = append(lines, description...)
		for len(lines) < maxDescription {
			lines = append(lines, "")
		}
		lines = append(lines, "")
	}
	lines = append(lines, m.bandLine(width))
	return lines
}

// coverCardContent is the narrow single-column cover with its sparkline.
func (m Model) coverCardContent(width, height int) []string {
	width = max(1, width)
	height = max(0, height)
	if height == 0 {
		return nil
	}
	if height < 3 {
		return []string{m.bandLine(width)}
	}
	maxDescription := height - 3
	description := m.clampedDescription(width, maxDescription)
	lines := make([]string, 0, height)
	lines = append(lines, description...)
	for len(lines) < maxDescription {
		lines = append(lines, "")
	}
	lines = append(lines, "")
	lines = append(lines, m.bandLine(width))
	lines = append(lines, m.sparkline(width))
	return lines
}

func (m Model) clampedDescription(width, limit int) []string {
	if limit <= 0 {
		return nil
	}
	description := m.descriptionLines(width)
	if len(description) == 0 {
		description = []string{m.styles.Muted.Render("no description yet") +
			m.styles.Muted.Render("  ·  ") + m.styles.Accent.Render("e")}
	}
	if len(description) > limit {
		description = description[:limit]
		last := description[limit-1]
		description[limit-1] = ansi.Truncate(last, max(1, width-1), "") + "…"
	}
	return description
}

func (m Model) descriptionLines(width int) []string {
	text := strings.TrimSpace(m.project.Description)
	if text == "" {
		return nil
	}
	if m.descCache.ready && m.descCache.text == text && m.descCache.width == width {
		return m.descCache.lines
	}
	lines, err := render.Markdown(text, width, m.styles.Markdown)
	if err != nil {
		lines = []string{m.styles.Held.Render("! " + err.Error())}
	}
	m.descCache = descriptionCache{text: text, width: width, lines: lines, ready: true}
	return lines
}

func (m Model) bandLine(width int) string {
	spans := []render.Span{
		render.Chip(fmt.Sprintf("OPEN %d", m.band.Open), m.styles.ChipMuted),
		render.Chip(fmt.Sprintf("ACTIVE %d", m.band.Active), m.styles.ChipMotion),
		render.Chip(fmt.Sprintf("HELD %d", m.band.Held), m.styles.ChipHeld),
		render.Chip(fmt.Sprintf("DONE %d", m.band.Done), m.styles.ChipMuted),
	}
	for len(spans) > 2 && spansWidth(spans) > width {
		if len(spans) == 4 {
			spans = spans[:3]
			continue
		}
		spans = spans[1:]
	}
	return render.Spans(width, lipgloss.NewStyle(), spans...)
}

func spansWidth(spans []render.Span) int {
	total := 0
	for i, span := range spans {
		if i > 0 {
			total += 2
		}
		total += lipgloss.Width(span.Text)
	}
	return total
}

func (m Model) chartLines(width, height int) []string {
	barRows := clamp(height-2, 1, 6)
	if height <= 0 {
		return nil
	}
	if height == 1 {
		return []string{m.sparkline(width)}
	}
	if height < barRows+2 {
		barRows = max(1, height-2)
	}

	gap := 1
	barWidth := clamp((width-13)/14, 1, 6)
	if 14*barWidth+13 > width {
		gap = 0
	}
	if 14*barWidth > width {
		barWidth = 1
	}

	lines := make([]string, 0, height)
	for row := range barRows {
		level := barRows - 1 - row
		spans := make([]render.Span, 0, 14*2)
		for day, item := range m.activity.Days {
			glyph, draw := m.barGlyph(item.Count, level, barRows)
			style := m.styles.TileMuted
			if day == len(m.activity.Days)-1 {
				style = m.styles.Ink
			}
			text := strings.Repeat(" ", barWidth)
			if draw {
				text = strings.Repeat(glyph, barWidth)
			}
			spans = append(spans, render.Span{Text: text, Style: style})
			if gap > 0 && day < len(m.activity.Days)-1 {
				spans = append(spans, render.Span{Text: " "})
			}
		}
		lines = append(lines, render.Spans(width, lipgloss.NewStyle(), spans...))
	}

	barTotal := 14*barWidth + 13*gap
	axisWidth := min(width, max(1, barTotal))
	axis := render.Spans(axisWidth, lipgloss.NewStyle(),
		render.Span{Text: "13d", Style: m.styles.Muted},
	)
	if room := axisWidth - 3 - lipgloss.Width("today"); room > 0 {
		axis = render.Spans(axisWidth, lipgloss.NewStyle(),
			render.Span{Text: "13d", Style: m.styles.Muted},
			render.Span{Text: strings.Repeat(" ", room), Style: lipgloss.NewStyle()},
			render.Span{Text: "today", Style: m.styles.Muted},
		)
	}
	lines = append(lines, render.PadRight(axis, width))

	caption := fmt.Sprintf("%d new · peak %d/day", m.activity.Total, m.activity.Peak)
	if width >= 50 {
		caption += fmt.Sprintf(" · %d tasks %d asks %d files %d releases",
			m.activity.Tasks, m.activity.Questions, m.activity.Attachments, m.activity.Releases)
	}
	if m.activity.Total == 0 {
		caption = "nothing new in 14 days"
	}
	lines = append(lines, m.styles.Muted.Render(ansi.Truncate(caption, width, "...")))
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:height]
}

// barGlyph returns the cell for one day at a vertical level. The ramp draws
// only the fractional top cell; full cells stay solid.
func (m Model) barGlyph(count, level, barRows int) (string, bool) {
	if count <= 0 || m.activity.Peak <= 0 {
		return "", false
	}
	scaled := (count*barRows*8 + m.activity.Peak - 1) / m.activity.Peak
	if scaled == 0 {
		scaled = 1
	}
	full := scaled / 8
	part := scaled % 8
	switch {
	case level < full:
		return "█", true
	case level == full && part > 0:
		return barRamp[part-1], true
	default:
		return "", false
	}
}

func (m Model) sparkline(width int) string {
	if m.activity.Peak <= 0 {
		return m.styles.Muted.Render("nothing new in 14 days")
	}
	glyphs := make([]string, 0, len(m.activity.Days))
	for day, item := range m.activity.Days {
		scaled := (item.Count*8 + m.activity.Peak - 1) / m.activity.Peak
		scaled = clamp(scaled, 0, 8)
		glyph := " "
		if scaled > 0 {
			glyph = barRamp[scaled-1]
		}
		style := m.styles.TileMuted
		if day == len(m.activity.Days)-1 {
			style = m.styles.Ink
		}
		glyphs = append(glyphs, style.Render(glyph))
	}
	return render.Spans(width, lipgloss.NewStyle(),
		render.Span{Text: strings.Join(glyphs, ""), Style: lipgloss.NewStyle()},
	)
}

func (m Model) listCard(kind Kind, box rect) (render.CardSpec, []string) {
	focused := m.ActiveCard(kind)
	spec := render.CardSpec{
		Title:   kind.Title(),
		Right:   fmt.Sprint(m.length(kind)),
		Focused: focused,
		Width:   box.w,
		Height:  box.h,
		Marker:  -1,
	}
	width := max(1, box.w-4)
	rows := m.listRows(box.h)
	start := m.start(kind, rows)
	if m.listHasRows(kind) {
		spec.Marker = m.marker(kind, start, rows)
	}
	return spec, m.listContent(kind, width, rows, start)
}

func (m Model) ledgerCard(box rect) (render.CardSpec, []string) {
	width := max(1, box.w-4)
	height := max(0, box.h-2)
	spec := render.CardSpec{
		Title:   "LEDGER",
		Right:   fmt.Sprint(m.length(m.focus)),
		Focused: m.active,
		Width:   box.w,
		Height:  box.h,
		Marker:  -1,
	}
	if m.mode() == modeFloor {
		spec.Right = fmt.Sprintf("14D +%d", m.activity.Total)
	}

	content := []string{m.tabLine(width)}
	rows := max(1, height-1)
	start := m.start(m.focus, rows)
	if m.listHasRows(m.focus) {
		if marker := m.marker(m.focus, start, rows); marker >= 0 {
			spec.Marker = marker + 1
		}
	}
	content = append(content, m.listContent(m.focus, width, rows, start)...)
	return spec, content
}

func (m Model) tabLine(width int) string {
	active := m.styles.Accent.Underline(true)
	spans := make([]render.Span, 0, kindCount*2)
	for kind := Kind(0); kind < kindCount; kind++ {
		if kind > 0 {
			spans = append(spans, render.Span{Text: "  "})
		}
		style := m.styles.Muted
		if kind == m.focus && m.active {
			style = active
		}
		spans = append(spans, render.Span{
			Text:  fmt.Sprintf("%s %d", kind.Tab(), m.length(kind)),
			Style: style,
		})
	}
	return render.Spans(width, lipgloss.NewStyle(), spans...)
}

func (m Model) listHasRows(kind Kind) bool {
	switch kind {
	case KindQuestions, KindReleases:
		return m.catalogLoaded && m.catalogErr == nil && m.length(kind) > 0
	case KindFiles:
		return m.filesLoaded && m.filesErr == nil && m.length(kind) > 0
	default:
		return m.ledgerLoaded && m.length(kind) > 0
	}
}

func (m Model) listContent(kind Kind, width, rows, start int) []string {
	content := make([]string, 0, rows)
	switch kind {
	case KindTasks:
		if !m.ledgerLoaded {
			return []string{m.styles.Muted.Render("loading")}
		}
	case KindFiles:
		if !m.filesLoaded {
			return []string{m.styles.Muted.Render("loading")}
		}
		if m.filesErr != nil {
			return []string{m.styles.Held.Render("! " + m.filesErr.Error())}
		}
	default:
		if !m.catalogLoaded {
			return []string{m.styles.Muted.Render("loading")}
		}
		if m.catalogErr != nil {
			return []string{m.styles.Held.Render("! " + m.catalogErr.Error())}
		}
	}

	length := m.length(kind)
	if length == 0 {
		return []string{m.styles.Muted.Render(m.emptyText(kind))}
	}
	selected := m.index[kind]
	for row := range rows {
		index := start + row
		if index >= length {
			content = append(content, "")
			continue
		}
		base := lipgloss.NewStyle()
		if m.active && m.focus == kind && index == selected {
			base = m.styles.SelectedRow
		}
		content = append(content, m.row(kind, index, width, base))
	}
	return content
}

func (m Model) emptyText(kind Kind) string {
	switch kind {
	case KindQuestions:
		return "no open questions"
	case KindReleases:
		return "no releases · declare with dyad release declare"
	case KindFiles:
		return "no files yet · a add"
	default:
		return "no open tasks · a new"
	}
}

func (m Model) row(kind Kind, index, width int, base lipgloss.Style) string {
	switch kind {
	case KindQuestions:
		item := m.rankedQuestions[index]
		return rowWithChip(width, base, render.PriorityChip(m.styles, item.Priority),
			render.Span{Text: paddedID(item.Number.String(), m.idWidth(kind)), Style: m.styles.Muted},
			render.Span{Text: "  " + item.Question},
		)
	case KindReleases:
		item := m.rankedReleases[index]
		chip := render.ReleaseChip(m.styles, item.Release.Status)
		if len(item.Blockers) > 0 {
			chip = render.Chip("BLOCKED", m.styles.ChipHeld)
		}
		title := strings.TrimSpace(item.Release.VersionTag + "  " + item.Release.Name)
		return rowWithChip(width, base, chip,
			render.Span{Text: paddedID(item.Release.Number.String(), m.idWidth(kind)), Style: m.styles.Muted},
			render.Span{Text: "  " + title},
		)
	case KindFiles:
		item := m.rankedAttachments[index]
		owner := "PROJ"
		if item.TaskNumber != nil {
			owner = item.TaskNumber.String()
		}
		right := owner + "  " + ageLabel(m.now().Sub(item.CreatedAt))
		return rowWithRight(width, base, right, m.styles.TileMuted,
			render.Span{Text: paddedID(item.ID.String(), m.idWidth(kind)), Style: m.styles.Muted},
			render.Span{Text: "  " + item.Filename},
		)
	default:
		item := m.rankedTasks[index]
		return rowWithChip(width, base, render.StatusChip(m.styles, item.Status),
			render.Span{Text: paddedID(item.Number.String(), m.idWidth(kind)), Style: m.styles.Muted},
			render.Span{Text: "  " + item.Title},
		)
	}
}

func (m Model) idWidth(kind Kind) int {
	width := 5
	switch kind {
	case KindQuestions:
		for _, item := range m.rankedQuestions {
			width = max(width, lipgloss.Width(item.Number.String()))
		}
	case KindReleases:
		for _, item := range m.rankedReleases {
			width = max(width, lipgloss.Width(item.Release.Number.String()))
		}
	case KindFiles:
		for _, item := range m.rankedAttachments {
			width = max(width, lipgloss.Width(item.ID.String()))
		}
	default:
		for _, item := range m.rankedTasks {
			width = max(width, lipgloss.Width(item.Number.String()))
		}
	}
	return width
}

// ageLabel is a quiet whole-unit age for a stored file.
func ageLabel(age time.Duration) string {
	switch {
	case age < time.Minute:
		return "now"
	case age < time.Hour:
		return fmt.Sprintf("%dm", int(age.Minutes()))
	case age < 24*time.Hour:
		return fmt.Sprintf("%dh", int(age.Hours()))
	default:
		return fmt.Sprintf("%dd", int(age.Hours())/24)
	}
}

func paddedID(id string, width int) string {
	return fmt.Sprintf("%-*s", width, id)
}

func rowWithChip(width int, base lipgloss.Style, chip render.Span, parts ...render.Span) string {
	chipWidth := lipgloss.Width(chip.Text)
	leftWidth := width - chipWidth - 2
	if leftWidth < 1 {
		return render.Spans(width, base, parts...)
	}
	return render.Spans(leftWidth, base, parts...) + base.Render("  ") +
		chip.Style.Inherit(base).Render(chip.Text)
}

func rowWithRight(width int, base lipgloss.Style, right string, rightStyle lipgloss.Style, parts ...render.Span) string {
	rightStyle = rightStyle.Inherit(base)
	rightWidth := lipgloss.Width(right)
	leftWidth := width - rightWidth - 2
	if leftWidth < 1 {
		return render.Spans(width, base, parts...)
	}
	return render.Spans(leftWidth, base, parts...) + base.Render("  ") + rightStyle.Render(right)
}

func sideBySide(left, right []string, leftWidth int) []string {
	height := max(len(left), len(right))
	lines := make([]string, 0, height)
	for i := range height {
		line := ""
		if i < len(left) {
			line = left[i]
		}
		line = render.PadRight(line, leftWidth) + " "
		if i < len(right) {
			line += right[i]
		}
		lines = append(lines, line)
	}
	return lines
}

func blankLine(width int) string {
	return strings.Repeat(" ", max(0, width))
}

func fit(lines []string, height int) []string {
	if len(lines) > height {
		return lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
}

// Hit maps a body-relative cell to a queue. tab reports the constrained tab
// strip; index is the visible row index in the queue, already offset.
func (m Model) Hit(x, y int) (kind Kind, index int, tab bool, ok bool) {
	_, lists, ledger := m.rects()
	if m.mode() == modeWide {
		for candidate := Kind(0); candidate < kindCount; candidate++ {
			box := lists[candidate]
			if !inside(box, x, y) {
				continue
			}
			row := y - box.y - 1
			rows := m.listRows(box.h)
			if row < 0 || row >= rows {
				return candidate, 0, false, false
			}
			start := m.start(candidate, rows)
			return candidate, start + row, false, true
		}
		return 0, 0, false, false
	}

	if !inside(ledger, x, y) {
		return 0, 0, false, false
	}
	row := y - ledger.y - 1
	if row == 0 {
		if candidate, found := m.tabAt(x - ledger.x - 2); found {
			return candidate, 0, true, true
		}
		return 0, 0, false, false
	}
	listRow := row - 1
	rows := max(1, ledger.h-3)
	if listRow < 0 || listRow >= rows {
		return 0, 0, false, false
	}
	start := m.start(m.focus, rows)
	return m.focus, start + listRow, false, true
}

func (m Model) tabAt(column int) (Kind, bool) {
	cursor := 0
	for kind := Kind(0); kind < kindCount; kind++ {
		label := fmt.Sprintf("%s %d", kind.Tab(), m.length(kind))
		labelWidth := lipgloss.Width(label)
		if column >= cursor && column < cursor+labelWidth {
			return kind, true
		}
		cursor += labelWidth + 2
	}
	return 0, false
}

func inside(box rect, x, y int) bool {
	return x >= box.x && x < box.x+box.w && y >= box.y && y < box.y+box.h
}

// FocusKind gives the keyboard to one queue.
func (m *Model) FocusKind(kind Kind) {
	m.focus = kind
}
