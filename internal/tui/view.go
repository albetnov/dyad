package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	xansi "github.com/charmbracelet/x/ansi"
)

const (
	minWidth  = 60
	minHeight = 12
)

func (m Model) View() tea.View {
	return tea.View{Content: m.render(), AltScreen: true, WindowTitle: "dyad"}
}

func (m Model) render() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		line := fmt.Sprintf("Dyad needs a terminal of at least %dx%d; current size is %dx%d.", minWidth, minHeight, m.width, m.height)
		return centerLine(line, m.width)
	}
	bodyRows := m.height - 2
	lines := make([]string, 0, m.height)
	lines = append(lines, m.header())
	body := m.body(bodyRows)
	if len(body) > bodyRows {
		body = body[:bodyRows]
	}
	for len(body) < bodyRows {
		body = append(body, "")
	}
	lines = append(lines, body...)
	lines = append(lines, m.footer())
	return strings.Join(lines, "\n")
}

func (m Model) header() string {
	repository := filepath.Base(m.data.Snapshot.Report.Root)
	if repository == "." || repository == string(filepath.Separator) || repository == "" {
		repository = "workspace"
	}
	left := m.styles.header.Render(" ") + m.styles.headerName.Render("Dyad") + m.styles.header.Render(" / ") + m.styles.header.Render(repository)
	state := "SOURCE CURRENT"
	if !m.data.Snapshot.Report.Valid && !m.loading {
		state = "INVALID"
	}
	if m.loading {
		state = "loading"
	}
	if m.data.CoordinatorErr != nil {
		state += " · COORDINATION UNAVAILABLE"
	} else if m.data.Readiness != nil {
		state += " · COORDINATION READY"
	}
	if m.data.IndexErr != "" || m.data.Index != nil && m.data.Index.Stale {
		state += " · INDEX STALE"
	}
	right := m.styles.headerMuted.Render(state)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap >= 1 {
		return left + m.styles.header.Render(strings.Repeat(" ", gap)) + right
	}
	available := max(1, m.width-lipgloss.Width(left)-1)
	short := xansi.Truncate(right, available, "…")
	return left + m.styles.header.Render(" ") + short
}

func (m Model) footer() string {
	var hints string
	if m.confirm != nil {
		hints = "enter confirm  esc cancel"
	} else {
		switch m.page {
		case pageGlance:
			hints = "1 glance  2 docket  enter open  / search  d decisions  ! diagnostics  ? keys  q quit"
			if len(m.glanceDashboard().attentionItems) > 0 {
				hints = "1 glance  2 docket  enter open  tab attention  / search  d decisions  ! diagnostics  ? keys  q quit"
			}
			if m.focusAttention {
				hints = "tab ready  j/k move  enter open  1 glance  2 docket  ? keys  q quit"
			}
		case pageTask:
			hints = "j/k scroll  a actions  c claim  h renew  u release  x complete  esc back"
			if m.width < 88 {
				hints += "  tab docket"
			}
			if task, ok := m.selectedTask(); ok && task.RevisionChanged {
				hints = "j/k scroll  a actions  e accept reviewed edit  esc back"
			}
		case pageDocket:
			hints = "j/k move  space fold  enter inspect  c claim  1 glance  / search  ? keys  q quit"
			if m.width < 88 {
				hints = "j/k move  space fold  tab detail  enter inspect  1 glance  / search  ? keys  q quit"
			}
		case pageDecisions, pageDecision:
			hints = "j/k move  enter inspect  2 docket  1 glance  / search  esc back  q quit"
		case pageDiagnostics:
			hints = "j/k move  r refresh  2 docket  1 glance  ? keys  q quit"
		case pageSearch:
			hints = "type query  enter search/open  ↑/↓ move  esc back  q quit"
		case pageActions:
			hints = "j/k move  enter choose  esc back"
		case pageHelp:
			hints = "esc close"
		}
	}
	if m.busy {
		hints = "working…  " + hints
	}
	if m.message != "" && m.confirm == nil {
		hints = m.message + "  ·  " + hints
	}
	text := xansi.Truncate(hints, m.width, "…")
	return m.styles.muted.Render(pad(text, m.width))
}

func (m Model) body(height int) []string {
	if m.confirm != nil {
		lines := []string{"", m.confirm.body, "", "ENTER confirm  ·  ESC cancel"}
		return m.centerCard(m.confirm.title, lines, height, true)
	}
	if m.loadError != "" {
		return m.centerCard("WORKSPACE ERROR", []string{m.loadError, "", "r refresh  ·  q quit"}, height, true)
	}
	if m.loading {
		return m.centerCard("GLANCE", []string{"Reading the current workspace…"}, height, false)
	}
	switch m.page {
	case pageGlance:
		return m.glanceBody(height)
	case pageDocket:
		return m.docketBody(height)
	case pageTask:
		return m.detailBody(height, true)
	case pageDecisions:
		return m.decisionsBody(height, false)
	case pageDecision:
		return m.detailBody(height, false)
	case pageDiagnostics:
		return m.diagnosticsBody(height)
	case pageSearch:
		return m.searchBody(height)
	case pageActions:
		return m.actionsBody(height)
	case pageHelp:
		return m.helpBody(height)
	default:
		return nil
	}
}

// glanceDashboard is the assembled Glance dashboard model: every rail
// panel derived once from the snapshot (and injected clock) at a
// given terminal width. Rendering reads it purely; it is rebuilt on
// load, resize, and background-colour changes.
type glanceDashboard struct {
	segments       []bandSegment
	labels         []string
	attentionItems []attentionItem
	faults         []string
	questions      []string
	activity       []string
	health         []string
}

// attentionItem is one focusable ATTENTION row: a blocked task or a
// critical question. Fault lines are display-only and never focusable.
type attentionItem struct {
	task     *Task
	question *document.Document
}

