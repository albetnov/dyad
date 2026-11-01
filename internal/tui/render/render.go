// Package render draws the shell's shared text primitives: spans, card
// frames, state chips, wrapped copy, and the meters' duration figures.
package render

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// LabelWidth is the masthead's label column.
const LabelWidth = 8

// Span is one run of text that shares the surrounding base style. A span owns
// only the attributes it means: the base supplies the rest.
type Span struct {
	Text  string
	Style lipgloss.Style
}

// Render draws a span's text with its own style. Spans never hold pre-rendered
// escape codes, so an enclosing style cannot mangle a nested one.
func (s Span) Render() string {
	return s.Style.Render(s.Text)
}

// Spans renders spans over a shared base and pads the remainder to width. Every
// span inherits the base's unset attributes, so backgrounds and underlines stay
// continuous across the resets each span emits.
func Spans(width int, base lipgloss.Style, spans ...Span) string {
	if width <= 0 {
		return ""
	}
	var builder strings.Builder
	remaining := width
	for _, s := range spans {
		if remaining <= 0 {
			break
		}
		text := ansi.Truncate(s.Text, remaining, "")
		if text == "" {
			continue
		}
		builder.WriteString(s.Style.Inherit(base).Render(text))
		remaining -= lipgloss.Width(text)
	}
	if remaining > 0 {
		builder.WriteString(base.Render(strings.Repeat(" ", remaining)))
	}
	return builder.String()
}

// Chip is a filled state stamp. The surrounding spaces belong to the chip, so
// colour and monochrome layouts stay cell-identical.
func Chip(text string, style lipgloss.Style) Span {
	return Span{Text: " " + text + " ", Style: style}
}

// CountChip renders a live count as a stamp, muted while it measures nothing.
func CountChip(styles theme.Styles, count int, label string, vivid lipgloss.Style) string {
	if count == 0 {
		return Chip("0 "+label, styles.ChipMuted).Render()
	}
	return Chip(strconv.Itoa(count)+" "+label, vivid).Render()
}

// StatusChip stamps a task status.
func StatusChip(styles theme.Styles, status task.Status) Span {
	label, style := "OPEN", styles.ChipMuted
	switch status {
	case task.StatusInProgress:
		label, style = "IN PROGRESS", styles.ChipMotion
	case task.StatusAwaitingReview:
		label, style = "REVIEW", styles.ChipHeld
	case task.StatusBlocked:
		label, style = "BLOCKED", styles.ChipHeld
	case task.StatusDone:
		label = "DONE"
	case task.StatusCancelled:
		label = "CANCELLED"
	}
	return Chip(label, style)
}

// DecisionChip stamps a decision status; only a proposal asks for attention.
func DecisionChip(styles theme.Styles, status decision.Status) Span {
	style := styles.ChipMuted
	if status == decision.StatusProposed {
		style = styles.ChipAccent
	}
	return Chip(strings.ToUpper(status.String()), style)
}

// ReleaseChip stamps a release status; a planned milestone still asks for a
// cut, while a cut one is settled.
func ReleaseChip(styles theme.Styles, status release.Status) Span {
	style := styles.ChipMuted
	if status == release.StatusPlanned {
		style = styles.ChipAccent
	}
	return Chip(strings.ToUpper(status.String()), style)
}

// PriorityChip stamps a question priority; high and critical are held work.
func PriorityChip(styles theme.Styles, priority question.Priority) Span {
	style := styles.ChipMuted
	switch priority {
	case question.PriorityHigh, question.PriorityCritical:
		style = styles.ChipHeld
	}
	return Chip(strings.ToUpper(priority.String()), style)
}

// SearchChip stamps the record family a finder result belongs to. The family
// is a category, not a state, so every kind uses the quiet chip.
func SearchChip(styles theme.Styles, kind search.Kind) Span {
	label := "FILE"
	switch kind {
	case search.KindTask:
		label = "TASK"
	case search.KindDecision:
		label = "ADR"
	case search.KindQuestion:
		label = "ASK"
	}
	return Chip(label, styles.ChipMuted)
}

