package drawer

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/tui/render"
	"github.com/albetnov/dyad/internal/tui/termimage"
)

// Content is the card content: the load banner, the record list above a
// hairline, and the selected record's detail below it, padded to exactly rows
// lines.
func (m *Model) Content() []string {
	return m.lines(m.width, m.rows)
}

func (m *Model) lines(width, rows int) []string {
	if rows <= 0 {
		return nil
	}
	if m.preview.active {
		return m.previewLines(width, rows)
	}
	if m.ControlsOpen() {
		lines := append([]string{}, m.banner(width)...)
		lines = append(lines, m.controlLines(width)...)
		return m.padLines(lines, rows)
	}
	lines := make([]string, 0, rows)
	lines = append(lines, m.banner(width)...)

	list := m.listLines(width)
	if len(list) == 0 {
		if m.loading || m.err != nil {
			return m.padLines(lines, rows)
		}
		return m.padLines(append(lines, m.emptyLines()...), rows)
	}

	start, listRows := m.window()
	for i := start; i < len(list) && i < start+listRows; i++ {
		lines = append(lines, list[i])
	}
	lines = append(lines, m.styles.Rule.Render(strings.Repeat("\u2500", max(1, width))))

	detail := m.detailLines(width)
	detailRows := m.detailRows()
	detailStart := clamp(m.detail, 0, max(0, len(detail)-detailRows))
	for i := detailStart; i < len(detail) && i-detailStart < detailRows; i++ {
		lines = append(lines, detail[i])
	}
	return m.padLines(lines, rows)
}

// Marker is the content row carrying the selected record's tab, or -1.
func (m *Model) Marker() int {
	if !m.focus || m.kind == KindNone {
		return -1
	}
	if m.preview.active {
		top := len(m.noticeLines(m.width))
		if (m.preview.toc || m.railVisible()) && m.previewRows() > 0 {
			row := m.preview.section - m.tocWindow()
			if row >= 0 && row < m.previewRows() {
				return top + row
			}
		}
		return -1
	}
	if m.ControlsOpen() {
		return -1
	}
	if m.Len() == 0 {
		return -1
	}
	start, rows := m.window()
	if m.index < start || m.index >= start+rows {
		return -1
	}
	return len(m.banner(m.width)) + m.index - start
}

// Title is the name set into the card's top edge.
func (m *Model) Title() string {
	if m.preview.active {
		return m.preview.attachment.ID.String() + "  " + m.preview.attachment.Filename
	}
	switch m.kind {
	case KindDecisions:
		return "DECISIONS"
	case KindQuestions:
		return "QUESTIONS"
	case KindAttachments:
		return "ATTACHMENTS"
	default:
		return "RECORD"
	}
}

// RightLabel is the right-aligned label in the drawer's top edge.
func (m *Model) RightLabel() string {
	if m.preview.active {
		if m.preview.loading {
			return "loading"
		}
		if m.preview.err != nil {
			return "!"
		}
		if m.preview.kind == previewImage {
			return fmt.Sprintf("IMAGE %dx%d", m.preview.image.Width, m.preview.image.Height)
		}
		partial := ""
		if m.preview.truncated {
			partial = " \u00b7 PARTIAL"
		}
		switch {
		case !attachment.IsMarkdownMedia(m.preview.attachment.MediaType):
			return fmt.Sprintf("TEXT %dL%s", len(m.preview.lines), partial)
		case len(m.preview.sections) == 0:
			return "MARKDOWN" + partial
		case m.preview.toc:
			return fmt.Sprintf("TOC %d/%d%s", m.preview.section+1, len(m.preview.sections), partial)
		default:
			return fmt.Sprintf("MARKDOWN %d/%d%s", m.preview.section+1, len(m.preview.sections), partial)
		}
	}
	if m.loaded {
		if m.kind == KindQuestions || m.kind == KindDecisions {
			if m.ControlsOpen() {
				name := "FILTER"
				if m.control == controlSort {
					name = "SORT"
				}
				return fmt.Sprintf("%s %d/%d", name, m.controlIndex+1, len(m.ControlOptions()))
			}
			return fmt.Sprintf("%s · %s · %d", m.ActiveFilter(), m.ActiveSort(), m.Len())
		}
		return fmt.Sprint(m.Len())
	}
	return ""
}

