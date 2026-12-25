package tui

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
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
			if open, _ := m.questionCounts(); open > 0 {
				hints = strings.Replace(hints, "enter open", "enter open  Q questions", 1)
			}
			if m.focusAttention {
				hints = "tab ready  j/k move  enter open  1 glance  2 docket  ? keys  q quit"
			}
			if len(m.releases()) > 0 {
				hints = strings.Replace(hints, "2 docket", "2 docket  3 releases", 1)
			}
		case pageTask:
			hints = "j/k scroll  a actions  c claim  h renew  u release  x complete  y copy path  Y copy ID  esc back"
			if m.width < 80 {
				hints += "  tab docket"
			}
			if task, ok := m.selectedTask(); ok && task.RevisionChanged {
				hints = "j/k scroll  a actions  e accept reviewed edit  y copy path  esc back"
			}
		case pageDocket:
			hints = "j/k move  space fold  enter inspect  y copy path  Y copy ID  c claim  1 glance  ? keys  q quit"
			if m.width < 80 {
				hints = "j/k move  space fold  tab detail  enter inspect  1 glance  / search  ? keys  q quit"
			}
			if m.tasksAll {
				hints = strings.Replace(hints, "enter inspect", "enter inspect  a ready", 1)
			} else {
				hints = strings.Replace(hints, "enter inspect", "enter inspect  a all", 1)
			}
		case pageDecisions, pageDecision:
			hints = "j/k move  enter inspect  2 docket  1 glance  / search  esc back  q quit"
		case pageQuestions:
			hints = "j/k move  enter open  esc back  1 glance  2 docket  / search  q quit"
			if m.questionsAll {
				hints = "j/k move  enter open  a open-only  esc back  1 glance  2 docket  q quit"
			} else {
				hints = strings.Replace(hints, "enter open", "enter open  a all", 1)
			}
		case pageQuestion:
			hints = "j/k scroll  enter task  esc back  1 glance  2 docket  q quit"
		case pageReleases:
			hints = "j/k move  enter open  esc back  1 glance  2 docket  q quit"
		case pageRelease:
			hints = "j/k scroll  esc back  1 glance  2 docket  3 releases  q quit"
		case pageDiagnostics:
			hints = "j/k move  r refresh  2 docket  1 glance  ? keys  q quit"
		case pageSearch:
			hints = "type query  enter search  esc back"
			if m.searchMove {
				hints = "j/k move  enter open  esc edit"
			}
			if m.searching {
				hints = "searching…  esc back"
			}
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
	case pageQuestions:
		return m.questionsBody(height, false)
	case pageQuestion:
		return m.questionsBody(height, true)
	case pageReleases:
		return m.releasesBody(height, false)
	case pageRelease:
		return m.releasesBody(height, true)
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