// AttachmentChip stamps an attachment's family from its media type. The exact
// media type remains available in the drawer's detail.
func AttachmentChip(styles theme.Styles, mediaType string) Span {
	label := "FILE"
	switch {
	case mediaType == "application/json", mediaType == "application/yaml",
		mediaType == "application/toml", mediaType == "application/xml":
		label = "DATA"
	case strings.HasPrefix(mediaType, "text/"):
		label = "TEXT"
	case strings.HasPrefix(mediaType, "image/"):
		label = "IMAGE"
	}
	return Chip(label, styles.ChipMuted)
}

// FormatBytes renders a file size in the shortest whole unit that stays
// honest: bytes, KiB, MiB, or GiB.
func FormatBytes(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%d KiB", size/1024)
	case size < 1024*1024*1024:
		return fmt.Sprintf("%d MiB", size/(1024*1024))
	default:
		return fmt.Sprintf("%d GiB", size/(1024*1024*1024))
	}
}

// CardSpec describes one card frame: its name set into the top edge, an
// optional right-aligned label in that edge, the frame weight, the exact cell
// size, and the content row that carries the selected-row tab.
type CardSpec struct {
	Title   string
	Right   string
	Focused bool
	Width   int
	Height  int
	Marker  int
}

// CardLines frames content into exactly spec.Height lines of exactly
// spec.Width cells. Focus is a double-ruled file; everything else is rounded.
func CardLines(styles theme.Styles, spec CardSpec, content []string) []string {
	if spec.Width < 1 || spec.Height < 1 {
		return nil
	}
	if spec.Width < 8 || spec.Height < 3 {
		return plainLines(content, spec.Width, spec.Height)
	}

	border := lipgloss.RoundedBorder()
	edge := styles.Border
	title := styles.CardTitle
	if spec.Focused {
		border = lipgloss.DoubleBorder()
		edge = styles.FocusBorder
		title = styles.FocusTitle
	}

	lines := make([]string, 0, spec.Height)
	lines = append(lines, cardTop(border, edge, title, spec))

	contentWidth := spec.Width - 4
	for i := range spec.Height - 2 {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		body := PadRight(ansi.Truncate(line, contentWidth, "..."), contentWidth)
		pad := " "
		if i == spec.Marker {
			pad = styles.Marker.Render("\u258c")
		}
		lines = append(lines, edge.Render(border.Left)+pad+body+" "+edge.Render(border.Right))
	}

	lines = append(lines, edge.Render(border.BottomLeft+strings.Repeat(border.Bottom, spec.Width-2)+border.BottomRight))
	return lines
}

// cardTop draws the top edge with the card's name and its right-aligned label.
// The right label is dropped before the name loses its room.
func cardTop(border lipgloss.Border, edge, title lipgloss.Style, spec CardSpec) string {
	inner := spec.Width - 2
	suffix := ""
	if spec.Right != "" {
		suffix = " " + spec.Right + " " + border.Top
	}
	budget := inner - 3 - lipgloss.Width(suffix)
	if budget < 3 {
		suffix = ""
		budget = inner - 3
	}
	label := ""
	if spec.Title != "" && budget >= 3 {
		label = ansi.Truncate(spec.Title, budget, "..")
	}
	if label == "" {
		return edge.Render(border.TopLeft + strings.Repeat(border.Top, inner) + border.TopRight)
	}
	fill := max(0, inner-lipgloss.Width(label)-3-lipgloss.Width(suffix))
	return edge.Render(border.TopLeft+border.Top+" ") + title.Render(label) +
		edge.Render(" "+strings.Repeat(border.Top, fill)+suffix+border.TopRight)
}

// plainLines is the defensive fallback for a card smaller than its frame: the
// content is clipped instead of drawing a broken border.
func plainLines(content []string, width, height int) []string {
	lines := make([]string, 0, max(1, height))
	for i := range height {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		lines = append(lines, PadRight(ansi.Truncate(line, max(0, width), ""), max(0, width)))
	}
	return lines
}