func (m *Model) controlLines(width int) []string {
	options := m.ControlOptions()
	lines := make([]string, 0, len(options)+2)
	name := "FILTER"
	if m.control == controlSort {
		name = "SORT"
	}
	lines = append(lines, m.styles.Muted.Render("Choose "+strings.ToLower(name)+" · enter apply · esc back"))
	active := m.activeControlIndex()
	for i, option := range options {
		mark := "[ ] "
		if i == active {
			mark = "[x] "
		}
		spans := []render.Span{{Text: mark, Style: m.styles.Muted}, {Text: option}}
		lines = append(lines, m.row(width, i == m.controlIndex, spans...))
	}
	return lines
}

// listRows is the number of list lines the card shows above the detail half of
// the same card.
func (m *Model) listRows() int {
	height := max(1, m.rows)
	return max(1, height-max(1, height/2)-1)
}

// detailRows is the height of the selected record's detail half.
func (m *Model) detailRows() int {
	return max(1, max(1, m.rows)/2)
}

// banner is the load, failure, or action state above the content.
func (m *Model) banner(width int) []string {
	var lines []string
	if m.loading && !m.loaded {
		lines = append(lines, m.styles.Muted.Render("loading..."))
	}
	if m.err != nil {
		for _, line := range render.Wrap("! "+m.err.Error(), max(1, width)) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	lines = append(lines, m.noticeLines(width)...)
	return lines
}

// noticeLines renders an action failure above the reader or list.
func (m *Model) noticeLines(width int) []string {
	if m.notice == nil {
		return nil
	}
	lines := make([]string, 0, 2)
	for _, line := range render.Wrap("! "+m.notice.Error(), max(1, width)) {
		lines = append(lines, m.styles.Held.Render(line))
	}
	return lines
}

// window resolves the visible slice of the record list.
func (m *Model) window() (start, rows int) {
	rows = max(1, m.listRows()-len(m.banner(m.width)))
	start = clamp(m.offset, 0, max(0, m.Len()-rows))
	return start, rows
}

func (m *Model) padLines(lines []string, height int) []string {
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), height)]
}

func (m *Model) listLines(width int) []string {
	switch m.kind {
	case KindDecisions:
		lines := make([]string, 0, len(m.decisions))
		idWidth := render.DecisionIDWidth(m.decisions)
		for i, d := range m.decisions {
			spans := []render.Span{
				{Text: fmt.Sprintf("%-*s  ", idWidth, d.Number.String()), Style: m.styles.Muted},
				render.DecisionChip(m.styles, d.Status),
				{Text: "  " + d.Title},
			}
			lines = append(lines, m.row(width, i == m.index, spans...))
		}
		return lines
	case KindQuestions:
		lines := make([]string, 0, len(m.questions))
		idWidth := render.QuestionIDWidth(m.questions)
		for i, q := range m.questions {
			spans := []render.Span{
				{Text: fmt.Sprintf("%-*s  ", idWidth, q.Number.String()), Style: m.styles.Muted},
				render.PriorityChip(m.styles, q.Priority),
				{Text: "  " + q.Question},
			}
			lines = append(lines, m.row(width, i == m.index, spans...))
		}
		return lines
	case KindAttachments:
		lines := make([]string, 0, len(m.attachments))
		for i, item := range m.attachments {
			spans := []render.Span{
				render.AttachmentChip(m.styles, item.MediaType),
				{Text: "  " + item.ID.String(), Style: m.styles.Muted},
				{Text: "  " + item.Filename},
			}
			lines = append(lines, m.row(width, i == m.index, spans...))
		}
		return lines
	default:
		return nil
	}
}