// glanceRailWidth is the content width the rail panels render at in
// the current layout: the 45% column at wide sizes, full width below.
func (m Model) glanceRailWidth() int {
	if m.width >= 80 {
		return max(1, m.width*45/100-4)
	}
	return max(1, m.width-4)
}

func (m Model) buildGlanceDashboard() glanceDashboard {
	segments := m.glanceSegments()
	total := 0
	labels := make([]string, len(segments))
	for _, segment := range segments {
		total += segment.count
	}
	for i, segment := range segments {
		labels[i] = bandLabel(segment.count, total)
	}
	width := m.glanceRailWidth()
	return glanceDashboard{
		segments:       segments,
		labels:         labels,
		attentionItems: m.glanceAttentionItems(),
		faults:         m.glanceFaultLines(),
		questions:      m.glanceQuestionLines(false),
		activity:       m.glanceActivityLines(width),
		health:         m.glanceHealthLines(width),
	}
}

// glanceDashboard returns the cached dashboard model when it was built
// for the current width, otherwise a freshly built one (direct renders
// in tests bypass Update, which is where the cache is populated).
func (m Model) glanceDashboard() glanceDashboard {
	if m.dashboard != nil && m.dashboardW == m.width {
		return *m.dashboard
	}
	return m.buildGlanceDashboard()
}

// glanceBody renders the dashboard: a full-width GLANCE band header
// card on top, then the OVERVIEW rail and READY TASKS hero side by
// side at wide sizes, or stacked below 80 columns. At the floor the
// band card drops its legend row.
func (m Model) glanceBody(height int) []string {
	bandH := 4
	if height <= 10 {
		bandH = 3
	}
	band := m.card("GLANCE", m.width, bandH, true, m.glanceBand(m.width-4))
	below := height - bandH
	var rest []string
	if m.width >= 80 {
		leftWidth := m.width * 45 / 100
		rightWidth := m.width - leftWidth - 1
		left := m.card("OVERVIEW", leftWidth, below, false, m.glanceRailLines(leftWidth-4, below-2))
		right := m.card("READY TASKS", rightWidth, below, false, m.readyHeroLines(rightWidth-4, below-2))
		rest = joinColumns(left, right, leftWidth)
	} else {
		rest = m.card("OVERVIEW", m.width, below, false, m.glanceStackLines(m.width-4, below-2))
	}
	return append(band, rest...)
}

// glanceRailLines renders the wide OVERVIEW rail from the dashboard
// model: attention, remaining open questions, and the activity tally,
// with the health strip pinned to the bottom of the card.
func (m Model) glanceRailLines(width, capacity int) []string {
	dash := m.glanceDashboard()
	health := dash.health

	lines := []string{}
	room := max(0, capacity-len(health))
	lines = append(lines, m.glanceRailSection("ATTENTION", m.attentionDisplayLines(width, dash), &room)...)
	lines = append(lines, m.glanceRailSection("OPEN QUESTIONS", dash.questions, &room)...)
	lines = append(lines, m.glanceActivitySection(dash.activity, &room)...)
	if len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) < capacity-len(health) {
		lines = append(lines, "")
	}
	return append(lines, health...)
}

// glanceSectionHeading renders a Glance section heading, counting
// rows hidden by the section's budget when any remain.
func (m Model) glanceSectionHeading(heading string, hidden int) string {
	if hidden > 0 {
		heading = fmt.Sprintf("%s · +%d more", heading, hidden)
	}
	return m.styles.muted.Render(heading)
}

// glanceRailSection renders one headed rail section within room. A
// section needs its blank separator, heading, and at least one row;
// when only the separator and heading fit, the heading still renders
// with every row counted as hidden. Hidden rows are reported in the
// heading, never dropped silently.
func (m Model) glanceRailSection(heading string, rows []string, room *int) []string {
	if len(rows) == 0 {
		return nil
	}
	if *room < 3 {
		if *room < 2 {
			return nil
		}
		*room -= 2
		return []string{"", m.glanceSectionHeading(heading, len(rows))}
	}
	shown := min(len(rows), *room-2)
	*room -= 2 + shown
	section := []string{"", m.glanceSectionHeading(heading, len(rows)-shown)}
	return append(section, rows[:shown]...)
}

// glanceActivitySection renders the ACTIVITY heading and tally as one
// block: the chart is drawn whole or not at all, never truncated.
func (m Model) glanceActivitySection(rows []string, room *int) []string {
	if len(rows) == 0 || *room < 2+len(rows) {
		return nil
	}
	*room -= 2 + len(rows)
	section := []string{"", m.styles.muted.Render("ACTIVITY")}
	return append(section, rows...)
}

