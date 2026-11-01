package glance

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/render"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// overlayModal draws the open modal centred over the dimmed page.
func (m Model) overlayModal(page []string) []string {
	width, height := m.modalWidth(), m.modalHeight()
	spec, content := m.modalCard(width, height)
	card := render.CardLines(m.styles, spec, content)
	top := max(0, (len(page)-height)/2)
	left := max(0, (m.width-width)/2)
	lines := make([]string, len(page))
	for index, line := range page {
		if index < top || index >= top+height {
			lines[index] = render.Dim(line)
			continue
		}
		prefixEnd := max(0, left-1)
		suffixStart := min(m.width, left+width+1)
		prefix := render.Dim(ansi.Cut(line, 0, prefixEnd)) + strings.Repeat(" ", left-prefixEnd)
		suffix := strings.Repeat(" ", max(0, suffixStart-left-width)) +
			render.Dim(ansi.Cut(line, suffixStart, m.width))
		lines[index] = prefix + card[index-top] + suffix
	}
	return lines
}

func (m Model) modalCard(width, height int) (render.CardSpec, []string) {
	spec := render.CardSpec{
		Title:   m.modalTitle(),
		Right:   m.modalRight(),
		Focused: true,
		Width:   width,
		Height:  height,
		Marker:  -1,
	}
	contentWidth := max(1, width-4)
	contentHeight := max(1, height-2)

	switch m.modal {
	case modalProfile:
		return spec, m.profileContent(contentWidth, contentHeight)
	case modalAddFile:
		return spec, m.addFileContent(contentWidth, contentHeight)
	case modalFileDetail:
		return spec, m.fileDetailContent(contentWidth)
	default:
		return spec, nil
	}
}

func (m Model) profileContent(width, height int) []string {
	fieldHeight := height
	if m.profileErr != "" {
		fieldHeight--
	}
	fieldHeight = max(3, fieldHeight)
	innerHeight := max(1, fieldHeight-2)
	innerWidth := max(1, width-4)

	title := "DESC"
	var lines []string
	if m.preview {
		title = "MARKDOWN"
		rendered := m.previewLines()
		start := clamp(m.previewScroll, 0, max(0, len(rendered)-innerHeight))
		for index := start; index < len(rendered) && len(lines) < innerHeight; index++ {
			lines = append(lines, rendered[index])
		}
	} else {
		lines = m.profile.View(innerWidth, innerHeight, true, m.styles)
	}

	field := render.CardLines(m.styles, render.CardSpec{
		Title:   title,
		Width:   width,
		Height:  fieldHeight,
		Focused: true,
		Marker:  -1,
	}, lines)

	content := append([]string(nil), field...)
	if m.profileErr != "" {
		content = append(content, m.styles.Held.Render(ansi.Truncate(m.profileErr, width, "...")))
	}
	return content
}

func (m Model) addFileContent(width, height int) []string {
	pathValue := m.path.View(max(1, width-4), 1, m.pathFocused, m.styles)
	if strings.TrimSpace(m.path.Value()) == "" && m.pathFocused {
		pathValue = []string{render.Spans(max(1, width-4), lipgloss.NewStyle(),
			render.Span{Text: " ", Style: m.styles.Caret.Underline(false)},
			render.Span{Text: "type a path", Style: m.styles.Muted},
		)}
	}
	path := render.CardLines(m.styles, render.CardSpec{
		Title:   "PATH",
		Width:   width,
		Height:  3,
		Focused: m.pathFocused,
		Marker:  -1,
	}, pathValue)

	remaining := height - 3
	if m.addErr != "" {
		remaining--
	}

	content := append([]string(nil), path...)
	sheetOpen := len(m.suggestions) > 0 || m.suggesting || m.suggestErr != nil
	switch {
	case sheetOpen && remaining >= 3:
		sheetHeight := min(remaining, 7)
		content = append(content, m.suggestionSheet(width, sheetHeight)...)
	case remaining >= 3:
		captionValue := m.caption.View(max(1, width-4), 1, !m.pathFocused, m.styles)
		if strings.TrimSpace(m.caption.Value()) == "" && !m.pathFocused {
			captionValue = []string{render.Spans(max(1, width-4), lipgloss.NewStyle(),
				render.Span{Text: " ", Style: m.styles.Caret.Underline(false)},
				render.Span{Text: "optional caption", Style: m.styles.Muted},
			)}
		}
		caption := render.CardLines(m.styles, render.CardSpec{
			Title:   "CAPTION",
			Width:   width,
			Height:  3,
			Focused: !m.pathFocused,
			Marker:  -1,
		}, captionValue)
		content = append(content, caption...)
	}

	if m.addErr != "" {
		content = append(content, m.styles.Held.Render(ansi.Truncate(m.addErr, width, "...")))
	}
	return content
}

