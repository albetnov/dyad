package tui

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"charm.land/glamour/v2"
	glamouransi "charm.land/glamour/v2/ansi"
	glamourstyles "charm.land/glamour/v2/styles"
	xansi "github.com/charmbracelet/x/ansi"
)

// markdownLines renders record prose for the detail views through the
// shared Docket Desk stylesheet, cached by source, width, colour
// profile, and ground so scrolling never re-renders. A zero-value
// model (no cache) renders uncached.
func (m Model) markdownLines(source string, width int) []string {
	if m.markdownCache == nil {
		return renderMarkdown(source, width, m.options.Color, m.light)
	}
	key := fmt.Sprintf("%t/%t/%d/%x", m.options.Color, m.light, max(1, width), sha256.Sum256([]byte(source)))
	if lines, ok := m.markdownCache[key]; ok {
		return lines
	}
	lines := renderMarkdown(source, width, m.options.Color, m.light)
	m.markdownCache[key] = lines
	return lines
}

func renderMarkdown(source string, width int, color, light bool) []string {
	if strings.TrimSpace(source) == "" {
		return []string{"No description in this document."}
	}
	config := glamourstyles.DarkStyleConfig
	if light {
		config = glamourstyles.LightStyleConfig
	}
	configureMarkdown(&config, color, light)
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(config),
		glamour.WithWordWrap(max(1, width)),
	)
	if err != nil {
		return []string{"Markdown renderer unavailable: " + err.Error()}
	}
	rendered, err := renderer.Render(source)
	if err != nil {
		return []string{"Markdown could not be rendered: " + err.Error()}
	}
	rows := strings.Split(strings.ReplaceAll(rendered, "\r\n", "\n"), "\n")
	lines := make([]string, 0, len(rows))
	for _, line := range rows {
		lines = append(lines, xansi.Truncate(line, max(1, width), "…"))
	}
	for len(lines) > 0 && strings.TrimSpace(xansi.Strip(lines[0])) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(xansi.Strip(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func configureMarkdown(config *glamouransi.StyleConfig, color, light bool) {
	config.Document.Color = nil
	config.Document.Margin = new(uint(0))
	config.Document.BlockPrefix = ""
	config.Document.BlockSuffix = ""
	config.Heading.Bold = new(true)
	headings := []*glamouransi.StyleBlock{&config.H1, &config.H2, &config.H3, &config.H4, &config.H5, &config.H6}
	for _, heading := range headings {
		heading.BackgroundColor = nil
		heading.Bold = new(true)
		heading.Prefix = ""
		heading.Suffix = ""
	}
	config.Strong.Bold = new(true)
	config.Emph.Italic = new(true)
	config.Link.Color = nil
	config.Link.Underline = new(true)
	config.LinkText.Color = nil
	config.LinkText.Bold = new(false)
	config.LinkText.Underline = new(true)
	config.Image.Color = nil
	config.Image.Underline = new(true)
	config.Code.Underline = new(true)
	config.Code.Color = nil
	config.Code.Prefix, config.Code.Suffix = "", ""
	config.Code.BlockPrefix, config.Code.BlockSuffix = "", ""
	config.CodeBlock.Chroma = nil
	config.CodeBlock.Margin = new(uint(0))
	if !color {
		stripMarkdownColors(config)
		config.Code.BackgroundColor = nil
		return
	}
	amber, border, muted, inset := "214", "238", "245", "236"
	if light {
		amber, border, muted, inset = "130", "250", "240", "254"
	}
	for _, heading := range append([]*glamouransi.StyleBlock{&config.Heading}, headings...) {
		heading.Color = new(amber)
	}
	config.HorizontalRule.Color = new(border)
	config.Code.BackgroundColor = new(inset)
	config.CodeBlock.Color = new(muted)
	config.BlockQuote.Color = new(muted)
	config.ImageText.Color = new(muted)
}

func stripMarkdownColors(config *glamouransi.StyleConfig) {
	stripPrimitive := func(primitive *glamouransi.StylePrimitive) {
		primitive.Color = nil
		primitive.BackgroundColor = nil
	}
	stripBlock := func(block *glamouransi.StyleBlock) { stripPrimitive(&block.StylePrimitive) }
	stripBlock(&config.Document)
	stripBlock(&config.BlockQuote)
	stripBlock(&config.Paragraph)
	stripBlock(&config.List.StyleBlock)
	stripBlock(&config.Heading)
	for _, heading := range []*glamouransi.StyleBlock{&config.H1, &config.H2, &config.H3, &config.H4, &config.H5, &config.H6} {
		stripBlock(heading)
	}
	for _, primitive := range []*glamouransi.StylePrimitive{
		&config.Text, &config.Strikethrough, &config.Emph, &config.Strong,
		&config.HorizontalRule, &config.Item, &config.Enumeration,
		&config.Task.StylePrimitive, &config.Link, &config.LinkText, &config.Image,
		&config.ImageText, &config.DefinitionDescription,
	} {
		stripPrimitive(primitive)
	}
	stripBlock(&config.Code)
	stripBlock(&config.CodeBlock.StyleBlock)
	stripBlock(&config.Table.StyleBlock)
	stripBlock(&config.DefinitionList)
	stripPrimitive(&config.DefinitionTerm)
	stripBlock(&config.HTMLBlock)
	stripBlock(&config.HTMLSpan)
	config.CodeBlock.Chroma = nil
}