// emptyLines teaches the surface when a list holds nothing yet.
func (m *Model) emptyLines() []string {
	if m.kind != KindAttachments {
		if m.kind == KindQuestions && len(m.allQuestions) > 0 {
			return []string{m.styles.Muted.Render("No questions match " + m.ActiveFilter() + ". Press f to change filter.")}
		}
		if m.kind == KindDecisions && len(m.allDecisions) > 0 {
			return []string{m.styles.Muted.Render("No decisions match " + m.ActiveFilter() + ". Press f to change filter.")}
		}
		return []string{m.styles.Muted.Render("No records yet.")}
	}
	if !m.attachmentTask.Valid() {
		return []string{m.styles.Muted.Render("No files attached.")}
	}
	lines := []string{
		m.styles.Ink.Render("No files attached to " + m.attachmentTask.String() + "."),
		"",
	}
	for _, line := range render.Wrap(
		"dyad attachment add "+m.attachmentTask.String()+" PATH",
		m.width,
	) {
		lines = append(lines, m.styles.Muted.Render(line))
	}
	return lines
}

// imageLines renders the placeholder block over the card's own ground: the
// image is centered, one metadata line sits directly under it when the card
// has room, and every cell outside the block stays empty.
func (m *Model) imageLines(width, rows int) []string {
	p := &m.preview
	placeholder, ok := termimage.PlaceholderRows(p.imageID, p.imageCols, p.imageRows, m.imageProfile)
	if !ok {
		return m.imageUnavailableLines(width, rows)
	}
	meta := m.imageMetaVisible() && rows >= 2
	area := rows
	if meta {
		area--
	}
	if area < p.imageRows {
		return m.imageUnavailableLines(width, rows)
	}

	block := p.imageRows
	if meta {
		block++
	}
	lines := make([]string, 0, rows)
	top := max(0, (rows-block)/2)
	for range top {
		lines = append(lines, "")
	}
	left := max(0, (width-p.imageCols)/2)
	for _, row := range placeholder {
		lines = append(lines, strings.Repeat(" ", left)+row)
	}
	if meta {
		label := imageLabel(p.attachment.MediaType) + " \u00b7 " + render.FormatBytes(p.image.Size)
		label = ansi.Truncate(label, width, "..")
		pad := max(0, (width-lipgloss.Width(label))/2)
		lines = append(lines, strings.Repeat(" ", pad)+m.styles.Muted.Render(label))
	}
	return m.padLines(lines, rows)
}

// imageUnavailableLines explains a defensive failure instead of painting a
// broken placeholder block.
func (m *Model) imageUnavailableLines(width, rows int) []string {
	lines := []string{m.styles.Muted.Render("inline preview unavailable")}
	for _, line := range render.Wrap("o opens the file in the system file manager", width) {
		lines = append(lines, m.styles.Muted.Render(line))
	}
	return m.padLines(lines, rows)
}

func imageLabel(mediaType string) string {
	if _, subtype, ok := strings.Cut(mediaType, "/"); ok {
		return strings.ToUpper(subtype)
	}
	return strings.ToUpper(mediaType)
}

// previewCache keyed by revision, width, section, and layout. Markdown
// rendering is the expensive step, so it is reused across frames.
type previewCache struct {
	key   string
	lines []string
}

// previewLines lays out the attachment reader: an optional ToC rail beside
// the rendered body, or a full-width ToC mode on narrow cards.
func (m *Model) previewLines(width, rows int) []string {
	notice := m.noticeLines(width)
	rows = max(1, rows-len(notice))
	out := make([]string, 0, len(notice)+rows)
	out = append(out, notice...)

	p := &m.preview
	switch {
	case p.loading:
		out = append(out, m.styles.Muted.Render("loading..."))
		return m.padLines(out, len(notice)+rows)
	case p.err != nil:
		for _, line := range render.Wrap("! "+p.err.Error(), max(1, width)) {
			out = append(out, m.styles.Held.Render(line))
		}
		return m.padLines(out, len(notice)+rows)
	}

	if p.kind == previewImage {
		out = append(out, m.imageLines(width, rows)...)
		return m.padLines(out, len(notice)+rows)
	}

	if p.toc {
		toc := m.tocLines(width)
		start := m.tocWindow()
		for i := start; i < len(toc) && i < start+rows; i++ {
			out = append(out, toc[i])
		}
		return m.padLines(out, len(notice)+rows)
	}

	body := m.previewBody()
	bodyStart := clamp(p.offset, 0, max(0, len(body)-rows))
	if m.railVisible() {
		tocWidth := clamp(width/3, 18, 26)
		bodyWidth := max(1, width-tocWidth-3)
		toc := m.tocLines(tocWidth)
		tocStart := m.tocWindow()
		for i := range rows {
			left := strings.Repeat(" ", tocWidth)
			if tocStart+i < len(toc) {
				left = toc[tocStart+i]
			}
			right := ""
			if bodyStart+i < len(body) {
				right = body[bodyStart+i]
			}
			out = append(out, render.PadRight(left, tocWidth)+" "+
				m.styles.Rule.Render("\u2502")+" "+render.PadRight(right, bodyWidth))
		}
		return m.padLines(out, len(notice)+rows)
	}

	for i := bodyStart; i < len(body) && i-bodyStart < rows; i++ {
		out = append(out, body[i])
	}
	return m.padLines(out, len(notice)+rows)
}

