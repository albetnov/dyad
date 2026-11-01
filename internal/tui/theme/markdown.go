package theme

import (
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
)

// Markdown returns the glamour stylesheet for the task description preview.
// Text stays identical with and without colour: headings keep their hashes,
// strong is bold, links and inline code are underlined, and only colour is
// removed under NO_COLOR. Colour mode tints headings amber and gives inline
// code the inset ground; it never introduces a second hue.
func Markdown(color, light bool) ansi.StyleConfig {
	cfg := styles.DarkStyleConfig
	if light {
		cfg = styles.LightStyleConfig
	}
	if !color {
		stripColors(&cfg)
	}

	// The card supplies the surface; never paint the terminal background or
	// inherit glamour's default document ink.
	cfg.Document.Color = nil
	cfg.Document.Margin = new(uint(0))
	cfg.Document.BlockPrefix = ""
	cfg.Document.BlockSuffix = ""

	cfg.Heading.Bold = new(true)
	headings := []*ansi.StyleBlock{&cfg.H1, &cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6}
	prefixes := []string{"# ", "## ", "### ", "#### ", "##### ", "###### "}
	for i, heading := range headings {
		heading.BackgroundColor = nil
		heading.Bold = new(true)
		heading.Prefix = prefixes[i]
		heading.Suffix = ""
	}

	cfg.Strong.Bold = new(true)
	cfg.Emph.Italic = new(true)
	cfg.Link.Color = nil
	cfg.Link.Underline = new(true)
	cfg.LinkText.Color = nil
	cfg.LinkText.Bold = new(false)
	cfg.LinkText.Underline = new(true)
	cfg.Image.Color = nil
	cfg.Image.Underline = new(true)
	cfg.Code.Underline = new(true)
	cfg.Code.Color = nil
	cfg.Code.Prefix = ""
	cfg.Code.Suffix = ""
	cfg.Code.BlockPrefix = ""
	cfg.Code.BlockSuffix = ""
	cfg.CodeBlock.Chroma = nil
	cfg.CodeBlock.Margin = new(uint(0))

	if !color {
		cfg.Code.BackgroundColor = nil
		return cfg
	}

	amber, border, muted, inset := "214", "238", "245", "236"
	if light {
		amber, border, muted, inset = "130", "250", "240", "254"
	}
	for _, heading := range append([]*ansi.StyleBlock{&cfg.Heading}, headings...) {
		heading.Color = new(amber)
	}
	cfg.HorizontalRule.Color = new(border)
	cfg.Code.BackgroundColor = new(inset)
	cfg.CodeBlock.Color = new(muted)
	cfg.BlockQuote.Color = new(muted)
	cfg.ImageText.Color = new(muted)
	return cfg
}

// stripColors removes every foreground and background colour from the config
// while keeping bold, italic, underline, and crossed-out attributes.
func stripColors(cfg *ansi.StyleConfig) {
	stripPrimitive := func(p *ansi.StylePrimitive) {
		p.Color = nil
		p.BackgroundColor = nil
	}
	stripBlock := func(block *ansi.StyleBlock) {
		stripPrimitive(&block.StylePrimitive)
	}

	stripBlock(&cfg.Document)
	stripBlock(&cfg.BlockQuote)
	stripBlock(&cfg.Paragraph)
	stripBlock(&cfg.List.StyleBlock)
	stripBlock(&cfg.Heading)
	for _, heading := range []*ansi.StyleBlock{&cfg.H1, &cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6} {
		stripBlock(heading)
	}
	for _, primitive := range []*ansi.StylePrimitive{
		&cfg.Text,
		&cfg.Strikethrough,
		&cfg.Emph,
		&cfg.Strong,
		&cfg.HorizontalRule,
		&cfg.Item,
		&cfg.Enumeration,
		&cfg.Task.StylePrimitive,
		&cfg.Link,
		&cfg.LinkText,
		&cfg.Image,
		&cfg.ImageText,
		&cfg.DefinitionDescription,
	} {
		stripPrimitive(primitive)
	}
	stripBlock(&cfg.Code)
	stripBlock(&cfg.CodeBlock.StyleBlock)
	stripBlock(&cfg.Table.StyleBlock)
	stripBlock(&cfg.DefinitionList)
	stripPrimitive(&cfg.DefinitionTerm)
	stripBlock(&cfg.HTMLBlock)
	stripBlock(&cfg.HTMLSpan)
	cfg.CodeBlock.Chroma = nil
}