func (m Model) suggestionSheet(width, height int) []string {
	rows := max(1, height-2)
	right := "loading"
	switch {
	case m.suggestErr != nil:
		right = "!"
	case m.suggesting:
		right = "loading"
	case len(m.suggestions) == 0:
		right = "no match"
	default:
		right = fmt.Sprintf("%d/%d", clamp(m.suggestIndex, 0, len(m.suggestions)-1)+1, m.suggestTotal)
	}

	if m.suggestErr != nil {
		return render.CardLines(m.styles, render.CardSpec{
			Title: "MATCHES", Right: right, Width: width, Height: height, Focused: true, Marker: -1,
		}, []string{m.styles.Held.Render(ansi.Truncate(m.suggestErr.Error(), max(1, width-4), "..."))})
	}
	if m.suggesting && len(m.suggestions) == 0 {
		return render.CardLines(m.styles, render.CardSpec{
			Title: "MATCHES", Right: right, Width: width, Height: height, Focused: true, Marker: -1,
		}, []string{m.styles.Muted.Render("loading")})
	}
	if len(m.suggestions) == 0 {
		return render.CardLines(m.styles, render.CardSpec{
			Title: "MATCHES", Right: right, Width: width, Height: height, Focused: true, Marker: -1,
		}, []string{m.styles.Muted.Render("no match")})
	}

	start := clamp(m.suggestIndex-rows/2, 0, max(0, len(m.suggestions)-rows))
	content := make([]string, 0, rows)
	for row := range rows {
		index := start + row
		if index >= len(m.suggestions) {
			content = append(content, "")
			continue
		}
		item := m.suggestions[index]
		name := filepath.Base(item.Path)
		if item.Dir {
			name += "/"
		}
		base := lipgloss.NewStyle()
		if index == m.suggestIndex {
			base = m.styles.SelectedRow
		}
		content = append(content, render.Spans(max(1, width-4), base,
			render.Span{Text: name},
		))
	}
	return render.CardLines(m.styles, render.CardSpec{
		Title:   "MATCHES",
		Right:   right,
		Width:   width,
		Height:  height,
		Focused: true,
		Marker:  m.suggestIndex - start,
	}, content)
}

func (m Model) fileDetailContent(width int) []string {
	if m.detail == nil {
		return nil
	}
	item := *m.detail
	owner := "PROJECT"
	if item.TaskID != nil {
		owner = item.TaskID.String()
	}
	lines := []string{}
	lines = append(lines, detailText(m.styles, "TYPE", item.MediaType, width)...)
	lines = append(lines, detailText(m.styles, "SIZE", render.FormatBytes(item.Size), width)...)
	lines = append(lines, detailText(m.styles, "OWNER", owner, width)...)
	lines = append(lines, detailText(m.styles, "CAPTION", item.Caption, width)...)
	lines = append(lines, detailText(m.styles, "URI", item.URI(), width)...)
	lines = append(lines, detailText(m.styles, "PATH", item.Path, width)...)
	return lines
}

func detailText(styles theme.Styles, label, value string, width int) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	valueWidth := max(1, width-render.LabelWidth-2)
	wrapped := render.Wrap(value, valueWidth)
	lines := make([]string, 0, len(wrapped))
	for index, line := range wrapped {
		if index == 0 {
			lines = append(lines, styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, label))+"  "+line)
			continue
		}
		lines = append(lines, strings.Repeat(" ", render.LabelWidth+2)+line)
	}
	return lines
}