// previewBody renders the whole document or text window. Markdown headings are
// rendered in document order so the ToC can jump to a section's body without
// repeating a parent's subtree.
func (m *Model) previewBody() []string {
	p := &m.preview
	width := m.previewBodyWidth()
	key := fmt.Sprintf("%d:%d:%t", p.attachment.ID, m.width, m.railVisible())
	if p.cache.key == key {
		return p.cache.lines
	}

	var lines []string
	p.offsets = nil
	if len(p.data) == 0 {
		lines = []string{m.styles.Muted.Render("empty file")}
	} else {
		switch {
		case attachment.IsMarkdownMedia(p.attachment.MediaType):
			if len(p.sections) == 0 {
				rendered, err := render.Markdown(string(p.data), width, m.styles.Markdown)
				if err != nil {
					for _, line := range render.Wrap("! "+err.Error(), width) {
						lines = append(lines, m.styles.Held.Render(line))
					}
				} else {
					lines = rendered
				}
			} else {
				lines = m.renderMarkdownOutline(width)
			}
		default:
			lines = m.previewTextLines(width)
		}
	}
	if p.truncated {
		note := fmt.Sprintf("preview truncated at %s of %s \u00b7 o opens the full file",
			render.FormatBytes(int64(len(p.data))), render.FormatBytes(p.size))
		lines = append(lines, "")
		for _, line := range render.Wrap(note, width) {
			lines = append(lines, m.styles.Muted.Render(line))
		}
	}
	if len(lines) == 0 {
		lines = []string{m.styles.Muted.Render("empty file")}
	}
	p.cache = previewCache{key: key, lines: lines}
	return lines
}

// renderMarkdownOutline renders each heading with its own body, in order, and
// records the body offset of every ToC entry. The concatenation reconstructs
// the document without duplicating a parent's subsections.
func (m *Model) renderMarkdownOutline(width int) []string {
	p := &m.preview
	body := make([]string, 0, len(p.lines))
	p.offsets = make([]int, len(p.sections))

	if first := p.sections[0].StartLine; first > 1 {
		prelude := strings.Join(p.lines[:min(first-1, len(p.lines))], "")
		if rendered, err := render.Markdown(prelude, width, m.styles.Markdown); err == nil {
			body = append(body, rendered...)
		}
	}

	for i, section := range p.sections {
		start := clamp(section.StartLine-1, 0, len(p.lines))
		end := len(p.lines)
		if i+1 < len(p.sections) {
			end = p.sections[i+1].StartLine - 1
		}
		end = clamp(end, start, len(p.lines))
		segment := strings.Join(p.lines[start:end], "")
		rendered, err := render.Markdown(segment, width, m.styles.Markdown)
		if err != nil {
			rendered = nil
			for _, line := range render.Wrap("! "+err.Error(), width) {
				rendered = append(rendered, m.styles.Held.Render(line))
			}
		}
		if len(rendered) > 0 && len(body) > 0 && body[len(body)-1] != "" {
			body = append(body, "")
		}
		p.offsets[i] = len(body)
		body = append(body, rendered...)
	}
	return body
}

// previewBodyWidth is the rendered width beside a ToC rail.
func (m *Model) previewBodyWidth() int {
	if m.railVisible() {
		return max(1, m.width-clamp(m.width/3, 18, 26)-3)
	}
	return max(1, m.width)
}

// railVisible reports whether the ToC earns a permanent column. Below 60
// content cells the body keeps the whole card and t opens the full-width ToC.
func (m *Model) railVisible() bool {
	return len(m.preview.sections) > 0 && !m.preview.toc && m.width >= 60
}

