// Package termimage encodes the Kitty graphics protocol's Unicode placeholder
// form: an image is transmitted once, given a virtual placement, and displayed
// by ordinary text cells carrying U+10EEEE. Because the image rides the text
// grid, it survives the shell's cell-diff renderer, scrolling, resize, and
// tmux passthrough.
package termimage

import (
	"encoding/base64"
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/colorprofile"
)

// Support is the resolved terminal capability for inline images.
type Support struct {
	// Kitty reports a terminal that implements the Kitty graphics protocol.
	Kitty bool
	// Tmux reports that graphics escapes must use tmux passthrough.
	Tmux bool
	// Reason explains a disabled capability; empty when Kitty is false for an
	// unsupported terminal rather than an explicit switch.
	Reason string
}

// Enabled reports whether inline images may be drawn.
func (s Support) Enabled() bool {
	return s.Kitty
}

// Detect resolves Kitty graphics support from the process environment. Only
// Kitty and Ghostty are trusted by default because they implement the Unicode
// placeholder form; WezTerm and Konsole advertise the base graphics protocol
// but render U+10EEEE as a missing glyph. A plain xterm-256color over SSH has
// no marker, so the explicit DYAD_IMAGE_PROTOCOL=kitty override exists for a
// verified session.
func Detect(getenv func(string) string) Support {
	if getenv == nil {
		return Support{}
	}
	if getenv("DYAD_NO_IMAGES") != "" {
		return Support{Reason: "image preview is disabled (DYAD_NO_IMAGES)"}
	}
	support := Support{Tmux: getenv("TMUX") != ""}
	switch strings.ToLower(strings.TrimSpace(getenv("DYAD_IMAGE_PROTOCOL"))) {
	case "kitty":
		support.Kitty = true
		return support
	case "none", "off":
		return Support{Tmux: support.Tmux, Reason: "image preview is off (DYAD_IMAGE_PROTOCOL)"}
	case "":
	default:
		return Support{Tmux: support.Tmux, Reason: "unknown DYAD_IMAGE_PROTOCOL"}
	}

	term := strings.ToLower(getenv("TERM"))
	program := strings.ToLower(getenv("TERM_PROGRAM"))
	switch {
	case strings.Contains(term, "kitty"), strings.Contains(term, "ghostty"):
		support.Kitty = true
	case getenv("KITTY_WINDOW_ID") != "", getenv("GHOSTTY_RESOURCES_DIR") != "":
		support.Kitty = true
	case program == "ghostty":
		support.Kitty = true
	}
	return support
}

// Addressable reports whether the color profile can carry an 8-bit image id in
// a cell foreground color. ASCII and 16-color profiles cannot.
func Addressable(profile colorprofile.Profile) bool {
	return profile >= colorprofile.ANSI256
}

// ImageID maps an attachment revision onto the 8-bit id namespace.
func ImageID(attachment uint32) uint32 {
	if attachment == 0 {
		return 0
	}
	return (attachment-1)%254 + 1
}

// Grid sizes an image in terminal cells. One cell is approximated at 8x16
// pixels, and the image never scales up beyond that ratio. The result fits
// maxCols by maxRows and preserves the image aspect ratio.
func Grid(pixelWidth, pixelHeight, maxCols, maxRows int) (cols, rows int) {
	if pixelWidth <= 0 || pixelHeight <= 0 || maxCols <= 0 || maxRows <= 0 {
		return 0, 0
	}
	scale := math.Min(1, math.Min(
		float64(maxCols)*cellWidthPx/float64(pixelWidth),
		float64(maxRows)*cellHeightPx/float64(pixelHeight),
	))
	cols = int(math.Round(float64(pixelWidth) * scale / cellWidthPx))
	rows = int(math.Round(float64(pixelHeight) * scale / cellHeightPx))
	cols = clamp(cols, 1, maxCols)
	rows = clamp(rows, 1, maxRows)
	return cols, rows
}

const (
	cellWidthPx  = 8
	cellHeightPx = 16
	// placementID is stable so a resize replaces the same virtual placement
	// instead of accumulating overlapping ones.
	placementID = 1
)

