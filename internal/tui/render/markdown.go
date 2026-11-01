package render

import (
	"strings"

	"charm.land/glamour/v2"
	glamouransi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"
)

// Markdown turns a Markdown document into width-bounded terminal lines using
// the supplied glamour stylesheet. Leading and trailing blank rows are dropped;
// internal blank lines stay so paragraphs keep their shape.
func Markdown(text string, width int, style glamouransi.StyleConfig) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(style),
		glamour.WithWordWrap(max(1, width)),
	)
	if err != nil {
		return nil, err
	}
	rendered, err := renderer.Render(text)
	if err != nil {
		return nil, err
	}

	raw := strings.Split(strings.ReplaceAll(rendered, "\r\n", "\n"), "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		lines = append(lines, ansi.Truncate(line, max(1, width), "..."))
	}
	for len(lines) > 0 && blankLine(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blankLine(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines, nil
}

func blankLine(line string) bool {
	return strings.TrimSpace(ansi.Strip(line)) == ""
}