// attentionItem is one focusable ATTENTION row: a blocked task, a
// blocked planned release, or a critical question. Fault lines are
// display-only and never focusable.
type attentionItem struct {
	task     *Task
	release  *document.Document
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
// display order: blocked tasks, blocked planned releases, then
// critical questions. Only a blocked release earns a row: Glance
// stays next-action-first, so clean planned and cut releases never
// appear here (they live in the `3` register).
func (m Model) glanceAttentionItems() []attentionItem {
	items := make([]attentionItem, 0)
	for _, task := range m.allTasks() {
		if task.Status == "blocked" {
			task.TreePrefix = ""
			task := task
			items = append(items, attentionItem{task: &task})
		}
	}
	for _, doc := range m.releases() {
		if m.releaseBlocked(doc) {
			doc := doc
			items = append(items, attentionItem{release: &doc})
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
		} else if item.release != nil {
			// Stamp, version, name — no ID, so the triad survives
			// the narrow rail like the register rows do.
			label, stamp := m.releaseStamp(*item.release)
			name := fieldString(item.release.Fields, "name", "Untitled release")
			if version := fieldString(item.release.Fields, "version_tag", ""); version != "" {
				name = version + "  " + name
			}
			line := "! " + stamp.Render(" "+label+" ") + " " + name
			if state == 2 {
				plain := "! " + label + " " + name
				line = m.styles.selected.Render(pad(xansi.Truncate(plain, width, "…"), width))
			}
			lines = append(lines, line)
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
	if m.width >= 80 {
		leftWidth := min(50, max(30, m.width*40/100))
		rightWidth := m.width - leftWidth - 1
		left := m.card(m.tasksCardTitle(), leftWidth, height, true, m.taskListWindow(leftWidth-4, height-2))
		right := m.card(m.selectedTaskTitle(), rightWidth, height, false, m.taskSummaryLines(rightWidth-4))
		return joinColumns(left, right, leftWidth)
	}
	return m.card(m.tasksCardTitle(), m.width, height, true, m.taskListWindow(m.width-4, height-2))
}

// tileTargets returns each task's settled tile height in rows: 0 when
// hidden under a collapsed ancestor, 2 for compact tiles, and the
// expanded height (5, or 4 at the floor where the folio row yields)
// for the selected task.
func (m Model) tileTargets() map[string]float64 {
	targets := make(map[string]float64)
	expanded := 5.0
	if m.height <= 12 {
		expanded = 4
	}
	hiddenDepth := -1
	for _, task := range m.allTasks() {
		if hiddenDepth >= 0 && task.Depth > hiddenDepth {
			targets[task.Document.ID] = 0
			continue
		}
		hiddenDepth = -1
		if task.Document.ID == m.taskID {
			targets[task.Document.ID] = expanded
		} else {
			targets[task.Document.ID] = 2
		}
		if task.Collapsed && task.HasChildren {
			hiddenDepth = task.Depth
		}
	}
	return targets
}

func formatAge(d time.Duration) string {
	switch {
	case d < 0:
		return "now"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func docTime(task Task, field string) (time.Time, bool) {
	raw, _ := task.Document.Fields[field].(string)
	parsed, err := time.Parse(time.RFC3339, raw)
	return parsed, err == nil
}

// lastMovedAt returns the latest known movement time for a task: its
// document update, or its lease heartbeat when later.
func (m Model) lastMovedAt(task Task) (time.Time, bool) {
	moved, ok := docTime(task, "updated_at")
	if task.Lease != nil && (task.Lease.Heartbeat.After(moved) || !ok) {
		return task.Lease.Heartbeat, !task.Lease.Heartbeat.IsZero()
	}
	return moved, ok
}

func (m Model) idleOf(task Task) (time.Duration, bool) {
	if task.Lease == nil || task.Status == "done" || task.Status == "cancelled" {
		return 0, false
	}
	moved, ok := m.lastMovedAt(task)
	if !ok {
		return 0, false
	}
	d := m.nowTime().Sub(moved)
	if d < 0 {
		d = 0
	}
	return d, true
}

func (m Model) nowTime() time.Time {
	if m.now == nil {
		return time.Now()
	}
	return m.now()
}

// idleScaleMax is the idle meter's full-scale duration: the largest
// open claim's idle time, floored at fifteen minutes.
func (m Model) idleScaleMax() time.Duration {
	scale := 15 * time.Minute
	for _, task := range m.allTasks() {
		if idle, ok := m.idleOf(task); ok && idle > scale {
			scale = idle
		}
	}
	return scale
}

// claimantShort is the tile-row form of the claimant: the expanded
// tile's edge already carries SELF-REPORTED, so rows stay short
// enough to leave room for the meter and folio tokens.
func claimantShort(task Task) string {
	switch task.Status {
	case "done":
		return "completed"
	case "cancelled":
		return "cancelled"
	}
	if task.Lease == nil {
		return "unclaimed"
	}
	if task.ClaimStale {
		return "stale"
	}
	return "claimed"
}

type folioToken struct {
	text    string
	partial bool
}

func acceptanceProgress(task Task) (done, total int, ok bool) {
	criteria, _ := task.Document.Fields["acceptance_criteria"].([]any)
	if len(criteria) == 0 {
		return 0, 0, false
	}
	for _, raw := range criteria {
		entry, _ := raw.(map[string]any)
		total++
		if satisfied, _ := entry["satisfied"].(bool); satisfied {
			done++
		}
	}
	return done, total, true
}

// folioTokens lists the real folio facts a task carries, in display
// order; absent fields are omitted, never zeroed.
func folioTokens(task Task) []folioToken {
	tokens := make([]folioToken, 0, 4)
	if ratio, ok := task.Document.Fields["completion_ratio"].(float64); ok && ratio > 0 && ratio < 1 {
		tokens = append(tokens, folioToken{fmt.Sprintf("PARTIAL %d%%", int(ratio*100+0.5)), true})
	}
	if done, total, ok := acceptanceProgress(task); ok {
		tokens = append(tokens, folioToken{fmt.Sprintf("ACCEPT %d/%d", done, total), false})
	}
	// ARTIFACTS precedes REL and SCOPES: folio fitters drop tokens
	// from the right, so order is priority, and evidence presence
	// outranks link and scope counts at normal widths.
	if refs := artifactRefs(task.Document.Fields); len(refs) > 0 {
		tokens = append(tokens, folioToken{fmt.Sprintf("%d ARTIFACTS", len(refs)), false})
	}
	if releaseID, _ := task.Document.Fields["release_id"].(string); releaseID != "" {
		tokens = append(tokens, folioToken{"REL-" + shortID(releaseID), false})
	}
	if scopes := stringValues(task.Document.Fields["path_scopes"]); len(scopes) > 0 {
		tokens = append(tokens, folioToken{fmt.Sprintf("%d SCOPES", len(scopes)), false})
	}
	return tokens
}

// artifactRef is one artifact_refs entry from a document: a
// workspace-relative path with its visibility and provenance words.
type artifactRef struct {
	Path       string
	Visibility string
	Caption    string
	MediaType  string
}

// artifactRefs parses a document's artifact_refs frontmatter. Entries
// without a path are skipped; a missing visibility reads as durable,
// matching the protocol's authoring default.
func artifactRefs(fields map[string]any) []artifactRef {
	raw, ok := fields["artifact_refs"].([]any)
	if !ok {
		return nil
	}
	refs := make([]artifactRef, 0, len(raw))
	for _, item := range raw {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		ref := artifactRef{
			Path:       fieldString(entry, "path", ""),
			Visibility: fieldString(entry, "visibility", "durable"),
			Caption:    fieldString(entry, "caption", ""),
			MediaType:  fieldString(entry, "media_type", ""),
		}
		if ref.Path != "" {
			refs = append(refs, ref)
		}
	}
	return refs
}

func (m Model) stateMark(task Task) (string, lipgloss.Style) {
	switch task.Status {
	case "blocked":
		return "!", m.styles.held
	case "awaiting_review":
		return "?", m.styles.held
	case "in_progress":
		return "·", m.styles.motion
	default:
		return " ", m.styles.muted
	}
}

// tileTitlePrefix returns the plain and styled gutter before a
// tile's title: the disclosure glyph and state mark when present,
// collapsing to a single space when both are blank so leaf rows do
// not open with a hole of empty cells.
func (m Model) tileTitlePrefix(task Task) (plain, styled string) {
	parts := make([]string, 0, 2)
	styledParts := make([]string, 0, 2)
	if task.HasChildren {
		disc := "▾"
		if task.Collapsed {
			disc = "▸"
		}
		parts = append(parts, disc)
		styledParts = append(styledParts, disc)
	}
	if mark, markStyle := m.stateMark(task); mark != " " {
		parts = append(parts, mark)
		styledParts = append(styledParts, markStyle.Render(mark))
	}
	if len(parts) == 0 {
		return " ", " "
	}
	return strings.Join(parts, "") + " ", strings.Join(styledParts, "") + " "
}

// tileTitleContent renders a tile's title row at width: disclosure,
// state mark, title, and the right-aligned stamp.
func (m Model) tileTitleContent(task Task, width, state int) string {
	prefixPlain, prefix := m.tileTitlePrefix(task)
	title := fieldString(task.Document.Fields, "title", shortID(task.Document.ID))
	label, stamp := m.rowStamp(task)
	stampText := " " + label + " "
	avail := max(0, width-lipgloss.Width(stampText)-lipgloss.Width(prefixPlain))
	titlePart := xansi.Truncate(title, avail, "…")
	var value string
	switch state {
	case 2:
		// Fill only the title field: filling the leading
		// disclosure/mark cells renders them as a grey block.
		value = prefix + m.styles.selected.Render(pad(titlePart, avail))
	case 1:
		value = prefix + lipgloss.NewStyle().Underline(true).Render(pad(titlePart, avail))
	default:
		value = pad(prefix+titlePart, max(0, width-lipgloss.Width(stampText)))
	}
	return value + stamp.Render(stampText)
}

// tileClaimantLine is the compact tile's second row: claimant plus
// folio tokens that fit, dropped whole from the right.
func (m Model) tileClaimantLine(task Task, width int) string {
	claimant := claimantShort(task)
	rendered := m.styles.done.Render(claimant)
	used := lipgloss.Width(claimant)
	for _, token := range folioTokens(task) {
		if used+3+len(token.text) > width {
			break
		}
		style := m.styles.done
		if token.partial {
			style = m.styles.accent
		}
		rendered += m.styles.done.Render(" · ") + style.Render(token.text)
		used += 3 + len(token.text)
	}
	return rendered
}

// tileFolioLine is the expanded tile's folio row: tokens left, the
// last-moved age right-aligned; tokens drop from the right (moved
// keeps its cells) until the row fits.
func (m Model) tileFolioLine(task Task, width int) string {
	tokens := folioTokens(task)
	moved := ""
	if movedAt, ok := docTime(task, "updated_at"); ok {
		moved = "MOVED " + formatAge(m.nowTime().Sub(movedAt))
	}
	plainWidth := func(ts []folioToken) int {
		w := 0
		for i, token := range ts {
			if i > 0 {
				w += 3
			}
			w += len(token.text)
		}
		return w
	}
	for len(tokens) > 0 && plainWidth(tokens)+len(moved)+boolInt(moved != "") > width {
		tokens = tokens[:len(tokens)-1]
	}
	if len(moved) > width {
		moved = ""
	}
	var left strings.Builder
	for i, token := range tokens {
		if i > 0 {
			left.WriteString(m.styles.done.Render(" · "))
		}
		style := m.styles.done
		if token.partial {
			style = m.styles.accent
		}
		left.WriteString(style.Render(token.text))
	}
	if moved == "" {
		return left.String()
	}
	gap := width - plainWidth(tokens) - len(moved)
	if gap < 1 {
		gap = 1
	}
	return left.String() + strings.Repeat(" ", gap) + m.styles.done.Render(moved)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// tileClaimantRow is the expanded tile's claimant row: claimant text
// (truncated first) beside the idle meter and its exact delay.
func (m Model) tileClaimantRow(task Task, width int, scaleMax time.Duration) string {
	idle, hasIdle := m.idleOf(task)
	if !hasIdle {
		return m.styles.done.Render(xansi.Truncate(claimantShort(task), width, "…"))
	}
	meterW := 4
	switch {
	case width >= 44:
		meterW = 10
	case width >= 36:
		meterW = 8
	case width >= 28:
		meterW = 6
	}
	filled := int(math.Round(float64(idle) / float64(scaleMax) * float64(meterW)))
	filled = max(2, min(meterW, filled))
	meterStyle := m.styles.motion
	if task.Status == "blocked" || task.Status == "awaiting_review" {
		meterStyle = m.styles.held
	}
	delay := formatAge(idle)
	meter := meterStyle.Render(strings.Repeat("━", filled)) + m.styles.border.Render(strings.Repeat("░", meterW-filled))
	right := meter + " " + m.styles.done.Render(delay)
	rightW := meterW + 1 + len(delay)
	leftAvail := max(0, width-rightW-1)
	left := m.styles.done.Render(xansi.Truncate(claimantShort(task), leftAvail, "…"))
	gap := max(1, width-lipgloss.Width(left)-rightW)
	return left + strings.Repeat(" ", gap) + right
}

// tileBlockLines renders one task's tile at the given row height:
// compact rows below the frame threshold, the framed rich tile at or
// above it (rows clip from the bottom of the inner block, the bottom
// edge always closes the tile).
func (m Model) tileBlockLines(task Task, width, height int, scaleMax time.Duration) []string {
	if height <= 0 {
		return nil
	}
	indent := min(task.Depth*2, 8)
	if width-indent < 16 {
		indent = max(0, width-16)
	}
	inner := max(1, width-indent)
	state := 0
	if task.Document.ID == m.taskID {
		state = 2
	}
	padLeft := strings.Repeat(" ", indent)
	if height < 3 {
		rows := []string{padLeft + m.tileTitleContent(task, inner, state)}
		if height >= 2 {
			prefixPlain, _ := m.tileTitlePrefix(task)
			rows = append(rows, padLeft+strings.Repeat(" ", lipgloss.Width(prefixPlain))+m.tileClaimantLine(task, max(1, inner-lipgloss.Width(prefixPlain))))
		}
		return rows
	}
	frameW := inner
	innerW := max(1, frameW-4)
	border := m.styles.focusBorder
	edgeText := " " + shortID(task.Document.ID) + " "
	rightText := ""
	if task.Lease != nil {
		rightText = " SELF-REPORTED "
	}
	fill := max(0, frameW-2-len(edgeText)-len(rightText)-1)
	edge := padLeft + border.Render("╭─") + m.styles.done.Render(edgeText) +
		border.Render(strings.Repeat("─", fill)) + m.styles.done.Render(rightText) + border.Render("╮")
	side := func(content string) string {
		return padLeft + border.Render("│") + " " + pad(content, innerW) + " " + border.Render("│")
	}
	rows := []string{
		edge,
		side(m.tileTitleContent(task, innerW, state)),
		side(m.tileClaimantRow(task, innerW, scaleMax)),
	}
	if m.height > 12 {
		rows = append(rows, side(m.tileFolioLine(task, innerW)))
	}
	bottom := padLeft + border.Render("╰"+strings.Repeat("─", frameW-2)+"╯")
	if height < len(rows)+1 {
		rows = append(rows[:max(0, height-1)], bottom)
		return rows
	}
	return append(rows, bottom)
}

// tileBlocks builds the header counts line and one block per rendered
// task (animated heights applied), plus the selected block index.
func (m Model) tileBlocks(width int) (string, [][]string, int) {
	var header string
	if m.data.Readiness == nil {
		header = "COORDINATION UNAVAILABLE · read-only task list"
	} else {
		header = fmt.Sprintf("%d ready · %d total", countReady(m.data.Readiness.Tasks), len(m.allTasks()))
		if scale := m.idleScaleMax(); scale > 15*time.Minute {
			header += " · idle ≤" + formatAge(scale)
		}
	}
	targets := m.tileTargets()
	scaleMax := m.idleScaleMax()
	blocks := make([][]string, 0)
	selected := -1
	for _, task := range m.visibleTasks() {
		height := int(math.Round(targets[task.Document.ID]))
		if height <= 0 {
			continue
		}
		if task.Document.ID == m.taskID {
			selected = len(blocks)
		}
		blocks = append(blocks, m.tileBlockLines(task, width, height, scaleMax))
	}
	return header, blocks, selected
}

func (m Model) taskListWindow(width, capacity int) []string {
	if len(m.allTasks()) == 0 {
		return []string{"No task documents found.", "Run `dyad validate` or create task Markdown in .dyad/tasks/."}
	}
	header, blocks, selected := m.tileBlocks(width)
	if capacity < 2 {
		return []string{header}
	}
	if len(blocks) == 0 {
		return []string{header, "No tasks ready to claim.", m.styles.muted.Render("press a to show all tasks")}
	}
	budget := capacity - 1
	total := 0
	for _, block := range blocks {
		total += len(block)
	}
	sep := 0
	if total+max(0, len(blocks)-1) <= budget {
		sep = 1
	}
	start, end, used := 0, 0, 0
	if selected >= 0 {
		start, end = selected, selected+1
		used = len(blocks[selected])
		for end < len(blocks) && used+sep+len(blocks[end]) <= budget {
			used += sep + len(blocks[end])
			end++
		}
		for start > 0 && used+sep+len(blocks[start-1]) <= budget {
			used += sep + len(blocks[start-1])
			start--
		}
	} else {
		for end < len(blocks) && used+sep+len(blocks[end]) <= budget {
			if end > 0 {
				used += sep
			}
			used += len(blocks[end])
			end++
		}
	}
	lines := []string{header}
	for i := start; i < end; i++ {
		if i > start && sep == 1 {
			lines = append(lines, "")
		}
		lines = append(lines, blocks[i]...)
	}
	// Peek: when the next tile's edge and title fit below the window,
	// show them instead of leaving the rows empty.
	if end < len(blocks) {
		room := budget - used
		peek := min(2, len(blocks[end]))
		if sep == 1 && room >= peek+1 {
			lines = append(lines, "")
			lines = append(lines, blocks[end][:peek]...)
		} else if sep == 0 && room >= peek {
			lines = append(lines, blocks[end][:peek]...)
		}
	}
	return lines
}

// rowStamp resolves the stamp word and style for a task row: stale
// claim and revision-changed outrank the status stamp, ready and
// claimed refine it.
func (m Model) rowStamp(task Task) (string, lipgloss.Style) {
	label, stamp := m.taskStamp(task)
	if task.Status == "done" || task.Status == "cancelled" {
		// Terminal states carry no live claim or readiness to report,
		// even when a lease record still exists.
		return label, stamp
	}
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
	return label, stamp
}

// taskRow renders one task line. State 0 is plain, 1 is the selected
// row in an unfocused list (underlined), and 2 is the selected row in
// the focused list (filled with the selection ground).
func (m Model) taskRow(task Task, state int, width int) string {
	title, _ := task.Document.Fields["title"].(string)
	label, stamp := m.rowStamp(task)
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

// taskSummaryLines renders the selected task's case file: stamp row,
// claim/window facts, a hairline, then the record's sections in
// reading order. Empty sections disappear.
func (m Model) taskSummaryLines(width int) []string {
	task, ok := m.selectedTask()
	if !ok {
		return []string{"Select a task to inspect its current document."}
	}
	label, stamp := m.rowStamp(task)
	stampRow := stamp.Render(" " + label + " ")
	for _, token := range folioTokens(task) {
		if token.partial {
			stampRow += " " + m.styles.accent.Render(token.text)
		}
	}
	lines := []string{stampRow}
	if task.RevisionChanged {
		lines = append(lines, m.styles.held.Render("SOURCE changed · inspect and accept before task actions"))
	}
	// Readiness reasons explain why an unassigned task cannot be
	// claimed yet. Every other status carries boilerplate reasons
	// (e.g. "task status is not unassigned" on done tasks) that must
	// not headline the case file.
	if task.Status == "unassigned" && !task.Ready && len(task.Reasons) > 0 {
		lines = append(lines, "", m.styles.held.Render("NOT READY"))
		for _, reason := range task.Reasons {
			lines = append(lines, "  · "+reason)
		}
	}

	terminal := task.Status == "done" || task.Status == "cancelled"
	lines = append(lines, "")
	lines = append(lines, labelLine("ID", task.Document.ID), labelLine("PATH", task.Document.Path))
	lines = append(lines, labelLine("CLAIM", claimantShort(task)))
	if task.Lease != nil && !terminal {
		lines = append(lines, "          "+m.styles.done.Render("[SELF-REPORTED]"))
	}
	windowParts := make([]string, 0, 2)
	if task.Lease != nil && !terminal && !task.Lease.AcquiredAt.IsZero() {
		windowParts = append(windowParts, "claimed "+formatAge(m.nowTime().Sub(task.Lease.AcquiredAt))+" ago")
	}
	if movedAt, ok := docTime(task, "updated_at"); ok {
		windowParts = append(windowParts, "moved "+formatAge(m.nowTime().Sub(movedAt))+" ago")
	}
	if len(windowParts) > 0 {
		lines = append(lines, labelLine("WINDOW", strings.Join(windowParts, " · ")))
	}
	if parentID, _ := task.Document.Fields["parent_id"].(string); parentID != "" {
		parent := shortID(parentID)
		for _, candidate := range m.allTasks() {
			if candidate.Document.ID == parentID {
				parent += "  " + fieldString(candidate.Document.Fields, "title", "")
				break
			}
		}
		lines = append(lines, labelLine("PARENT", parent))
	}
	if releaseID, _ := task.Document.Fields["release_id"].(string); releaseID != "" {
		lines = append(lines, labelLine("RELEASE", releaseID))
	}

	lines = append(lines, "", m.styles.border.Render(strings.Repeat("─", max(1, width))))

	section := func(heading string, items []string) {
		if len(items) == 0 {
			return
		}
		lines = append(lines, "")
		lines = append(lines, m.styles.muted.Render(heading))
		lines = append(lines, items...)
	}
	section("DESCRIPTION", m.markdownLines(string(task.Document.Body), width))

	scopeItems := make([]string, 0)
	for _, scope := range stringValues(task.Document.Fields["path_scopes"]) {
		scopeItems = append(scopeItems, "  · "+scope)
	}
	section("PATH SCOPES", scopeItems)

	artifactItems := make([]string, 0)
	for _, ref := range artifactRefs(task.Document.Fields) {
		word := strings.ToUpper(ref.Visibility)
		if ref.Visibility == "local" {
			word = m.styles.held.Render(word)
		} else {
			word = m.styles.muted.Render(word)
		}
		// Visibility leads the row so the word survives truncation
		// in the narrow docket inspector; the path follows it.
		item := "  · " + word + "  " + ref.Path
		detail := ref.Caption
		if ref.MediaType != "" {
			if detail != "" {
				detail += " · "
			}
			detail += ref.MediaType
		}
		if detail != "" {
			item += "  · " + detail
		}
		artifactItems = append(artifactItems, item)
	}
	section("ARTIFACTS", artifactItems)

	_, _, hasCriteria := acceptanceProgress(task)
	if hasCriteria {
		criteria, _ := task.Document.Fields["acceptance_criteria"].([]any)
		items := make([]string, 0, len(criteria))
		for _, raw := range criteria {
			entry, _ := raw.(map[string]any)
			text, _ := entry["text"].(string)
			mark := "[ ]"
			if satisfied, _ := entry["satisfied"].(bool); satisfied {
				mark = "[x]"
			}
			items = append(items, "  "+mark+" "+text)
		}
		section("ACCEPTANCE CRITERIA", items)
	}

	depItems := make([]string, 0)
	for _, dependency := range stringValues(task.Document.Fields["depends_on"]) {
		depItems = append(depItems, "  · "+shortID(dependency))
	}
	section("DEPENDS ON", depItems)

	decisionTitles := make(map[string]string)
	for _, doc := range m.decisions() {
		decisionTitles[doc.ID] = fieldString(doc.Fields, "title", "")
	}
	decisionItems := make([]string, 0)
	for _, ref := range stringValues(task.Document.Fields["decision_refs"]) {
		item := "  · " + shortID(ref)
		if title := decisionTitles[ref]; title != "" {
			item += "  " + title
		}
		decisionItems = append(decisionItems, item)
	}
	section("DECISIONS", decisionItems)

	questionItems := make([]string, 0)
	for _, doc := range m.openQuestions() {
		if taskID, _ := doc.Fields["task_id"].(string); taskID == task.Document.ID {
			questionItems = append(questionItems, "  · "+m.questionLine(doc))
		}
	}
	section("OPEN QUESTIONS", questionItems)
	return lines
}

// labelLine formats a case-file fact row: an 8-cell label column plus
// two spaces, so values compare down the card.
func labelLine(label, value string) string {
	return fmt.Sprintf("%-8s  %s", label, value)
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
		lines = m.decisionLines(doc, m.width-6)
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
		right := m.card(fieldString(selected.Fields, "title", "DECISION"), rightWidth, height, false, m.decisionLines(selected, rightWidth-4))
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

func (m Model) decisionLines(doc document.Document, width int) []string {
	lines := []string{"STATUS  " + strings.ToUpper(fieldString(doc.Fields, "status", "proposed")), "PATH    " + doc.Path, "ID      " + doc.ID}
	for _, field := range []string{"context", "decision", "consequences"} {
		if value := fieldString(doc.Fields, field, ""); value != "" {
			lines = append(lines, "", strings.ToUpper(field), "")
			lines = append(lines, m.markdownLines(value, width)...)
		}
	}
	if len(lines) == 3 {
		lines = append(lines, "", "BODY", "")
		lines = append(lines, m.markdownLines(string(doc.Body), width)...)
	}
	return lines
}

// questionStamp resolves a question's priority stamp word and style.
func (m Model) questionStamp(doc document.Document) (string, lipgloss.Style) {
	switch priority, _ := doc.Fields["priority"].(string); priority {
	case "critical":
		return "CRITICAL", m.styles.stampHeld
	case "high":
		return "HIGH", m.styles.stampAccent
	case "low":
		return "LOW", m.styles.stampMuted
	default:
		return "MEDIUM", m.styles.stampMuted
	}
}

func (m Model) questionRow(doc document.Document, selected bool, width int) string {
	label, stamp := m.questionStamp(doc)
	stampText := " " + label + " "
	text := fieldString(doc.Fields, "question", doc.ID)
	plain := stampText + " " + shortID(doc.ID) + "  " + text
	if selected {
		return m.styles.selected.Render(pad(xansi.Truncate(plain, width, "…"), width))
	}
	avail := max(0, width-lipgloss.Width(stampText)-1-8-2)
	renderedText := xansi.Truncate(text, avail, "…")
	if fieldString(doc.Fields, "status", "") == "resolved" {
		renderedText = m.styles.done.Render(renderedText)
	}
	return stamp.Render(stampText) + " " + m.styles.done.Render(shortID(doc.ID)) + "  " + renderedText
}

func (m Model) questionTitle(doc document.Document) string {
	priority := strings.ToUpper(fieldString(doc.Fields, "priority", "medium"))
	return shortID(doc.ID) + " · " + priority
}

// questionDetailLines renders one open question's case file: stamp
// row, the question text, anchor facts, then context and scopes.
func (m Model) questionDetailLines(doc document.Document, width int) []string {
	label, stamp := m.questionStamp(doc)
	status := strings.ToUpper(fieldString(doc.Fields, "status", "open"))
	lines := []string{stamp.Render(" "+label+" ") + " " + m.styles.stampMuted.Render(" "+status+" ")}
	lines = append(lines, "", m.styles.muted.Render("QUESTION"))
	lines = append(lines, m.markdownLines(fieldString(doc.Fields, "question", doc.ID), width)...)

	if taskID, _ := doc.Fields["task_id"].(string); taskID != "" {
		value := shortID(taskID)
		for _, task := range m.allTasks() {
			if task.Document.ID == taskID {
				value += "  " + fieldString(task.Document.Fields, "title", "")
				break
			}
		}
		lines = append(lines, "", labelLine("TASK", value))
	}
	if releaseID, _ := doc.Fields["release_id"].(string); releaseID != "" {
		lines = append(lines, labelLine("RELEASE", releaseID))
	}
	if resolutionID, _ := doc.Fields["resolution_decision_id"].(string); resolutionID != "" {
		lines = append(lines, labelLine("RESOLVED", shortID(resolutionID)))
	}
	if created, err := time.Parse(time.RFC3339, fieldString(doc.Fields, "created_at", "")); err == nil {
		lines = append(lines, labelLine("CREATED", formatAge(m.nowTime().Sub(created))+" ago"))
	}
	if body := strings.TrimSpace(string(doc.Body)); body != "" {
		lines = append(lines, "", m.styles.muted.Render("CONTEXT"))
		lines = append(lines, m.markdownLines(string(doc.Body), width)...)
	}
	scopeItems := make([]string, 0)
	for _, scope := range stringValues(doc.Fields["path_scopes"]) {
		scopeItems = append(scopeItems, "  · "+scope)
	}
	if len(scopeItems) > 0 {
		lines = append(lines, "", m.styles.muted.Render("SCOPES"))
		lines = append(lines, scopeItems...)
	}
	return lines
}

func (m Model) questionsBody(height int, detail bool) []string {
	items := m.visibleQuestions()
	title := "QUESTIONS"
	if m.questionsAll {
		title = "QUESTIONS · ALL"
	}
	if len(items) == 0 {
		lines := []string{"No open questions."}
		if !m.questionsAll && len(m.questions()) > 0 {
			lines = append(lines, m.styles.muted.Render("press a to show resolved questions"))
		}
		return m.card(title, m.width, height, true, lines)
	}
	if detail {
		doc, _ := m.selectedQuestion()
		lines := window(m.questionDetailLines(doc, m.width-4), m.scroll, max(1, height-2))
		return m.card(m.questionTitle(doc), m.width, height, true, lines)
	}
	if m.width >= 80 {
		leftWidth := min(50, max(30, m.width*40/100))
		rightWidth := m.width - leftWidth - 1
		rows := make([]string, 0, len(items))
		for i, doc := range items {
			rows = append(rows, m.questionRow(doc, i == m.questionIndex(), leftWidth-4))
		}
		left := m.card(title, leftWidth, height, true, rows)
		selected, _ := m.selectedQuestion()
		right := m.card(m.questionTitle(selected), rightWidth, height, false, m.questionDetailLines(selected, rightWidth-4))
		return joinColumns(left, right, leftWidth)
	}
	rows := make([]string, 0, len(items))
	for i, doc := range items {
		rows = append(rows, m.questionRow(doc, i == m.questionIndex(), m.width-4))
	}
	return m.card(title, m.width, height, true, rows)
}

// releaseStamp resolves a release's status stamp word and style: a
// planned release with blockers reads BLOCKED, a cut one CUT.
func (m Model) releaseStamp(doc document.Document) (string, lipgloss.Style) {
	if fieldString(doc.Fields, "status", "planned") == "cut" {
		return "CUT", m.styles.stampDone
	}
	if m.releaseBlocked(doc) {
		return "BLOCKED", m.styles.stampHeld
	}
	return "PLANNED", m.styles.stampMuted
}

func (m Model) releaseRow(doc document.Document, selected bool, width int) string {
	label, stamp := m.releaseStamp(doc)
	stampText := " " + label + " "
	name := fieldString(doc.Fields, "name", "Untitled release")
	if version := fieldString(doc.Fields, "version_tag", ""); version != "" {
		// Version precedes the name so the scan triad (stamp,
		// version, name) survives the narrow list column: the
		// name truncates, the version never does.
		name = version + "  " + name
	}
	// The row leads with the stamp and the name; the ID lives in
	// the case file, so the name survives the narrow list column.
	plain := stampText + " " + name
	if selected {
		return m.styles.selected.Render(pad(xansi.Truncate(plain, width, "…"), width))
	}
	avail := max(0, width-lipgloss.Width(stampText)-1)
	return stamp.Render(stampText) + " " + xansi.Truncate(name, avail, "…")
}

func releaseTitle(doc document.Document) string {
	return fieldString(doc.Fields, "name", shortID(doc.ID))
}

// releaseDetailLines renders one release's case file: stamp row, the
// register facts, its work set with live task statuses, blockers,
// open linked questions, and any body notes. Read-only: every value
// is passive historical record, never an action.
func (m Model) releaseDetailLines(doc document.Document, width int) []string {
	label, stamp := m.releaseStamp(doc)
	stampRow := stamp.Render(" " + label + " ")
	if forced, _ := doc.Fields["forced"].(bool); forced {
		stampRow += " " + m.styles.stampAccent.Render(" FORCED ")
	}
	lines := []string{stampRow}
	lines = append(lines, labelLine("ID", doc.ID), labelLine("PATH", doc.Path))
	if version := fieldString(doc.Fields, "version_tag", ""); version != "" {
		lines = append(lines, labelLine("VERSION", version))
	}
	if created, err := time.Parse(time.RFC3339, fieldString(doc.Fields, "created_at", "")); err == nil {
		lines = append(lines, labelLine("CREATED", formatAge(m.nowTime().Sub(created))+" ago"))
	}
	if cutAt := fieldString(doc.Fields, "cut_at", ""); cutAt != "" {
		cut := cutAt
		if parsed, err := time.Parse(time.RFC3339, cutAt); err == nil {
			cut = parsed.Format("2006-01-02")
		}
		lines = append(lines, labelLine("CUT", cut))
	}
	if commit := fieldString(doc.Fields, "git_commit", ""); commit != "" {
		lines = append(lines, labelLine("COMMIT", shortID(commit)))
	}
	if tag := fieldString(doc.Fields, "git_tag", ""); tag != "" {
		lines = append(lines, labelLine("TAG", tag))
	}
	if remote := fieldString(doc.Fields, "git_remote_url", ""); remote != "" {
		lines = append(lines, labelLine("REMOTE", remote))
	}

	section := func(heading string, items []string) {
		if len(items) == 0 {
			return
		}
		lines = append(lines, "", m.styles.muted.Render(heading))
		lines = append(lines, items...)
	}

	byID := make(map[string]Task)
	for _, task := range m.allTasks() {
		byID[task.Document.ID] = task
	}
	taskItems := make([]string, 0)
	for _, taskID := range stringValues(doc.Fields["task_ids"]) {
		if task, ok := byID[taskID]; ok {
			status := strings.ToUpper(strings.ReplaceAll(task.Status, "_", " "))
			taskItems = append(taskItems, "  · "+shortID(taskID)+"  "+fieldString(task.Document.Fields, "title", "")+"  ["+status+"]")
		} else {
			taskItems = append(taskItems, "  · "+shortID(taskID)+"  (not found)")
		}
	}
	section("TASKS", taskItems)

	if m.releaseBlocked(doc) {
		blockerTasks, blockerQuestions := m.releaseBlockers(doc)
		blockerItems := make([]string, 0, len(blockerTasks)+len(blockerQuestions))
		for _, task := range blockerTasks {
			status := strings.ToUpper(strings.ReplaceAll(task.Status, "_", " "))
			blockerItems = append(blockerItems, "  · "+shortID(task.Document.ID)+"  "+fieldString(task.Document.Fields, "title", "")+"  ["+status+"]")
		}
		for _, question := range blockerQuestions {
			blockerItems = append(blockerItems, "  · "+m.questionLine(question))
		}
		section("BLOCKERS", blockerItems)
	}

	linked := make(map[string]bool)
	for _, questionID := range stringValues(doc.Fields["question_ids"]) {
		linked[questionID] = true
	}
	questionItems := make([]string, 0)
	for _, question := range m.questions() {
		if linked[question.ID] && fieldString(question.Fields, "status", "") == "open" {
			questionItems = append(questionItems, "  · "+m.questionLine(question))
		}
	}
	section("OPEN QUESTIONS", questionItems)

	if body := strings.TrimSpace(string(doc.Body)); body != "" {
		lines = append(lines, "", m.styles.muted.Render("BODY"))
		lines = append(lines, m.markdownLines(body, width)...)
	}
	return lines
}

func (m Model) releasesBody(height int, detail bool) []string {
	items := m.releases()
	if len(items) == 0 {
		return m.card("RELEASES", m.width, height, true, []string{"No release documents found in this workspace."})
	}
	if detail {
		doc, _ := m.selectedRelease()
		lines := window(m.releaseDetailLines(doc, m.width-4), m.scroll, max(1, height-2))
		return m.card(releaseTitle(doc), m.width, height, true, lines)
	}
	if m.width >= 80 {
		leftWidth := min(50, max(30, m.width*40/100))
		rightWidth := m.width - leftWidth - 1
		rows := make([]string, 0, len(items))
		for i, doc := range items {
			rows = append(rows, m.releaseRow(doc, i == m.releaseIndex(), leftWidth-4))
		}
		left := m.card("RELEASES", leftWidth, height, true, rows)
		selected, _ := m.selectedRelease()
		right := m.card(releaseTitle(selected), rightWidth, height, false, m.releaseDetailLines(selected, rightWidth-4))
		return joinColumns(left, right, leftWidth)
	}
	rows := make([]string, 0, len(items))
	for i, doc := range items {
		rows = append(rows, m.releaseRow(doc, i == m.releaseIndex(), m.width-4))
	}
	return m.card("RELEASES", m.width, height, true, rows)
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
	width := max(1, m.width-4)
	lines := []string{m.searchQueryStrip(width)}
	switch {
	case m.searching:
		lines = append(lines, "", "Searching current workspace…")
	case m.searchError != "":
		lines = append(lines, "", m.styles.held.Render("! SEARCH UNAVAILABLE"))
		lines = append(lines, strings.Split(lipgloss.Wrap(m.searchError, width, " "), "\n")...)
		if m.searchResult.State.Stale {
			lines = append(lines, "Index is stale; old hits are withheld.", "Leave search and press r to refresh the workspace.")
		}
	case m.searchResult.Query == "":
		lines = append(lines, "", "Type a few words, then Enter to search.",
			m.styles.muted.Render("Tasks, decisions, questions and releases in this workspace."))
	default:
		lines = append(lines, m.searchResultLines(height, width)...)
	}
	return m.card("SEARCH", m.width, height, true, lines)
}

// searchQueryStrip renders the first content row: an amber slash and
// the query (with caret while typing) on the inset ground.
func (m Model) searchQueryStrip(width int) string {
	caret := ""
	if !m.searchMove {
		caret = "▏"
	}
	avail := max(1, width-2)
	full := m.searchQuery + caret
	if lipgloss.Width(full) > avail {
		runes := []rune(full)
		for len(runes) > 0 && lipgloss.Width("…"+string(runes)) > avail {
			runes = runes[1:]
		}
		full = "…" + string(runes)
	}
	text := pad(full, avail)
	return m.styles.accent.Render("/") + " " + m.styles.inset.Render(text)
}

// searchResultLines renders the worded results line and the hit rows
// under it. Capacity counts rendered rows, so the selected hit always
// expands whole inside the window and overflow is counted, never cut
// silently.
func (m Model) searchResultLines(height, width int) []string {
	results := m.searchResult.Results
	selected := max(0, min(m.selected, max(0, len(results)-1)))
	rowsCap := max(1, height-2-3)

	blocks := make([][]string, len(results))
	ranges := make([][2]int, len(results))
	flat := make([]string, 0, len(results))
	for i, hit := range results {
		block := m.searchHitLines(hit, i == selected, width)
		if i == selected && len(block) > rowsCap {
			block = block[:rowsCap]
		}
		ranges[i] = [2]int{len(flat), len(flat) + len(block)}
		blocks[i] = block
		flat = append(flat, block...)
	}

	start, end := 0, len(flat)
	if len(flat) > rowsCap && len(results) > 0 {
		selStart, selEnd := ranges[selected][0], ranges[selected][1]
		start = selStart
		for start > 0 && selEnd-(start-1) <= rowsCap {
			start--
		}
		end = min(len(flat), start+rowsCap)
		if cand := max(0, end-rowsCap); cand < start {
			start = cand
		}
	}
	above, below := 0, 0
	for _, r := range ranges {
		if r[1] <= start {
			above++
		} else if r[0] >= end {
			below++
		}
	}

	mode := "type"
	if m.searchMove {
		mode = "move"
	}
	summary := fmt.Sprintf("%d results", len(results))
	if len(results) == 1 {
		summary = "1 result"
	}
	if m.searchQuery != m.searchResult.Query {
		summary += fmt.Sprintf(" for %q", m.searchResult.Query)
	}
	summary += fmt.Sprintf(" · index %s · %s", freshness(m.searchResult.State.Fresh, m.searchResult.State.Stale), mode)
	if above > 0 {
		summary += fmt.Sprintf(" · +%d above", above)
	}
	if below > 0 {
		summary += fmt.Sprintf(" · +%d below", below)
	}

	lines := []string{"", m.styles.muted.Render(summary)}
	if len(results) == 0 {
		lines = append(lines, fmt.Sprintf("No matches for %q.", m.searchResult.Query))
	} else {
		lines = append(lines, flat[start:end]...)
	}
	return lines
}

// searchHitLines renders one hit: a compact one-line row, expanded
// with its wrapped snippet when selected.
func (m Model) searchHitLines(hit index.Hit, selected bool, width int) []string {
	word := pad(strings.ToUpper(hit.Kind), 8)
	title := hit.Title
	if title == "" {
		title = hit.Path
	}
	avail := max(1, width-12)
	pathShown := hit.Path != "" && 12+lipgloss.Width(title)+2+lipgloss.Width(hit.Path) <= width
	if pathShown {
		avail = max(1, avail-2-lipgloss.Width(hit.Path))
	}
	title = xansi.Truncate(title, avail, "…")

	var heading string
	if selected {
		plain := word + "  " + title
		if pathShown {
			plain += "  " + hit.Path
		}
		heading = m.styles.selected.Render(pad("▌ "+xansi.Truncate(plain, max(1, width-2), "…"), width))
	} else {
		heading = "  " + m.styles.muted.Render(word) + "  " + m.styles.ink.Render(title)
		if pathShown {
			heading += "  " + m.styles.muted.Render(hit.Path)
		}
	}
	lines := []string{heading}
	if !selected {
		return lines
	}
	var extra []string
	if hit.Path != "" && !pathShown {
		extra = append(extra, "  "+hit.Path)
	}
	if hit.Sealed {
		extra = append(extra, "  SEALED")
	}
	snippet := strings.Join(strings.Fields(hit.Snippet), " ")
	for _, line := range strings.Split(lipgloss.Wrap(snippet, max(1, width-2), " "), "\n") {
		extra = append(extra, "  "+line)
	}
	for _, line := range extra {
		lines = append(lines, m.styles.selected.Render(pad(xansi.Truncate(line, width, "…"), width)))
	}
	return lines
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
	lines := []string{"1  Glance cover", "2  Task docket", "3  Release records (read-only)", "d  Decision records", "Q  Open questions", "!  Validation and coordination diagnostics", "/  Search workspace: type, Enter to move, Enter to open", "r  Rescan current workspace and refresh index state", "j/k or arrows  Move through lists and documents", "Space  Fold or unfold the selected task branch", "a  Toggle Docket ready-only / all tasks (on Questions: open-only / all)", "Tab  Switch between narrow docket list and detail; on Glance, between ready tasks and attention", "Enter  Inspect the selected record", "y  Copy task path (@.dyad/tasks/… for prompts) · Y copy task ID", "a  Open guarded task actions (task detail)", "c  Claim a ready task", "h renew · e accept reviewed edit · u release", "x complete · v review · b block · o reopen", "i  Initialize missing workspace · c initialize coordinator", "R  Recover coordinator after checking prior workers", "?  This help · q quit", "", "Claims and caller identity are self-reported, not authentication."}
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
	fill := max(0, width-3-lipgloss.Width(name))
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

// tasksCardTitle names the active Docket task filter, mirroring the
// Questions page's LIST · ALL grammar.
func (m Model) tasksCardTitle() string {
	if m.tasksAll {
		return "TASKS · ALL"
	}
	return "TASKS · READY"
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