// Upload transmits PNG bytes and creates the virtual placement in one string.
// The bytes are chunked exactly as the protocol requires. A tmux session wraps
// every graphics escape in DCS passthrough.
func Upload(png []byte, id uint32, cols, rows int, tmux bool) string {
	return Transmit(png, id, tmux) + Place(id, cols, rows, tmux)
}

// Transmit sends the PNG data for id. The virtual placement is separate.
func Transmit(png []byte, id uint32, tmux bool) string {
	if len(png) == 0 || id == 0 {
		return ""
	}
	encoded := base64.StdEncoding.EncodeToString(png)
	var builder strings.Builder
	for offset := 0; offset < len(encoded); offset += 4096 {
		end := min(offset+4096, len(encoded))
		more := end < len(encoded)
		builder.WriteString(graphics(pngHeader(id, offset, more), encoded[offset:end], tmux))
	}
	return builder.String()
}

func pngHeader(id uint32, offset int, more bool) string {
	header := fmt.Sprintf("a=t,f=100,q=2,i=%d", id)
	if offset == 0 {
		return header + ",m=" + moreFlag(more)
	}
	return "m=" + moreFlag(more)
}

func moreFlag(more bool) string {
	if more {
		return "1"
	}
	return "0"
}

// Place creates or replaces the virtual placement that binds id to a cols by
// rows cell rectangle.
func Place(id uint32, cols, rows int, tmux bool) string {
	if id == 0 || cols <= 0 || rows <= 0 {
		return ""
	}
	return graphics(fmt.Sprintf("a=p,U=1,i=%d,p=%d,c=%d,r=%d,q=2",
		id, placementID, cols, rows), "", tmux)
}

// Delete frees the image data and every placement for id.
func Delete(id uint32, tmux bool) string {
	if id == 0 {
		return ""
	}
	return graphics(fmt.Sprintf("a=d,d=I,i=%d,q=2", id), "", tmux)
}

// graphics builds one APC frame, optionally wrapped for tmux passthrough,
// whose payload is the original escape with every ESC doubled.
func graphics(control, payload string, tmux bool) string {
	var builder strings.Builder
	builder.WriteString("\x1b_G")
	builder.WriteString(control)
	if payload != "" {
		builder.WriteString(";")
		builder.WriteString(payload)
	}
	builder.WriteString("\x1b\\")
	if !tmux {
		return builder.String()
	}
	return "\x1bPtmux;\x1b" + strings.ReplaceAll(builder.String(), "\x1b", "\x1b\x1b") + "\x1b\\"
}

// PlaceholderRows renders a cols by rows block of placeholder cells. The
// caller centers and pads the block; each returned line is exactly cols cells
// wide. The id rides the foreground color, so the profile must address at
// least 256 colors.
func PlaceholderRows(id uint32, cols, rows int, profile colorprofile.Profile) ([]string, bool) {
	if id == 0 || id > 255 || cols <= 0 || rows <= 0 ||
		cols > len(diacritics) || rows > len(diacritics) || !Addressable(profile) {
		return nil, false
	}
	color := ""
	if profile == colorprofile.TrueColor {
		color = fmt.Sprintf("\x1b[38;2;0;0;%dm", id)
	} else {
		color = fmt.Sprintf("\x1b[38;5;%dm", id)
	}
	lines := make([]string, rows)
	for row := range rows {
		var builder strings.Builder
		builder.Grow(len(color) + cols*8 + 5)
		builder.WriteString(color)
		for col := range cols {
			builder.WriteRune(placeholder)
			builder.WriteRune(diacritics[row])
			builder.WriteRune(diacritics[col])
		}
		builder.WriteString("\x1b[39m")
		lines[row] = builder.String()
	}
	return lines, true
}

const placeholder = '\U0010EEEE'