// todayStart returns the local calendar day containing now, truncated
// to midnight so tally buckets compare by date.
func (m Model) todayStart() time.Time {
	now := m.now
	if now == nil {
		now = time.Now
	}
	t := now().In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// glanceActivityCounts buckets records by the local day of their
// created_at over the fourteen days ending today, oldest first.
func (m Model) glanceActivityCounts() [14]int {
	var counts [14]int
	today := m.todayStart()
	for _, doc := range m.data.Snapshot.Documents {
		created, _ := doc.Fields["created_at"].(string)
		parsed, err := time.Parse(time.RFC3339, created)
		if err != nil {
			continue
		}
		day := parsed.In(time.Local)
		day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
		if day.Before(today.AddDate(0, 0, -13)) || day.After(today) {
			continue
		}
		offset := 0
		for d := day; d.Before(today); d = d.AddDate(0, 0, 1) {
			offset++
		}
		counts[13-offset]++
	}
	return counts
}

// glanceActivityLines draws the fourteen-day intake tally: one series
// of records created per local day on a block ramp, today's bar bold.
// A zero window collapses to a single muted line.
func (m Model) glanceActivityLines(width int) []string {
	counts := m.glanceActivityCounts()
	total, peak := 0, 0
	for _, count := range counts {
		total += count
		if count > peak {
			peak = count
		}
	}
	if total == 0 {
		return []string{m.styles.muted.Render("nothing new in 14 days")}
	}
	rows := 3
	if width >= 44 {
		rows = 4
	}
	barWidth := max(1, min(4, (width-13)/14))
	ramp := []rune("▁▂▃▄▅▆▇")
	lines := make([]string, 0, rows+1)
	for row := 0; row < rows; row++ {
		cells := make([]string, 0, len(counts))
		for day, count := range counts {
			eighths := count * rows * 8 / peak
			if count > 0 && eighths == 0 {
				eighths = 1
			}
			level := eighths - (rows-1-row)*8
			glyph := " "
			switch {
			case level >= 8:
				glyph = "█"
			case level > 0:
				glyph = string(ramp[level-1])
			}
			style := m.styles.muted
			if day == len(counts)-1 {
				style = m.styles.ink
			}
			cells = append(cells, style.Render(strings.Repeat(glyph, barWidth)))
		}
		lines = append(lines, strings.Join(cells, " "))
	}
	lines = append(lines, m.styles.muted.Render(fmt.Sprintf("14D +%d · peak %d/day", total, peak)))
	return lines
}

// glanceStackLines renders the narrow OVERVIEW card below the band
// header: ready queue first, then attention, questions, and activity
// panels from the dashboard model, health pinned to the bottom. The
// budget protects the ready heading and at least two ready rows;
// panels yield in order at the floor (health first, then tally,
// questions, then attention rows).
func (m Model) glanceStackLines(width, capacity int) []string {
	dash := m.glanceDashboard()
	health := dash.health

	readyMin := min(2, len(m.readyTasks()))
	if len(m.readyTasks()) == 0 {
		readyMin = 2
	}
	// At the floor, attention outranks the health strip: blocked and
	// critical work stays visible while diag/index lines yield.
	attentionRows := m.attentionDisplayLines(width, dash)
	healthReserve := len(health)
	if capacity <= 6 {
		if len(attentionRows) > 0 {
			healthReserve = 0
			health = nil
		} else {
			healthReserve = 1
			if len(health) > 1 {
				health = health[:1]
			}
		}
	}
	room := max(0, capacity-1-readyMin-healthReserve)
	attentionSection := m.glanceRailSection("ATTENTION", attentionRows, &room)
	questionsSection := m.glanceRailSection("OPEN QUESTIONS", dash.questions, &room)
	if len(questionsSection) == 0 && len(dash.questions) > 0 && health == nil && len(attentionSection) > 1 {
		// The questions section was dropped whole and the health
		// strip (which counts them) has yielded: fold the hidden
		// questions into the ATTENTION heading count so nothing
		// vanishes uncounted at the floor.
		shown := max(0, len(attentionSection)-2)
		hidden := len(attentionRows) - shown + len(dash.questions)
		attentionSection[1] = m.glanceSectionHeading("ATTENTION", hidden)
	}
	activitySection := m.glanceActivitySection(dash.activity, &room)

	readyCapacity := max(readyMin, capacity-1-len(attentionSection)-len(questionsSection)-len(activitySection)-healthReserve)
	lines := []string{m.styles.muted.Render("READY TASKS")}
	lines = append(lines, m.readyLines(width, readyCapacity)...)
	lines = append(lines, attentionSection...)
	lines = append(lines, questionsSection...)
	lines = append(lines, activitySection...)
	for len(lines) < capacity-len(health) {
		lines = append(lines, "")
	}
	return append(lines, health...)
}

// readyHeroLines renders the wide READY TASKS card: the queue fills the
// card and a muted count line anchors its bottom row.
func (m Model) readyHeroLines(width, capacity int) []string {
	if capacity < 3 {
		return m.readyLines(width, capacity)
	}
	lines := m.readyLines(width, capacity-2)
	for len(lines) < capacity-1 {
		lines = append(lines, "")
	}
	count := m.styles.muted.Render(fmt.Sprintf("%d ready · %d total", len(m.readyTasks()), len(m.allTasks())))
	return append(lines, count)
}

type bandSegment struct {
	label      string
	count      int
	glyph      string
	style      lipgloss.Style
	barStyle   lipgloss.Style
	labelStyle lipgloss.Style
}

func (m Model) glanceSegments() []bandSegment {
	counts := taskCounts(m.allTasks())
	return []bandSegment{
		// OPEN carries docket amber: unclaimed work is the state that
		// asks for attention, ahead of quiet DONE.
		{"OPEN", counts["open"], "▓", m.styles.accent, m.styles.accent, m.styles.stampAccent},
		{"ACTIVE", counts["active"], "█", m.styles.motion, m.styles.motion, m.styles.stampMotion},
		{"HELD", counts["held"], "▒", m.styles.held, m.styles.held, m.styles.stampHeld},
		// DONE bars render in bold sage: a fixed grey ░ reads as a
		// murky empty fill, and plain terminal foreground reads grey
		// on grey-foreground themes, while the legend word stays
		// faint so done remains the quiet state.
		{"DONE", counts["done"], "░", m.styles.done, m.styles.bandDone, m.styles.stampDone},
	}
}

// bandLabel returns a segment's share label ("33%", "100%"): the
// rounded percentage of total, at least 1% for any non-zero segment.
func bandLabel(count, total int) string {
	if count <= 0 || total <= 0 {
		return ""
	}
	pct := (count*100 + total/2) / total
	if pct < 1 {
		pct = 1
	}
	return fmt.Sprintf("%d%%", pct)
}

// bandRun renders one segment's cells. When labeled, the share label
// is centered over the glyphs in the segment's stamp style (segment
// background, dark ink) so the text sits on solid colour instead of
// showing the terminal ground between strokes; allocation guarantees
// the segment is at least as wide as its label, so the text never
// overflows into a neighbour.
func (m Model) bandRun(segment bandSegment, cells int, label string) string {
	if label == "" || cells < len(label) {
		return segment.barStyle.Render(strings.Repeat(segment.glyph, cells))
	}
	left := (cells - len(label)) / 2
	right := cells - left - len(label)
	return segment.barStyle.Render(strings.Repeat(segment.glyph, left)) +
		segment.labelStyle.Render(label) +
		segment.barStyle.Render(strings.Repeat(segment.glyph, right))
}

// glanceBand draws state proportions as a segmented bar over a worded
// legend. Each segment carries its share as centered percentage text
// in stamp style (segment background, dark ink) inside the single
// bar row, so the label is centered in its segment with no terminal
// ground showing through. Non-zero segments are separated by one
// blank cell so the bar reads as segments, not a slab. Legend
// segments that do not fit drop zero counts first, then DONE, then
// OPEN; the bar always carries every proportion.
func (m Model) glanceBand(width int) []string {
	dash := m.glanceDashboard()
	segments := dash.segments
	labels := dash.labels
	counts := make([]int, len(segments))
	total := 0
	for i, segment := range segments {
		counts[i] = segment.count
		total += segment.count
	}
	bar := ""
	if total == 0 {
		track := bandSegment{glyph: "░", style: m.styles.done, barStyle: m.styles.done}
		bar = m.bandRun(track, width, "")
	} else {
		nonzero := 0
		for _, count := range counts {
			if count > 0 {
				nonzero++
			}
		}
		effective := max(1, width-max(0, nonzero-1))
		cells := bandCells(counts, labels, effective)
		runs := make([]string, 0, nonzero)
		for i, segmentCells := range cells {
			if segmentCells > 0 {
				runs = append(runs, m.bandRun(segments[i], segmentCells, labels[i]))
			}
		}
		bar = strings.Join(runs, " ")
	}

	legend := make([]bandSegment, len(segments))
	copy(legend, segments)
	join := func(parts []bandSegment) string {
		rendered := make([]string, len(parts))
		for i, part := range parts {
			rendered[i] = part.style.Render(fmt.Sprintf("%s %d", part.label, part.count))
		}
		return strings.Join(rendered, m.styles.muted.Render(" · "))
	}
	for len(legend) > 2 && lipgloss.Width(join(legend)) > width {
		dropped := false
		for i := len(legend) - 1; i >= 0; i-- {
			if legend[i].count == 0 {
				legend = append(legend[:i], legend[i+1:]...)
				dropped = true
				break
			}
		}
		if dropped {
			continue
		}
		legend = legend[:len(legend)-1]
		if len(legend) > 2 && lipgloss.Width(join(legend)) > width {
			legend = legend[1:]
		}
	}
	return []string{bar, join(legend)}
}

// bandCells allocates width cells across counts in proportion. Every
// non-zero segment first reserves enough cells to fit its percentage
// label, so no label ever overflows into a neighbour, however small
// its share; the remaining cells then distribute by proportion,
// largest fractional remainders first.
func bandCells(counts []int, labels []string, width int) []int {
	cells := make([]int, len(counts))
	total := 0
	for _, count := range counts {
		total += count
	}
	if total == 0 || width <= 0 {
		return cells
	}
	minSum := 0
	for i, count := range counts {
		if count > 0 {
			cells[i] = max(1, len(labels[i]))
			minSum += cells[i]
		}
	}
	if minSum > width {
		// Degenerate widths only (every layout width fits the
		// labels): fall back to one cell per non-zero segment.
		minSum = 0
		for i, count := range counts {
			if count > 0 {
				cells[i] = 1
				minSum++
			} else {
				cells[i] = 0
			}
		}
		if minSum >= width {
			return cells
		}
	}
	remaining := width - minSum
	shares := make([]int, len(counts))
	assigned := 0
	for i, count := range counts {
		if count > 0 {
			shares[i] = count * remaining / total
			assigned += shares[i]
		}
	}
	// Hand leftover cells to the largest fractional remainders first.
	order := make([]int, 0, len(counts))
	remainders := make([]int, len(counts))
	for i, count := range counts {
		remainders[i] = count * remaining % total
	}
	for len(order) < len(counts) {
		best := -1
		for i, remainder := range remainders {
			if remainder >= 0 && (best < 0 || remainder > remainders[best]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		order = append(order, best)
		remainders[best] = -1
	}
	for i, share := range shares {
		cells[i] += share
	}
	for leftover, gi := remaining-assigned, 0; leftover > 0 && len(order) > 0; leftover-- {
		cells[order[gi%len(order)]]++
		gi++
	}
	return cells
}

// glanceAttentionItems collects the focusable ATTENTION rows in
// display order: blocked tasks, then critical questions.
func (m Model) glanceAttentionItems() []attentionItem {
	items := make([]attentionItem, 0)
	for _, task := range m.allTasks() {
		if task.Status == "blocked" {
			task.TreePrefix = ""
			task := task
			items = append(items, attentionItem{task: &task})
		}
	}
	for _, doc := range m.openQuestions() {
		if priority, _ := doc.Fields["priority"].(string); priority == "critical" {
			doc := doc
			items = append(items, attentionItem{question: &doc})
		}
	}
	return items
}

// glanceFaultLines renders actionable workspace faults that trail the
// focusable ATTENTION rows. They name their recovery key and are not
// themselves focusable.
func (m Model) glanceFaultLines() []string {
	lines := make([]string, 0)
	if m.data.CoordinatorErr != nil {
		if m.data.CoordinatorErr.Code == "coordination_unavailable" || m.data.CoordinatorErr.Code == "acknowledgement_required" {
			lines = append(lines, m.styles.held.Render("! coordination unavailable · c initialize · R recover"))
		}
	}
	if hasDiagnostic(m.data.Snapshot.Report.Diagnostics, "workspace_missing") {
		lines = append(lines, m.styles.held.Render("! workspace missing · press i to initialize"))
	}
	return lines
}

// attentionDisplayLines renders the ATTENTION section rows for the
// current focus state: focusable items first (the focused row filled
// while ATTENTION owns the keyboard), then fault lines.
func (m Model) attentionDisplayLines(width int, dash glanceDashboard) []string {
	lines := make([]string, 0, len(dash.attentionItems)+len(dash.faults))
	focused := -1
	if m.focusAttention && len(dash.attentionItems) > 0 {
		focused = max(0, min(m.attentionIndex, len(dash.attentionItems)-1))
	}
	for i, item := range dash.attentionItems {
		state := 0
		if i == focused {
			state = 2
		}
		if item.task != nil {
			lines = append(lines, "! "+m.taskRow(*item.task, state, width-2))
		} else {
			line := m.questionLine(*item.question)
			if state == 2 {
				line = m.styles.selected.Render(pad(xansi.Truncate(line, width, "…"), width))
			}
			lines = append(lines, line)
		}
	}
	return append(lines, dash.faults...)
}

// glanceQuestionLines renders open questions filtered by criticality.
func (m Model) glanceQuestionLines(critical bool) []string {
	lines := make([]string, 0)
	for _, doc := range m.openQuestions() {
		priority, _ := doc.Fields["priority"].(string)
		if (priority == "critical") == critical {
			lines = append(lines, m.questionLine(doc))
		}
	}
	return lines
}

type healthSegment struct {
	text string
	bad  bool
}

// glanceHealthSegments is the quiet health strip's facts, in reading
// order. Bad segments render in the held style; words carry the rest.
func (m Model) glanceHealthSegments() []healthSegment {
	segments := []healthSegment{{"VALID", false}}
	if !m.data.Snapshot.Report.Valid {
		segments[0] = healthSegment{"INVALID", true}
	}
	segments = append(segments, healthSegment{fmt.Sprintf("%d docs", len(m.data.Snapshot.Documents)), false})
	if sealed := m.data.Snapshot.Report.SealedDocuments; sealed > 0 {
		segments = append(segments, healthSegment{fmt.Sprintf("%d sealed", sealed), false})
	}
	switch {
	case m.data.CoordinatorErr != nil:
		segments = append(segments, healthSegment{"coordination unavailable", true})
	case m.data.Readiness != nil:
		segments = append(segments, healthSegment{fmt.Sprintf("coord %d ready", countReady(m.data.Readiness.Tasks)), false})
	}
	switch {
	case m.data.IndexErr != "":
		segments = append(segments, healthSegment{"index stale", true})
	case m.data.Index != nil:
		stale := m.data.Index.Stale || !m.data.Index.Fresh
		segments = append(segments, healthSegment{fmt.Sprintf("index %s", freshness(m.data.Index.Fresh, m.data.Index.Stale)), stale})
	}
	diagnostics := len(m.data.Snapshot.Report.Diagnostics)
	segments = append(segments, healthSegment{fmt.Sprintf("diag %d", diagnostics), diagnostics > 0})
	if open, critical := m.questionCounts(); open > 0 {
		segments = append(segments, healthSegment{fmt.Sprintf("%d questions", open), critical > 0})
		if critical > 0 {
			segments = append(segments, healthSegment{fmt.Sprintf("%d critical", critical), true})
		}
	}
	return segments
}

// glanceHealthLines packs health segments into lines no wider than
// width, breaking only between segments.
func (m Model) glanceHealthLines(width int) []string {
	separator := m.styles.muted.Render(" · ")
	lines := make([]string, 0, 2)
	current := ""
	for _, segment := range m.glanceHealthSegments() {
		style := m.styles.muted
		if segment.bad {
			style = m.styles.held
		}
		rendered := style.Render(segment.text)
		if current == "" {
			current = rendered
			continue
		}
		if lipgloss.Width(current)+lipgloss.Width(separator)+lipgloss.Width(rendered) > width {
			lines = append(lines, current)
			current = rendered
			continue
		}
		current += separator + rendered
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func (m Model) readyLines(width, capacity int) []string {
	ready := m.readyTasks()
	if len(ready) == 0 {
		return []string{"No tasks ready to claim.", m.styles.muted.Render("see the Docket for blocked and in-progress work")}
	}
	lines := make([]string, 0, len(ready))
	selected := 0
	for _, task := range ready {
		if task.Document.ID == m.taskID {
			selected = len(lines)
		}
		state := 0
		if task.Document.ID == m.taskID {
			state = 2
			if m.focusAttention {
				state = 1
			}
		}
		lines = append(lines, m.taskRow(task, state, width))
	}
	return windowAround(lines, selected, max(1, capacity))
}

func (m Model) docketBody(height int) []string {
	if m.width >= 88 {
		leftWidth := m.width * 42 / 100
		rightWidth := m.width - leftWidth - 1
		left := m.card("TASKS", leftWidth, height, true, m.taskListWindow(leftWidth-4, height-2))
		right := m.card(m.selectedTaskTitle(), rightWidth, height, false, m.taskSummaryLines(rightWidth-4))
		return joinColumns(left, right, leftWidth)
	}
	return m.card("TASKS", m.width, height, true, m.taskListWindow(m.width-4, height-2))
}

func (m Model) taskListWindow(width, capacity int) []string {
	lines := m.taskListLines(width)
	tasks := m.tasks()
	selected := 0
	for i, task := range tasks {
		if task.Document.ID == m.taskID {
			selected = i + 1
			break
		}
	}
	return windowAround(lines, selected, max(1, capacity))
}

func (m Model) taskListLines(width int) []string {
	tasks := m.tasks()
	if len(tasks) == 0 {
		return []string{"No task documents found.", "Run `dyad validate` or create task Markdown in .dyad/tasks/."}
	}
	lines := make([]string, 0, len(tasks)+1)
	if m.data.Readiness == nil {
		lines = append(lines, "COORDINATION UNAVAILABLE · read-only task list")
	} else {
		lines = append(lines, fmt.Sprintf("%d ready · %d total", countReady(m.data.Readiness.Tasks), len(m.allTasks())))
	}
	for _, task := range tasks {
		state := 0
		if task.Document.ID == m.taskID {
			state = 2
		}
		lines = append(lines, m.taskRow(task, state, width))
	}
	return lines
}

// taskRow renders one task line. State 0 is plain, 1 is the selected
// row in an unfocused list (underlined), and 2 is the selected row in
// the focused list (filled with the selection ground).
func (m Model) taskRow(task Task, state int, width int) string {
	title, _ := task.Document.Fields["title"].(string)
	label, stamp := m.taskStamp(task)
	if task.ClaimStale {
		label = "STALE CLAIM"
		stamp = m.styles.stampHeld
	} else if task.RevisionChanged {
		label = "REVISION CHANGED"
		stamp = m.styles.stampHeld
	} else if task.Ready {
		label = "READY"
		stamp = m.styles.stampAccent
	}
	if task.Lease != nil && !task.ClaimStale {
		label += " · CLAIMED"
	}
	prefix := task.TreePrefix
	if task.HasChildren {
		if task.Collapsed {
			prefix += "[+] "
		} else {
			prefix += "[-] "
		}
	}
	value := fmt.Sprintf("%s%s  %s", prefix, shortID(task.Document.ID), title)
	stampText := " " + label + " "
	stampWidth := lipgloss.Width(stampText)
	prefixWidth := max(0, width-stampWidth)
	value = xansi.Truncate(value, prefixWidth, "…")
	value = pad(value, prefixWidth)
	switch state {
	case 2:
		value = m.styles.selected.Render(value)
	case 1:
		value = lipgloss.NewStyle().Underline(true).Render(value)
	}
	return value + stamp.Render(stampText)
}

func (m Model) taskStamp(task Task) (string, lipgloss.Style) {
	switch task.Status {
	case "in_progress":
		return "IN PROGRESS", m.styles.stampMotion
	case "blocked":
		return "BLOCKED", m.styles.stampHeld
	case "awaiting_review":
		return "REVIEW", m.styles.stampHeld
	case "done":
		return "DONE", m.styles.stampMuted
	case "cancelled":
		return "CANCELLED", m.styles.stampMuted
	default:
		return "OPEN", m.styles.stampMuted
	}
}

func (m Model) taskSummaryLines(width int) []string {
	task, ok := m.selectedTask()
	if !ok {
		return []string{"Select a task to inspect its current document."}
	}
	title, _ := task.Document.Fields["title"].(string)
	lines := []string{"STATUS  " + strings.ToUpper(strings.ReplaceAll(task.Status, "_", " ")), "PATH    " + task.Document.Path, "ID      " + task.Document.ID}
	if task.Ready {
		lines = append(lines, "READY TO CLAIM")
	}
	if task.Lease != nil {
		claimState := "active"
		if task.ClaimStale {
			claimState = "stale / unverified"
		}
		lines = append(lines, "CLAIM   "+claimState+" · self-reported")
	}
	if task.RevisionChanged {
		lines = append(lines, "SOURCE  changed · inspect and accept before task actions")
	}
	if len(task.Reasons) > 0 {
		lines = append(lines, "", "NOT READY")
		for _, reason := range task.Reasons {
			lines = append(lines, "· "+reason)
		}
	}
	if dependencies := stringValues(task.Document.Fields["depends_on"]); len(dependencies) > 0 {
		lines = append(lines, "", "DEPENDS ON")
		for _, dependency := range dependencies {
			lines = append(lines, shortID(dependency))
		}
	}
	if refs := stringValues(task.Document.Fields["decision_refs"]); len(refs) > 0 {
		lines = append(lines, "", "DECISIONS")
		for _, ref := range refs {
			lines = append(lines, shortID(ref))
		}
	}
	criteria, _ := task.Document.Fields["acceptance_criteria"].([]any)
	if len(criteria) > 0 {
		lines = append(lines, "", "ACCEPTANCE CRITERIA")
		for _, raw := range criteria {
			entry, _ := raw.(map[string]any)
			text, _ := entry["text"].(string)
			satisfied, _ := entry["satisfied"].(bool)
			mark := "[ ]"
			if satisfied {
				mark = "[x]"
			}
			lines = append(lines, mark+" "+text)
		}
	}
	lines = append(lines, "", "DESCRIPTION · "+title)
	lines = append(lines, renderMarkdown(string(task.Document.Body), width, m.options.Color, m.light)...)
	return lines
}

func (m Model) detailBody(height int, isTask bool) []string {
	title, lines := "TASK", []string{"No task selected."}
	if isTask {
		if _, ok := m.selectedTask(); ok {
			title = m.selectedTaskTitle()
			lines = m.taskSummaryLines(m.width - 6)
		}
	} else if doc, ok := m.selectedDecision(); ok {
		title = fieldString(doc.Fields, "title", shortID(doc.ID))
		lines = decisionLines(doc, m.width-6, m.options.Color, m.light)
	}
	lines = window(lines, m.scroll, max(1, height-2))
	return m.card(title, m.width, height, true, lines)
}

func (m Model) decisionsBody(height int, detail bool) []string {
	items := m.decisions()
	if len(items) == 0 {
		return m.card("DECISIONS", m.width, height, true, []string{"No decision documents found in this workspace."})
	}
	if m.width >= 88 {
		leftWidth := m.width * 42 / 100
		rightWidth := m.width - leftWidth - 1
		rows := make([]string, 0, len(items))
		for i, doc := range items {
			rows = append(rows, m.decisionRow(doc, i == m.decisionIndex(), leftWidth-4))
		}
		left := m.card("DECISIONS", leftWidth, height, true, rows)
		selected, _ := m.selectedDecision()
		right := m.card(fieldString(selected.Fields, "title", "DECISION"), rightWidth, height, false, decisionLines(selected, rightWidth-4, m.options.Color, m.light))
		return joinColumns(left, right, leftWidth)
	}
	if detail {
		return m.detailBody(height, false)
	}
	rows := make([]string, 0, len(items))
	for i, doc := range items {
		rows = append(rows, m.decisionRow(doc, i == m.decisionIndex(), m.width-4))
	}
	return m.card("DECISIONS", m.width, height, true, rows)
}

func (m Model) decisionRow(doc document.Document, selected bool, width int) string {
	title := fieldString(doc.Fields, "title", "Untitled decision")
	state := strings.ToUpper(fieldString(doc.Fields, "status", "proposed"))
	row := xansi.Truncate(fmt.Sprintf("%s  %s  %s", shortID(doc.ID), title, state), width, "…")
	if selected {
		return m.styles.selected.Render(pad(row, width))
	}
	return m.styles.ink.Render(row)
}

func decisionLines(doc document.Document, width int, color, light bool) []string {
	lines := []string{"STATUS  " + strings.ToUpper(fieldString(doc.Fields, "status", "proposed")), "PATH    " + doc.Path, "ID      " + doc.ID}
	for _, field := range []string{"context", "decision", "consequences"} {
		if value := fieldString(doc.Fields, field, ""); value != "" {
			lines = append(lines, "", strings.ToUpper(field), "")
			lines = append(lines, renderMarkdown(value, width, color, light)...)
		}
	}
	if len(lines) == 3 {
		lines = append(lines, "", "BODY", "")
		lines = append(lines, renderMarkdown(string(doc.Body), width, color, light)...)
	}
	return lines
}

func (m Model) diagnosticsBody(height int) []string {
	diagnostics := m.diagnostics()
	lines := make([]string, 0, len(diagnostics)*2+1)
	if len(diagnostics) == 0 {
		lines = append(lines, "Workspace and index have no reported diagnostics.")
	} else {
		for _, diagnostic := range diagnostics {
			severity := strings.ToUpper(string(diagnostic.Severity))
			where := diagnostic.Path
			if diagnostic.Line > 0 {
				where += fmt.Sprintf(":%d", diagnostic.Line)
			}
			lines = append(lines, severity+"  ["+diagnostic.Code+"]  "+where)
			lines = append(lines, "  "+diagnostic.Message)
			lines = append(lines, "  fix: "+diagnostic.Remediation, "")
		}
	}
	if m.data.CoordinatorErr != nil {
		lines = append(lines, "COORDINATION  ["+m.data.CoordinatorErr.Code+"]", m.data.CoordinatorErr.Message, "fix: "+m.data.CoordinatorErr.Remediation, "")
	}
	if m.data.IndexErr != "" {
		lines = append(lines, "INDEX  [index_stale]", m.data.IndexErr, "Refresh with r; search never returns known stale hits.")
	}
	return m.card("DIAGNOSTICS", m.width, height, true, window(lines, m.scroll, max(1, height-2)))
}

func (m Model) searchBody(height int) []string {
	lines := []string{"QUERY  " + m.searchQuery + "▏"}
	if m.searching {
		lines = append(lines, "Searching current workspace…")
	} else if m.searchError != "" {
		lines = append(lines, "", "SEARCH UNAVAILABLE", m.searchError)
		if m.searchResult.State.Stale {
			lines = append(lines, "Index is stale. Refresh with r; old hits are withheld.")
		}
	} else if m.searchResult.Query != "" {
		lines = append(lines, "", fmt.Sprintf("%d results · index %s", len(m.searchResult.Results), freshness(m.searchResult.State.Fresh, m.searchResult.State.Stale)))
		for i, hit := range m.searchResult.Results {
			row := fmt.Sprintf("%s  %s  %s", strings.ToUpper(hit.Kind), hit.Title, hit.Path)
			if i == m.selected {
				row = m.styles.selected.Render(pad(xansi.Truncate(row, m.width-6, "…"), m.width-6))
			}
			lines = append(lines, row, "  "+hit.Snippet)
		}
	} else {
		lines = append(lines, "", "Type a few words and press Enter to search.")
	}
	return m.card("SEARCH", m.width, height, true, window(lines, max(0, m.selected-4), max(1, height-2)))
}

func (m Model) actionsBody(height int) []string {
	task, ok := m.selectedTask()
	if !ok {
		return m.card("TASK ACTIONS", m.width, height, true, []string{"No task selected."})
	}
	lines := []string{"Task  " + fieldString(task.Document.Fields, "title", "Untitled task"), "Status " + strings.ToUpper(strings.ReplaceAll(task.Status, "_", " ")), ""}
	for i, op := range m.actions {
		row := actionLabel(op.action)
		if i == m.selected {
			row = m.styles.selected.Render(pad(row, m.width-6))
		}
		lines = append(lines, row)
	}
	if len(m.actions) == 0 {
		lines = append(lines, "No guarded action is available in this state.")
	}
	return m.card("TASK ACTIONS", m.width, height, true, lines)
}

func (m Model) helpBody(height int) []string {
	lines := []string{"1  Glance cover", "2  Task docket", "d  Decision records", "!  Validation and coordination diagnostics", "/  Search current workspace", "r  Rescan current workspace and refresh index state", "j/k or arrows  Move through lists and documents", "Space  Fold or unfold the selected task branch", "Tab  Switch between narrow docket list and detail", "Enter  Inspect the selected record", "a  Open guarded task actions", "c  Claim a ready task", "h renew · e accept reviewed edit · u release", "x complete · v review · b block · o reopen", "i  Initialize missing workspace · c initialize coordinator", "R  Recover coordinator after checking prior workers", "?  This help · q quit", "", "Claims and caller identity are self-reported, not authentication."}
	lines = window(lines, m.scroll, max(1, height-2))
	return m.card("KEYS", m.width, height, true, lines)
}

func (m Model) centerCard(title string, lines []string, height int, focused bool) []string {
	width := min(m.width, max(44, min(88, m.width-8)))
	bodyWidth := max(1, width-4)
	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		wrapped = append(wrapped, strings.Split(lipgloss.Wrap(line, bodyWidth, " "), "\n")...)
	}
	card := m.card(title, width, min(height, max(5, len(wrapped)+2)), focused, wrapped)
	left := max(0, (m.width-width)/2)
	for i := range card {
		card[i] = strings.Repeat(" ", left) + card[i]
	}
	return card
}

func (m Model) card(title string, width, height int, focused bool, content []string) []string {
	width = max(4, width)
	height = max(3, height)
	boxLeft, boxRight, horizontal := "╭", "╮", "─"
	border, titleStyle := m.styles.border, m.styles.title
	if focused {
		boxLeft, boxRight, horizontal = "╔", "╗", "═"
		border, titleStyle = m.styles.focusBorder, m.styles.focusTitle
	}
	name := " " + titleStyle.Render(xansi.Truncate(title, max(1, width-4), "…")) + " "
	fill := max(0, width-2-lipgloss.Width(name))
	lines := []string{border.Render(boxLeft+horizontal) + name + border.Render(strings.Repeat(horizontal, fill)+boxRight)}
	bodyWidth := max(1, width-4)
	bodyLeft, bodyRight := "│", "│"
	if focused {
		bodyLeft, bodyRight = "║", "║"
	}
	for row := 0; row < height-2; row++ {
		text := ""
		if row < len(content) {
			text = content[row]
		}
		text = xansi.Truncate(text, bodyWidth, "…")
		text = pad(text, bodyWidth)
		lines = append(lines, border.Render(bodyLeft)+" "+text+" "+border.Render(bodyRight))
	}
	lines = append(lines, border.Render("╰"+strings.Repeat("─", width-2)+"╯"))
	if focused {
		lines[len(lines)-1] = border.Render("╚" + strings.Repeat("═", width-2) + "╝")
	}
	return lines
}

func (m Model) selectedTaskTitle() string {
	if task, ok := m.selectedTask(); ok {
		return fieldString(task.Document.Fields, "title", shortID(task.Document.ID))
	}
	return "CASE FILE"
}

func joinColumns(left, right []string, leftWidth int) []string {
	rows := max(len(left), len(right))
	lines := make([]string, 0, rows)
	for i := 0; i < rows; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		lines = append(lines, pad(l, leftWidth)+" "+r)
	}
	return lines
}

func pad(text string, width int) string {
	text = xansi.Truncate(text, max(1, width), "…")
	return text + strings.Repeat(" ", max(0, width-lipgloss.Width(text)))
}

func centerLine(text string, width int) string {
	text = xansi.Truncate(text, width, "…")
	return strings.Repeat(" ", max(0, (width-lipgloss.Width(text))/2)) + text
}

func window(lines []string, start, count int) []string {
	if start > len(lines) {
		start = len(lines)
	}
	end := min(len(lines), start+count)
	return append([]string(nil), lines[start:end]...)
}

func taskCounts(tasks []Task) map[string]int {
	counts := map[string]int{"open": 0, "active": 0, "held": 0, "done": 0}
	for _, task := range tasks {
		switch task.Status {
		case "unassigned":
			counts["open"]++
		case "in_progress":
			counts["active"]++
		case "blocked", "awaiting_review":
			counts["held"]++
		case "done":
			counts["done"]++
		}
	}
	return counts
}

func countReady(tasks []coordination.TaskReadiness) int {
	count := 0
	for _, task := range tasks {
		if task.Ready {
			count++
		}
	}
	return count
}

func windowAround(lines []string, selected, capacity int) []string {
	if len(lines) <= capacity {
		return lines
	}
	selected = max(0, min(selected, len(lines)-1))
	start := max(0, selected-capacity+1)
	if start+capacity > len(lines) {
		start = max(0, len(lines)-capacity)
	}
	return window(lines, start, capacity)
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func fieldString(fields map[string]any, key, fallback string) string {
	if value, ok := fields[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

func stringValues(value any) []string {
	values, ok := value.([]any)
	if !ok {
		return nil
	}
	items := make([]string, 0, len(values))
	for _, item := range values {
		if text, ok := item.(string); ok {
			items = append(items, text)
		}
	}
	return items
}

func freshness(fresh, stale bool) string {
	if stale {
		return "stale"
	}
	if fresh {
		return "fresh"
	}
	return "unavailable"
}

func actionLabel(action Action) string {
	switch action {
	case ActionClaim:
		return "Claim task · move to in progress"
	case ActionHeartbeat:
		return "Renew task claim"
	case ActionAcceptRevision:
		return "Accept current task revision after review"
	case ActionRelease:
		return "Release claim · return to unassigned"
	case ActionComplete:
		return "Complete task · requires criteria and dependencies"
	case ActionReview:
		return "Move to awaiting review"
	case ActionBlock:
		return "Mark blocked"
	case ActionCancel:
		return "Cancel task"
	case ActionReopen:
		return "Reopen terminal task"
	case ActionRecoverTask:
		return "Recover stale claim · owner acknowledgement required"
	default:
		return string(action)
	}
}

func taskDocument(docs []document.Document, id string) (document.Document, bool) {
	for _, doc := range docs {
		if doc.ID == id && doc.Kind == document.KindTask {
			return doc, true
		}
	}
	return document.Document{}, false
}
