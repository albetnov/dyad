package tui

import "charm.land/lipgloss/v2"

// Styles holds the shell's semantic style tokens. The palette follows the
// working-timetable direction: a tinted signal-board band, theme-owned content
// ink, muted metadata, hairlines, and two data colours doing real jobs.
type Styles struct {
	Band      lipgloss.Style // tinted board band, fixed light ink
	BandMuted lipgloss.Style // secondary text inside the band
	BandDelay lipgloss.Style // held counts inside the band
	Muted     lipgloss.Style // metadata and labels
	Rule      lipgloss.Style // hairline rules
	Signal    lipgloss.Style // in-motion state text
	Delay     lipgloss.Style // held, blocked, or failed state text
	Selected  lipgloss.Style // reverse video selection in the focused pane
	Unfocused lipgloss.Style // underlined selection in the unfocused pane
	Heading   lipgloss.Style // record heading
	BarSignal lipgloss.Style // claim rail: in-motion window
	BarDelay  lipgloss.Style // claim rail: held or stopped window
	BarMuted  lipgloss.Style // claim rail: closed window
}

// newStyles builds the tokens for the terminal's ground. Dark ground is the
// default; light swaps the content colours while the band stays a dark slab.
func newStyles(color, light bool) Styles {
	if !color {
		return Styles{
			Band:      lipgloss.NewStyle().Bold(true).Reverse(true),
			BandMuted: lipgloss.NewStyle().Reverse(true),
			BandDelay: lipgloss.NewStyle().Reverse(true),
			Muted:     lipgloss.NewStyle().Faint(true),
			Rule:      lipgloss.NewStyle().Faint(true),
			Selected:  lipgloss.NewStyle().Reverse(true),
			Unfocused: lipgloss.NewStyle().Underline(true),
			Heading:   lipgloss.NewStyle().Bold(true),
			BarSignal: lipgloss.NewStyle(),
			BarDelay:  lipgloss.NewStyle(),
			BarMuted:  lipgloss.NewStyle(),
		}
	}

	muted, rule, signal, delay := "244", "238", "149", "203"
	if light {
		muted, rule, signal, delay = "240", "250", "64", "124"
	}

	return Styles{
		Band:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255")).Background(lipgloss.Color("235")),
		BandMuted: lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Background(lipgloss.Color("235")),
		BandDelay: lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Background(lipgloss.Color("235")),
		Muted:     lipgloss.NewStyle().Foreground(lipgloss.Color(muted)),
		Rule:      lipgloss.NewStyle().Foreground(lipgloss.Color(rule)),
		Signal:    lipgloss.NewStyle().Foreground(lipgloss.Color(signal)),
		Delay:     lipgloss.NewStyle().Foreground(lipgloss.Color(delay)),
		Selected:  lipgloss.NewStyle().Reverse(true).Bold(true),
		Unfocused: lipgloss.NewStyle().Underline(true),
		Heading:   lipgloss.NewStyle().Bold(true),
		BarSignal: lipgloss.NewStyle().Foreground(lipgloss.Color(signal)),
		BarDelay:  lipgloss.NewStyle().Foreground(lipgloss.Color(delay)),
		BarMuted:  lipgloss.NewStyle().Foreground(lipgloss.Color(rule)),
	}
}