// diacritics is the row/column table from Kitty's graphics protocol: each
// combining mark after U+10EEEE encodes a row and then a column index.
var diacritics = []rune{
	0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F,
	0x0346, 0x034A, 0x034B, 0x034C, 0x0350, 0x0351, 0x0352, 0x0357,
	0x035B, 0x0363, 0x0364, 0x0365, 0x0366, 0x0367, 0x0368, 0x0369,
	0x036A, 0x036B, 0x036C, 0x036D, 0x036E, 0x036F, 0x0483, 0x0484,
	0x0485, 0x0486, 0x0487, 0x0592, 0x0593, 0x0594, 0x0595, 0x0597,
	0x0598, 0x0599, 0x059C, 0x059D, 0x059E, 0x059F, 0x05A0, 0x05A1,
	0x05A8, 0x05A9, 0x05AB, 0x05AC, 0x05AF, 0x05C4, 0x0610, 0x0611,
	0x0612, 0x0613, 0x0614, 0x0615, 0x0616, 0x0617, 0x0657, 0x0658,
	0x0659, 0x065A, 0x065B, 0x065D, 0x065E, 0x06D6, 0x06D7, 0x06D8,
	0x06D9, 0x06DA, 0x06DB, 0x06DC, 0x06DF, 0x06E0, 0x06E1, 0x06E2,
	0x06E4, 0x06E7, 0x06E8, 0x06EB, 0x06EC, 0x0730, 0x0732, 0x0733,
	0x0735, 0x0736, 0x073A, 0x073D, 0x073F, 0x0740, 0x0741, 0x0743,
	0x0745, 0x0747, 0x0749, 0x074A, 0x07EB, 0x07EC, 0x07ED, 0x07EE,
	0x07EF, 0x07F0, 0x07F1, 0x07F3, 0x0816, 0x0817, 0x0818, 0x0819,
	0x081B, 0x081C, 0x081D, 0x081E, 0x081F, 0x0820, 0x0821, 0x0822,
	0x0823, 0x0825, 0x0826, 0x0827, 0x0829, 0x082A, 0x082B, 0x082C,
	0x082D, 0x0951, 0x0953, 0x0954, 0x0F82, 0x0F83, 0x0F86, 0x0F87,
	0x135D, 0x135E, 0x135F, 0x17DD, 0x193A, 0x1A17, 0x1A75, 0x1A76,
	0x1A77, 0x1A78, 0x1A79, 0x1A7A, 0x1A7B, 0x1A7C, 0x1B6B, 0x1B6D,
	0x1B6E, 0x1B6F, 0x1B70, 0x1B71, 0x1B72, 0x1B73, 0x1CD0, 0x1CD1,
	0x1CD2, 0x1CDA, 0x1CDB, 0x1CE0, 0x1DC0, 0x1DC1, 0x1DC3, 0x1DC4,
	0x1DC5, 0x1DC6, 0x1DC7, 0x1DC8, 0x1DC9, 0x1DCB, 0x1DCC, 0x1DD1,
	0x1DD2, 0x1DD3, 0x1DD4, 0x1DD5, 0x1DD6, 0x1DD7, 0x1DD8, 0x1DD9,
	0x1DDA, 0x1DDB, 0x1DDC, 0x1DDD, 0x1DDE, 0x1DDF, 0x1DE0, 0x1DE1,
	0x1DE2, 0x1DE3, 0x1DE4, 0x1DE5, 0x1DE6, 0x1DFE, 0x20D0, 0x20D1,
	0x20D4, 0x20D5, 0x20D6, 0x20D7, 0x20DB, 0x20DC, 0x20E1, 0x20E7,
	0x20E9, 0x20F0, 0x2CEF, 0x2CF0, 0x2CF1, 0x2DE0, 0x2DE1, 0x2DE2,
	0x2DE3, 0x2DE4, 0x2DE5, 0x2DE6, 0x2DE7, 0x2DE8, 0x2DE9, 0x2DEA,
	0x2DEB, 0x2DEC, 0x2DED, 0x2DEE, 0x2DEF, 0x2DF0, 0x2DF1, 0x2DF2,
	0x2DF3, 0x2DF4, 0x2DF5, 0x2DF6, 0x2DF7, 0x2DF8, 0x2DF9, 0x2DFA,
	0x2DFB, 0x2DFC, 0x2DFD, 0x2DFE, 0x2DFF, 0xA66F, 0xA67C, 0xA67D,
	0xA6F0, 0xA6F1, 0xA8E0, 0xA8E1, 0xA8E2, 0xA8E3, 0xA8E4, 0xA8E5,
}

func clamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
