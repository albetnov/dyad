package tui

import "charm.land/lipgloss/v2"

type styles struct {
	header      lipgloss.Style
	headerName  lipgloss.Style
	headerMuted lipgloss.Style
	border      lipgloss.Style
	focusBorder lipgloss.Style
	title       lipgloss.Style
	focusTitle  lipgloss.Style
	ink         lipgloss.Style
	bandDone    lipgloss.Style
	muted       lipgloss.Style
	inset       lipgloss.Style
	accent      lipgloss.Style
	motion      lipgloss.Style
	held        lipgloss.Style
	done        lipgloss.Style
	selected    lipgloss.Style
	stampAccent lipgloss.Style
	stampMotion lipgloss.Style
	stampHeld   lipgloss.Style
	stampMuted  lipgloss.Style
	stampDone   lipgloss.Style
}

func newStyles(color, light bool) styles {
	if !color {
		return styles{
			header:      lipgloss.NewStyle().Bold(true).Reverse(true),
			headerName:  lipgloss.NewStyle().Bold(true).Reverse(true),
			headerMuted: lipgloss.NewStyle().Faint(true).Reverse(true),
			border:      lipgloss.NewStyle().Faint(true),
			focusBorder: lipgloss.NewStyle().Bold(true),
			title:       lipgloss.NewStyle().Bold(true),
			focusTitle:  lipgloss.NewStyle().Bold(true).Underline(true),
			ink:         lipgloss.NewStyle().Bold(true),
			bandDone:    lipgloss.NewStyle().Bold(true),
			muted:       lipgloss.NewStyle().Faint(true),
			inset:       lipgloss.NewStyle(),
			accent:      lipgloss.NewStyle().Bold(true),
			motion:      lipgloss.NewStyle().Bold(true),
			held:        lipgloss.NewStyle().Bold(true).Underline(true),
			done:        lipgloss.NewStyle().Faint(true),
			selected:    lipgloss.NewStyle().Bold(true).Reverse(true),
			stampAccent: lipgloss.NewStyle().Bold(true).Reverse(true),
			stampMotion: lipgloss.NewStyle().Bold(true).Reverse(true),
			stampHeld:   lipgloss.NewStyle().Bold(true).Reverse(true),
			stampMuted:  lipgloss.NewStyle().Bold(true).Reverse(true),
			stampDone:   lipgloss.NewStyle().Bold(true).Reverse(true),
		}
	}

	amber, teal, coral := "214", "43", "203"
	ground, headerInk, headerMuted := "235", "250", "245"
	border, done, selected := "238", "244", "237"
	bandDone := "65"
	chipInk, chipMuted, chipGround := "235", "245", "236"
	if light {
		amber, teal, coral = "130", "30", "124"
		ground, headerInk, headerMuted = "253", "235", "240"
		border, done, selected = "250", "245", "252"
		bandDone = "66"
		chipInk, chipMuted, chipGround = "255", "240", "254"
	}
	return styles{
		header:      lipgloss.NewStyle().Foreground(lipgloss.Color(headerInk)).Background(lipgloss.Color(ground)),
		headerName:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)).Background(lipgloss.Color(ground)),
		headerMuted: lipgloss.NewStyle().Foreground(lipgloss.Color(headerMuted)).Background(lipgloss.Color(ground)),
		border:      lipgloss.NewStyle().Foreground(lipgloss.Color(border)),
		focusBorder: lipgloss.NewStyle().Foreground(lipgloss.Color(amber)),
		title:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(headerMuted)),
		focusTitle:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)),
		ink:         lipgloss.NewStyle().Bold(true),
		bandDone:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(bandDone)),
		muted:       lipgloss.NewStyle().Foreground(lipgloss.Color(headerMuted)),
		inset:       lipgloss.NewStyle().Background(lipgloss.Color(chipGround)),
		accent:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)),
		motion:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(teal)),
		held:        lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(coral)),
		done:        lipgloss.NewStyle().Foreground(lipgloss.Color(done)),
		selected:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(amber)).Background(lipgloss.Color(selected)),
		stampAccent: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(amber)),
		stampMotion: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(teal)),
		stampHeld:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(coral)),
		stampMuted:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipMuted)).Background(lipgloss.Color(chipGround)),
		stampDone:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(chipInk)).Background(lipgloss.Color(bandDone)),
	}
}