// tocWindow is the first visible ToC row.
func (m *Model) tocWindow() int {
	rows := m.previewRows()
	return clamp(m.preview.tocOffset, 0, max(0, len(m.preview.sections)-rows))
}

// tocLines renders the Markdown section list. Level one is bold ink, deeper
// levels recede, and indentation carries the hierarchy.
func (m *Model) tocLines(width int) []string {
	lines := make([]string, 0, len(m.preview.sections))
	indentCap := max(0, (width-8)/2)
	for i, section := range m.preview.sections {
		indent := min((section.Level-1)*2, indentCap)
		style := m.styles.Muted
		if section.Level == 1 {
			style = m.styles.Ink
		}
		text := strings.Repeat(" ", max(0, indent)) + section.Title
		lines = append(lines, m.row(width, i == m.preview.section, render.Span{Text: text, Style: style}))
	}
	return lines
}

const previewGutter = 5

// previewTextLines renders plain text and code with a muted line-number gutter.
func (m *Model) previewTextLines(width int) []string {
	bodyWidth := max(1, width-previewGutter)
	lines := make([]string, 0, len(m.preview.lines))
	for i, raw := range m.preview.lines {
		text := strings.TrimSuffix(raw, "\n")
		text = strings.TrimSuffix(text, "\r")
		text = strings.ReplaceAll(text, "\t", "    ")
		wrapped := wrapLine(text, bodyWidth)
		for j, line := range wrapped {
			if j == 0 {
				lines = append(lines, m.styles.Muted.Render(fmt.Sprintf("%*d ", previewGutter, i+1))+line)
				continue
			}
			lines = append(lines, strings.Repeat(" ", previewGutter)+line)
		}
	}
	return lines
}

// wrapLine preserves indentation for code-like lines and word-wraps prose.
func wrapLine(text string, width int) []string {
	if text == "" {
		return []string{""}
	}
	var wrapped string
	if strings.HasPrefix(text, " ") || !strings.Contains(text, " ") {
		wrapped = ansi.Hardwrap(text, width, true)
	} else {
		wrapped = ansi.Wrap(text, width, " ")
	}
	return strings.Split(wrapped, "\n")
}

// row is one record line: the selected record carries the fill in the focused
// card and an underline in the unfocused one.
func (m *Model) row(width int, selected bool, spans ...render.Span) string {
	base := lipgloss.NewStyle()
	if selected {
		base = m.styles.UnfocusedRow
		if m.focus {
			base = m.styles.SelectedRow
		}
	}
	return render.Spans(width, base, spans...)
}

func (m *Model) detailLines(width int) []string {
	switch m.kind {
	case KindDecisions:
		if m.index < 0 || m.index >= len(m.decisions) {
			return nil
		}
		return m.decisionDetail(m.decisions[m.index], width)
	case KindQuestions:
		if m.index < 0 || m.index >= len(m.questions) {
			return nil
		}
		return m.questionDetail(m.questions[m.index], width)
	case KindAttachments:
		if m.index < 0 || m.index >= len(m.attachments) {
			return nil
		}
		return m.attachmentDetail(m.attachments[m.index], width)
	default:
		return nil
	}
}

func (m *Model) decisionDetail(d decision.Decision, width int) []string {
	lines := appendWrappedTitle(nil, d.Number.String()+"  "+d.Title, width, m.styles.Ink)
	lines = append(lines, "")
	lines = append(lines, m.detailText("STATUS", d.Status.String(), width)...)
	lines = append(lines, m.detailText("CONTEXT", d.Context, width)...)
	lines = append(lines, m.detailText("DECISION", d.Decision, width)...)
	lines = append(lines, m.detailList("OPTIONS", d.OptionsConsidered, width)...)
	lines = append(lines, m.detailText("CONSEQS", d.Consequences, width)...)
	lines = append(lines, m.detailText("SCOPES", strings.Join(d.PathScopes, "  "), width)...)
	return lines
}

