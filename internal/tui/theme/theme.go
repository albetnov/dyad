package theme

import (
	"charm.land/glamour/v2/ansi"
	"charm.land/lipgloss/v2"
)

// Styles holds the shell's semantic style tokens for the docket desk: cards
// whose names sit in the top edge, outlined task tiles with one filled
// selection, filled state chips, one painted header bar, and a metered claim
// row. Card bodies and unselected tiles never paint their own background, so
// every token except Header, the chips, the insets, the selected tile, the
// field wells, and the meter track leaves the ground to the terminal.
type Styles struct {
	Header      lipgloss.Style // the one full-width painted bar
	HeaderName  lipgloss.Style // wordmark inside the bar
	HeaderInk   lipgloss.Style // project name inside the bar
	HeaderMuted lipgloss.Style // freshness and passive labels inside the bar

	ChipAccent lipgloss.Style // attention stamp: proposed, partial
	ChipMotion lipgloss.Style // work-in-motion stamp
	ChipHeld   lipgloss.Style // blocked or review stamp
	ChipMuted  lipgloss.Style // quiet or settled stamp

	Border      lipgloss.Style // unfocused card frame
	FocusBorder lipgloss.Style // focused card frame
	TileEdge    lipgloss.Style // outlined task tile frame
	TileMuted   lipgloss.Style // claimant metadata on a task tile
	CardTitle   lipgloss.Style // name set into an unfocused card edge
	FocusTitle  lipgloss.Style // name set into the focused card edge

	Ink    lipgloss.Style // record titles
	Muted  lipgloss.Style // IDs, labels, metadata
	Rule   lipgloss.Style // hairlines inside a card
	Accent lipgloss.Style // keycaps and the selected tab
	Motion lipgloss.Style // in-motion state mark
	Held   lipgloss.Style // blocked, review, errors, urgent questions
	Done   lipgloss.Style // settled work

	Inset        lipgloss.Style // inset ground: search strip
	FieldWell    lipgloss.Style // the focused field's value well
	SelectedRow  lipgloss.Style // base fill of the selected row
	UnfocusedRow lipgloss.Style // underlined selection in the unfocused card
	Marker       lipgloss.Style // the tab in the card's left padding
	Caret        lipgloss.Style // text cursor inside a focused field

	BarMotion lipgloss.Style // idle meter: in-motion window
	BarHeld   lipgloss.Style // idle meter: held window
	Track     lipgloss.Style // idle meter: track and empty rail cells

	Markdown ansi.StyleConfig // glamour stylesheet for the description preview
}

