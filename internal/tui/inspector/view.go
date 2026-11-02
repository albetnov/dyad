package inspector

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/render"
)

// Content is the visible window of the case file, truncated to the card's text
// area and padded to exactly rows lines.
func (m *Model) Content() []string {
	if m.rows <= 0 {
		return nil
	}
	content := m.document()
	lines := make([]string, 0, m.rows)
	for i := m.offset; i < len(content) && len(lines) < m.rows; i++ {
		lines = append(lines, ansi.Truncate(content[i], m.width, "..."))
	}
	for len(lines) < m.rows {
		lines = append(lines, "")
	}
	return lines
}

// document returns the cached case file, building it after a change. Relative
// times in the masthead refresh at most once a minute.
func (m *Model) document() []string {
	now := m.nowTime()
	if m.docReady && now.Sub(m.docAt) < time.Minute {
		return m.doc
	}
	m.doc = m.buildDocument()
	m.docReady = true
	m.docAt = now
	return m.doc
}

// buildDocument renders the case file, unscrolled.
func (m *Model) buildDocument() []string {
	if !m.loaded {
		return []string{m.styles.Muted.Render("loading...")}
	}
	if !m.hasSelection {
		return nil
	}

	selected := m.selection
	lines := []string{}
	if m.actionErr != "" {
		for _, line := range render.Wrap("! "+m.actionErr, m.width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	if m.detailErr != nil {
		for _, line := range render.Wrap("! "+m.detailErr.Error(), m.width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	if m.detail.Task.ID != m.selectedID {
		return append(lines, m.styles.Muted.Render("loading..."))
	}

	lines = append(lines, m.chipRow(selected), "")
	claimed := selected.HasClaim()
	if claimed {
		claim := "unknown"
		if selected.ClaimedBy != nil {
			claim = *selected.ClaimedBy
		}
		if meta := render.JoinNonEmpty(" \u00b7 ", render.DerefString(selected.ClaimedByHarness), render.DerefString(selected.ClaimedByModel)); meta != "" {
			claim += " \u00b7 " + meta
		}
		lines = append(lines, render.MastheadRow(m.styles, "CLAIM", claim))
		lines = append(lines, strings.Repeat(" ", render.LabelWidth+2)+m.styles.Muted.Render("[SELF-REPORTED]"))
	}
	lines = append(lines, render.MastheadRow(m.styles, "WINDOW", m.windowLine(selected)))

	if parent := m.detail.Parent; parent != nil {
		lines = append(lines, render.MastheadRow(m.styles, "PARENT", parent.Number.String()+"  "+parent.Title))
	}
	if selected.ReleaseID != nil {
		lines = append(lines, render.MastheadRow(m.styles, "RELEASE", selected.ReleaseID.String()))
	}

	lines = append(lines, "", m.styles.Rule.Render(strings.Repeat("\u2500", max(1, m.width))), "")

	if desc := m.descriptionLines(); len(desc) > 0 {
		lines = append(lines, render.SectionLabel(m.styles, "DESCRIPTION"))
		lines = append(lines, desc...)
		lines = append(lines, "")
	}
	if len(selected.PathScopes) > 0 {
		lines = append(lines, render.SectionLabel(m.styles, "PATH SCOPES"))
		for _, scope := range selected.PathScopes {
			lines = append(lines, "  "+scope)
		}
		lines = append(lines, "")
	}
	if len(selected.AcceptanceCriteria) > 0 {
		lines = append(lines, render.SectionLabel(m.styles, "ACCEPTANCE CRITERIA"))
		for _, criterion := range selected.AcceptanceCriteria {
			mark := "[ ]"
			if criterion.Satisfied {
				mark = "[x]"
			}
			lines = append(lines, "  "+mark+" "+criterion.Text)
		}
		lines = append(lines, "")
	}
	if decisions := m.detail.Decisions; len(decisions) > 0 {
		idWidth := render.DecisionIDWidth(decisions)
		lines = append(lines, render.SectionLabel(m.styles, "DECISIONS"))
		for _, d := range decisions {
			lines = append(lines, fmt.Sprintf("  %-*s  %s", idWidth, d.Number.String(), d.Title))
		}
		lines = append(lines, "")
	}
	if items := m.detail.Attachments; len(items) > 0 {
		lines = append(lines, render.SectionLabel(m.styles, "ATTACHMENTS"))
		for _, item := range items {
			lines = append(lines, fmt.Sprintf("  %s  %s  %s", item.ID, item.Filename, item.MediaType))
			if item.Caption != "" {
				lines = append(lines, "     "+m.styles.Muted.Render(item.Caption))
			}
		}
		lines = append(lines, "")
	}
	if questions := m.detail.Questions; len(questions) > 0 {
		idWidth := render.QuestionIDWidth(questions)
		lines = append(lines, render.SectionLabel(m.styles, "OPEN QUESTIONS"))
		for _, q := range questions {
			priority := m.styles.Muted.Render(q.Priority.String())
			if q.Priority == question.PriorityHigh || q.Priority == question.PriorityCritical {
				priority = m.styles.Held.Render(q.Priority.String())
			}
			lines = append(lines, fmt.Sprintf("  %-*s  %s  %s", idWidth, q.Number.String(), q.Question, priority))
		}
		lines = append(lines, "")
	}

	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// descriptionLines renders the selected task's Markdown description or returns
// the cached lines. The cache keeps scroll ticks from re-rendering the document.
func (m *Model) descriptionLines() []string {
	text := m.detail.Task.Description
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if m.desc.text == text && m.desc.width == m.width {
		return m.desc.lines
	}
	lines, err := render.Markdown(text, m.width, m.styles.Markdown)
	if err != nil {
		lines = []string{m.styles.Held.Render("! " + err.Error())}
	}
	m.desc = descriptionCache{text: text, width: m.width, lines: lines}
	return lines
}

// chipRow stamps the record's state and its completion tracking.
func (m *Model) chipRow(selected task.Task) string {
	row := render.StatusChip(m.styles, selected.Status).Render()
	if selected.StaleClaim(m.nowTime()) {
		row += "  " + render.Chip("STALE CLAIM", m.styles.ChipHeld).Render()
	}
	if selected.CompletionRatio == nil {
		return row
	}
	row += "  " + render.Chip(fmt.Sprintf("PARTIAL %.0f%%", *selected.CompletionRatio*100), m.styles.ChipAccent).Render()
	if selected.PartialReasonDecisionID != nil {
		row += "  " + m.styles.Muted.Render("reason "+selected.PartialReasonDecisionID.String())
	}
	return row
}

// windowLine states how long the record has been claimed and when it last
// moved. Claims are self-reported, so the wording stays factual.
func (m *Model) windowLine(selected task.Task) string {
	if selected.ClaimedAt == nil {
		return m.styles.Muted.Render("no claim recorded")
	}
	now := m.nowTime()
	claimed := render.FormatSpan(now.Sub(*selected.ClaimedAt))
	moved := render.FormatSpan(now.Sub(selected.UpdatedAt))
	return "claimed " + claimed + " ago \u00b7 moved " + moved + " ago"
}