func (m *Model) questionDetail(q question.Question, width int) []string {
	lines := appendWrappedTitle(nil, q.Number.String()+"  "+q.Question, width, m.styles.Ink)
	lines = append(lines, "")
	lines = append(lines, m.detailText("PRIORITY", q.Priority.String(), width)...)
	lines = append(lines, m.detailText("STATUS", q.Status.String(), width)...)
	if q.TaskID != nil {
		lines = append(lines, m.detailText("TASK", q.TaskID.String(), width)...)
	}
	lines = append(lines, m.detailText("CONTEXT", q.Context, width)...)
	lines = append(lines, m.detailText("SCOPES", strings.Join(q.PathScopes, "  "), width)...)
	return lines
}

// appendWrappedTitle keeps the complete selected record title visible in the
// detail pane, including when the drawer is narrow.
func appendWrappedTitle(lines []string, title string, width int, style lipgloss.Style) []string {
	width = max(1, width)
	prefix, body, hasSeparator := strings.Cut(title, "  ")
	if !hasSeparator {
		for _, line := range render.Wrap(title, width) {
			lines = append(lines, style.Render(line))
		}
		return lines
	}

	words := strings.Fields(body)
	firstWidth := max(1, width-lipgloss.Width(prefix)-2)
	firstLines := render.Wrap(strings.Join(words, " "), firstWidth)
	if len(firstLines) == 0 {
		return append(lines, style.Render(prefix))
	}
	lines = append(lines, style.Render(prefix+"  "+firstLines[0]))
	consumed := len(strings.Fields(firstLines[0]))
	if consumed < len(words) {
		for _, line := range render.Wrap(strings.Join(words[consumed:], " "), width) {
			lines = append(lines, style.Render(line))
		}
	}
	return lines
}

func (m *Model) attachmentDetail(a attachment.Attachment, width int) []string {
	lines := []string{m.styles.Ink.Render(a.ID.String() + "  " + a.Filename), ""}
	lines = append(lines, m.detailText("TYPE", a.MediaType, width)...)
	lines = append(lines, m.detailText("SIZE", render.FormatBytes(a.Size), width)...)
	if attachment.IsTextMedia(a.MediaType) {
		preview := "enter \u00b7 text reader"
		if attachment.IsMarkdownMedia(a.MediaType) {
			preview = "enter \u00b7 Markdown + ToC"
		}
		lines = append(lines, m.detailText("PREVIEW", preview, width)...)
		lines = append(lines, m.detailText("OPEN", "o \u00b7 system file manager", width)...)
	} else if m.imageSupport && attachment.SupportsImagePreview(a.MediaType) {
		lines = append(lines, m.detailText("PREVIEW", "enter \u00b7 image reader", width)...)
		lines = append(lines, m.detailText("OPEN", "o \u00b7 system file manager", width)...)
	} else {
		lines = append(lines, m.detailText("OPEN", "enter or o \u00b7 system file manager", width)...)
	}
	lines = append(lines, m.detailText("CAPTION", a.Caption, width)...)
	lines = append(lines, m.detailText("URI", a.URI(), width)...)
	lines = append(lines, m.detailText("PATH", a.Path, width)...)
	return lines
}

// detailStamp renders a labelled chip in the detail half.
func (m *Model) detailStamp(label string, chip render.Span) string {
	return m.styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, label)) + "  " + chip.Render()
}

// detailStampValue renders a labelled chip followed by a muted value.
func (m *Model) detailStampValue(label string, chip render.Span, value string) string {
	line := m.detailStamp(label, chip)
	if strings.TrimSpace(value) == "" {
		return line
	}
	return line + "  " + m.styles.Muted.Render(value)
}

// detailText wraps a labelled value into the drawer's label column.
func (m *Model) detailText(label, value string, width int) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	valueWidth := max(1, width-render.LabelWidth-2)
	wrapped := render.Wrap(value, valueWidth)
	lines := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, m.styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, label))+"  "+line)
			continue
		}
		lines = append(lines, strings.Repeat(" ", render.LabelWidth+2)+line)
	}
	return lines
}

func (m *Model) detailList(label string, values []string, width int) []string {
	if len(values) == 0 {
		return nil
	}
	lines := []string{m.styles.Muted.Render(label)}
	indent := "  "
	valueWidth := max(1, width-lipgloss.Width(indent))
	for _, value := range values {
		for _, line := range render.Wrap(value, valueWidth) {
			lines = append(lines, indent+line)
		}
	}
	return lines
}
