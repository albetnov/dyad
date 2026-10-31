package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

// span is one run of text that shares the surrounding base style. A span owns
// only the attributes it means: the base supplies the rest.
type span struct {
	text  string
	style lipgloss.Style
}

// renderSpans renders spans over a shared base and pads the remainder to
// width. Every span inherits the base's unset attributes, so backgrounds and
// underlines stay continuous across the resets each span emits.
func renderSpans(width int, base lipgloss.Style, spans ...span) string {
	if width <= 0 {
		return ""
	}
	var builder strings.Builder
	remaining := width
	for _, s := range spans {
		if remaining <= 0 {
			break
		}
		text := ansi.Truncate(s.text, remaining, "")
		if text == "" {
			continue
		}
		builder.WriteString(s.style.Inherit(base).Render(text))
		remaining -= lipgloss.Width(text)
	}
	if remaining > 0 {
		builder.WriteString(base.Render(strings.Repeat(" ", remaining)))
	}
	return builder.String()
}

// cardSpec describes one card frame: its name set into the top edge, an
// optional right-aligned label in that edge, the frame weight, the exact cell
// size, and the content row that carries the selected-row tab.
type cardSpec struct {
	title   string
	right   string
	focused bool
	width   int
	height  int
	marker  int
}

// render draws a span's text with its own style. Spans never hold pre-rendered
// escape codes, so an enclosing style cannot mangle a nested one.
func (s span) render() string {
	return s.style.Render(s.text)
}

// chip is a filled state stamp. The surrounding spaces belong to the chip, so
// colour and monochrome layouts stay cell-identical.
func chip(text string, style lipgloss.Style) span {
	return span{text: " " + text + " ", style: style}
}

// countChip renders a live count as a stamp, muted while it measures nothing.
func (m Model) countChip(count int, label string, vivid lipgloss.Style) string {
	if count == 0 {
		return chip("0 "+label, m.styles.ChipMuted).render()
	}
	return chip(strconv.Itoa(count)+" "+label, vivid).render()
}

// statusChip stamps a task status.
func (m Model) statusChip(status task.Status) span {
	label, style := "OPEN", m.styles.ChipMuted
	switch status {
	case task.StatusInProgress:
		label, style = "IN PROGRESS", m.styles.ChipMotion
	case task.StatusAwaitingReview:
		label, style = "REVIEW", m.styles.ChipHeld
	case task.StatusBlocked:
		label, style = "BLOCKED", m.styles.ChipHeld
	case task.StatusDone:
		label = "DONE"
	case task.StatusCancelled:
		label = "CANCELLED"
	}
	return chip(label, style)
}

// decisionChip stamps a decision status; only a proposal asks for attention.
func (m Model) decisionChip(status decision.Status) span {
	style := m.styles.ChipMuted
	if status == decision.StatusProposed {
		style = m.styles.ChipAccent
	}
	return chip(strings.ToUpper(status.String()), style)
}

// priorityChip stamps a question priority; high and critical are held work.
func (m Model) priorityChip(priority question.Priority) span {
	style := m.styles.ChipMuted
	switch priority {
	case question.PriorityHigh, question.PriorityCritical:
		style = m.styles.ChipHeld
	}
	return chip(strings.ToUpper(priority.String()), style)
}

// cardLines frames content into exactly spec.height lines of exactly
// spec.width cells. Focus is a double-ruled file; everything else is rounded.
func (m Model) cardLines(spec cardSpec, content []string) []string {
	if spec.width < 1 || spec.height < 1 {
		return nil
	}
	if spec.width < 8 || spec.height < 3 {
		return plainLines(content, spec.width, spec.height)
	}

	border := lipgloss.RoundedBorder()
	edge := m.styles.Border
	title := m.styles.CardTitle
	if spec.focused {
		border = lipgloss.DoubleBorder()
		edge = m.styles.FocusBorder
		title = m.styles.FocusTitle
	}

	lines := make([]string, 0, spec.height)
	lines = append(lines, m.cardTop(border, edge, title, spec))

	contentWidth := spec.width - 4
	for i := range spec.height - 2 {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		body := padRight(ansi.Truncate(line, contentWidth, "..."), contentWidth)
		pad := " "
		if i == spec.marker {
			pad = m.styles.Marker.Render("\u258c")
		}
		lines = append(lines, edge.Render(border.Left)+pad+body+" "+edge.Render(border.Right))
	}

	lines = append(lines, edge.Render(border.BottomLeft+strings.Repeat(border.Bottom, spec.width-2)+border.BottomRight))
	return lines
}

// cardTop draws the top edge with the card's name and its right-aligned label.
// The right label is dropped before the name loses its room.
func (m Model) cardTop(border lipgloss.Border, edge, title lipgloss.Style, spec cardSpec) string {
	inner := spec.width - 2
	suffix := ""
	if spec.right != "" {
		suffix = " " + spec.right + " " + border.Top
	}
	budget := inner - 3 - lipgloss.Width(suffix)
	if budget < 3 {
		suffix = ""
		budget = inner - 3
	}
	label := ""
	if spec.title != "" && budget >= 3 {
		label = ansi.Truncate(spec.title, budget, "..")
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
		lines = append(lines, padRight(ansi.Truncate(line, max(0, width), ""), max(0, width)))
	}
	return lines
}