// New builds the tokens for the terminal's ground. Dark ground is the
// default; light swaps the values while every cell keeps its job.
func New(color, light bool) Styles {
	if !color {
		return Styles{
			Header:      lipgloss.NewStyle().Bold(true).Reverse(true),
			HeaderName:  lipgloss.NewStyle().Bold(true).Reverse(true),
			HeaderInk:   lipgloss.NewStyle().Reverse(true),
			HeaderMuted: lipgloss.NewStyle().Faint(true).Reverse(true),

			ChipAccent: lipgloss.NewStyle().Bold(true).Reverse(true).Underline(false),
			ChipMotion: lipgloss.NewStyle().Bold(true).Reverse(true).Underline(false),
			ChipHeld:   lipgloss.NewStyle().Bold(true).Reverse(true).Underline(false),
			ChipMuted:  lipgloss.NewStyle().Bold(true).Reverse(true).Underline(false),

			Border:      lipgloss.NewStyle(),
			FocusBorder: lipgloss.NewStyle(),
			TileEdge:    lipgloss.NewStyle(),
			TileMuted:   lipgloss.NewStyle().Faint(true),
			CardTitle:   lipgloss.NewStyle().Bold(true),
			FocusTitle:  lipgloss.NewStyle().Bold(true),

			Ink:    lipgloss.NewStyle().Bold(true),
			Muted:  lipgloss.NewStyle().Faint(true),
			Rule:   lipgloss.NewStyle().Faint(true),
			Accent: lipgloss.NewStyle().Bold(true),
			Motion: lipgloss.NewStyle(),
			Held:   lipgloss.NewStyle(),
			Done:   lipgloss.NewStyle().Faint(true),

			Inset:        lipgloss.NewStyle(),
			FieldWell:    lipgloss.NewStyle().Underline(true),
			SelectedRow:  lipgloss.NewStyle().Bold(true).Reverse(true),
			UnfocusedRow: lipgloss.NewStyle().Underline(true),
			Marker:       lipgloss.NewStyle().Bold(true).Reverse(true),
			Caret:        lipgloss.NewStyle().Reverse(true),

			BarMotion: lipgloss.NewStyle(),
			BarHeld:   lipgloss.NewStyle(),
			Track:     lipgloss.NewStyle(),

			Markdown: Markdown(false, light),
		}
	}

	// Docket amber, motion teal, held coral, and the neutral greys they sit on.
	amber, teal, coral := "214", "43", "203"
	headerInk, headerGround, headerMuted := "250", "235", "245"
	headerBone, chipInk := "255", "235"
	borderGrey, mutedGrey, doneGrey := "238", "245", "244"
	tileMutedGrey := "250"
	insetGrey, selectionGrey := "236", "237"
	if light {
		amber, teal, coral = "130", "30", "124"
		headerInk, headerGround, headerMuted = "235", "253", "240"
		headerBone, chipInk = "235", "255"
		borderGrey, mutedGrey, doneGrey = "250", "240", "245"
		tileMutedGrey = "240"
		insetGrey, selectionGrey = "254", "252"
	}

	return Styles{
		Header:      lipgloss.NewStyle().Foreground(lipgloss.Color(headerInk)).Background(lipgloss.Color(headerGround)),
		HeaderName:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)).Background(lipgloss.Color(headerGround)),
		HeaderInk:   lipgloss.NewStyle().Foreground(lipgloss.Color(headerBone)).Background(lipgloss.Color(headerGround)),
		HeaderMuted: lipgloss.NewStyle().Foreground(lipgloss.Color(headerMuted)).Background(lipgloss.Color(headerGround)),

		ChipAccent: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(amber)),
		ChipMotion: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(teal)),
		ChipHeld:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(coral)),
		ChipMuted:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(mutedGrey)).Background(lipgloss.Color(insetGrey)),

		Border:      lipgloss.NewStyle().Foreground(lipgloss.Color(borderGrey)),
		FocusBorder: lipgloss.NewStyle().Foreground(lipgloss.Color(amber)),
		TileEdge:    lipgloss.NewStyle().Foreground(lipgloss.Color(mutedGrey)),
		TileMuted:   lipgloss.NewStyle().Foreground(lipgloss.Color(tileMutedGrey)),
		CardTitle:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(mutedGrey)),
		FocusTitle:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)),

		Ink:    lipgloss.NewStyle().Bold(true),
		Muted:  lipgloss.NewStyle().Foreground(lipgloss.Color(mutedGrey)),
		Rule:   lipgloss.NewStyle().Foreground(lipgloss.Color(borderGrey)),
		Accent: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)),
		Motion: lipgloss.NewStyle().Foreground(lipgloss.Color(teal)),
		Held:   lipgloss.NewStyle().Foreground(lipgloss.Color(coral)),
		Done:   lipgloss.NewStyle().Foreground(lipgloss.Color(doneGrey)),

		Inset:        lipgloss.NewStyle().Background(lipgloss.Color(insetGrey)),
		FieldWell:    lipgloss.NewStyle().Background(lipgloss.Color(insetGrey)),
		SelectedRow:  lipgloss.NewStyle().Bold(true).Background(lipgloss.Color(selectionGrey)),
		UnfocusedRow: lipgloss.NewStyle().Underline(true),
		Marker:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)).Background(lipgloss.Color(selectionGrey)),
		Caret:        lipgloss.NewStyle().Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(amber)),

		BarMotion: lipgloss.NewStyle().Foreground(lipgloss.Color(teal)).Background(lipgloss.Color(borderGrey)),
		BarHeld:   lipgloss.NewStyle().Foreground(lipgloss.Color(coral)).Background(lipgloss.Color(borderGrey)),
		Track:     lipgloss.NewStyle().Background(lipgloss.Color(borderGrey)),

		Markdown: Markdown(true, light),
	}
}