// Frame truncates, pads, and joins lines into exactly height rows of exactly
// width cells.
func Frame(lines []string, width, height int) string {
	out := make([]string, 0, height)
	for i := range min(height, len(lines)) {
		out = append(out, PadRight(ansi.Truncate(lines[i], width, "..."), width))
	}
	for len(out) < height {
		out = append(out, strings.Repeat(" ", width))
	}
	return strings.Join(out, "\n")
}

// PadRight pads s to width display cells.
func PadRight(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

// Wrap breaks text into lines no wider than width. Paragraph breaks in the
// source become blank lines.
func Wrap(text string, width int) []string {
	width = max(1, width)
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			if lipgloss.Width(word) > width {
				word = ansi.Truncate(word, width, "...")
			}
			switch {
			case line == "":
				line = word
			case lipgloss.Width(line)+1+lipgloss.Width(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// InputSpans lays out a single-line value and, while focused, its caret. The
// window follows the cursor so long values stay editable. Every span holds plain
// text, so an enclosing well or inset style cannot mangle a nested one.
func InputSpans(styles theme.Styles, value string, cursor, width int, focused bool) []Span {
	if width <= 0 {
		return nil
	}
	if !focused {
		return []Span{{Text: ansi.Truncate(value, width, "...")}}
	}

	runes := []rune(value)
	cursor = clamp(cursor, 0, len(runes))
	start := 0
	for start < cursor && lipgloss.Width(string(runes[start:cursor])) > width-1 {
		start++
	}
	prefix := string(runes[start:cursor])
	// The caret drops any inherited underline: lipgloss draws a space under
	// an underline without reverse, which would erase the caret's only
	// attribute in a monochrome terminal.
	spans := []Span{{Text: prefix}, {Text: " ", Style: styles.Caret.Underline(false)}}
	if tailWidth := width - lipgloss.Width(prefix) - 1; cursor < len(runes) && tailWidth > 0 {
		spans = append(spans, Span{Text: ansi.Truncate(string(runes[cursor:]), tailWidth, "")})
	}
	return spans
}

// Dim fades an already-rendered line so it reads behind an overlay. The deck's
// nested styles reset attributes inside the line, so faint is reapplied after
// every reset rather than wrapping the line once.
func Dim(line string) string {
	if line == "" {
		return line
	}
	line = strings.ReplaceAll(line, "\x1b[m", "\x1b[m\x1b[2m")
	line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m\x1b[2m")
	return "\x1b[2m" + line + "\x1b[22m"
}

// FormatSpan renders a meter scale in the shortest honest unit.
func FormatSpan(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%02d", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd%02d", int(d.Hours())/24, int(d.Hours())%24)
	}
}

// MastheadRow is one label-and-value line of a case file.
func MastheadRow(styles theme.Styles, label, value string) string {
	return styles.Muted.Render(fmt.Sprintf("%-*s", LabelWidth, label)) + "  " + value
}

// SectionLabel is a tracked uppercase section heading.
func SectionLabel(styles theme.Styles, text string) string {
	return styles.Muted.Render(text)
}

// JoinNonEmpty drops empty values and joins the rest with separator.
func JoinNonEmpty(separator string, values ...string) string {
	kept := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			kept = append(kept, value)
		}
	}
	return strings.Join(kept, separator)
}

// DerefString reads a nullable label, treating nil as empty.
func DerefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// DecisionIDWidth is the width shared by decision IDs in a listing.
func DecisionIDWidth(decisions []decision.Decision) int {
	width := 0
	for _, d := range decisions {
		width = max(width, lipgloss.Width(d.ID.String()))
	}
	return width
}

// QuestionIDWidth is the width shared by question IDs in a listing.
func QuestionIDWidth(questions []question.Question) int {
	width := 0
	for _, q := range questions {
		width = max(width, lipgloss.Width(q.ID.String()))
	}
	return width
}

// ReleaseIDWidth is the width shared by release IDs in a listing.
func ReleaseIDWidth(releases []release.Detail) int {
	width := 0
	for _, item := range releases {
		width = max(width, lipgloss.Width(item.Release.ID.String()))
	}
	return width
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
