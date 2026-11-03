package termimage

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		kitty bool
		tmux  bool
	}{
		{name: "kitty term", env: map[string]string{"TERM": "xterm-kitty"}, kitty: true},
		{name: "ghostty term", env: map[string]string{"TERM": "xterm-ghostty"}, kitty: true},
		{name: "ghostty resources", env: map[string]string{"GHOSTTY_RESOURCES_DIR": "/usr/share/ghostty"}, kitty: true},
		{name: "kitty window", env: map[string]string{"KITTY_WINDOW_ID": "12"}, kitty: true},
		{name: "wezterm falls back", env: map[string]string{"TERM_PROGRAM": "WezTerm", "WEZTERM_EXECUTABLE": "/usr/bin/wezterm"}},
		{name: "konsole falls back", env: map[string]string{"KONSOLE_VERSION": "240800"}},
		{name: "tmux under ghostty", env: map[string]string{"TMUX": "/tmp/tmux", "GHOSTTY_RESOURCES_DIR": "/usr/share/ghostty"}, kitty: true, tmux: true},
		{name: "plain xterm", env: map[string]string{"TERM": "xterm-256color"}},
		{name: "explicit override", env: map[string]string{"TERM": "xterm-256color", "DYAD_IMAGE_PROTOCOL": "kitty"}, kitty: true},
		{name: "explicit override on wezterm", env: map[string]string{"TERM_PROGRAM": "WezTerm", "DYAD_IMAGE_PROTOCOL": "kitty"}, kitty: true},
		{name: "explicit off", env: map[string]string{"TERM": "xterm-kitty", "DYAD_IMAGE_PROTOCOL": "off"}},
		{name: "off switch", env: map[string]string{"TERM": "xterm-kitty", "DYAD_NO_IMAGES": "1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Detect(env(test.env))
			if got.Kitty != test.kitty || got.Tmux != test.tmux {
				t.Fatalf("Detect() = %+v, want kitty=%t tmux=%t", got, test.kitty, test.tmux)
			}
		})
	}
	if Detect(nil).Kitty {
		t.Fatal("nil environment reported Kitty support")
	}
}

func TestGridPreservesAspectAndBounds(t *testing.T) {
	tests := []struct {
		name               string
		width, height      int
		maxCols, maxRows   int
		wantCols, wantRows int
	}{
		{name: "screenshot", width: 1920, height: 1080, maxCols: 90, maxRows: 26, wantCols: 90, wantRows: 25},
		{name: "square icon", width: 32, height: 32, maxCols: 90, maxRows: 26, wantCols: 4, wantRows: 2},
		{name: "tall", width: 600, height: 1800, maxCols: 90, maxRows: 26, wantCols: 17, wantRows: 26},
		{name: "panorama", width: 4000, height: 200, maxCols: 40, maxRows: 26, wantCols: 40, wantRows: 1},
		{name: "invalid", width: 0, height: 0, maxCols: 10, maxRows: 10},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cols, rows := Grid(test.width, test.height, test.maxCols, test.maxRows)
			if cols != test.wantCols || rows != test.wantRows {
				t.Fatalf("Grid() = %dx%d, want %dx%d", cols, rows, test.wantCols, test.wantRows)
			}
			if cols > test.maxCols || rows > test.maxRows {
				t.Fatalf("Grid() exceeded the box: %dx%d", cols, rows)
			}
		})
	}
}

func TestImageIDStaysInTheColorNamespace(t *testing.T) {
	if ImageID(0) != 0 || ImageID(1) != 1 || ImageID(254) != 254 || ImageID(255) != 1 || ImageID(509) != 1 {
		t.Fatalf("ImageID mapping changed: %d %d %d %d", ImageID(0), ImageID(1), ImageID(254), ImageID(255))
	}
}

func TestTransmitChunksAndPlacement(t *testing.T) {
	payload := make([]byte, 6000)
	for i := range payload {
		payload[i] = byte(i)
	}
	upload := Upload(payload, 7, 12, 4, false)
	encoded := base64.StdEncoding.EncodeToString(payload)

	frames := strings.Split(upload, "\x1b\\")
	if count := len(frames); count != 4 {
		t.Fatalf("got %d split frames, want 4", count)
	}
	if !strings.HasPrefix(frames[0], "\x1b_Ga=t,f=100,q=2,i=7,m=1;") {
		t.Fatalf("first frame header = %q", frames[0][:40])
	}
	if !strings.HasPrefix(frames[1], "\x1b_Gm=0;") {
		t.Fatalf("last frame header = %q", frames[1][:20])
	}
	first := strings.TrimPrefix(frames[0], "\x1b_Ga=t,f=100,q=2,i=7,m=1;")
	second := strings.TrimPrefix(frames[1], "\x1b_Gm=0;")
	if len(first) != 4096 || len(first)%4 != 0 || first+second != encoded {
		t.Fatalf("chunks are %d and %d bytes", len(first), len(second))
	}
	placement := frames[2]
	if placement != "\x1b_Ga=p,U=1,i=7,p=1,c=12,r=4,q=2" {
		t.Fatalf("placement = %q", placement)
	}
	if Delete(7, false) != "\x1b_Ga=d,d=I,i=7,q=2\x1b\\" {
		t.Fatalf("delete = %q", Delete(7, false))
	}
}

func TestTmuxPassthroughDoublesEscapes(t *testing.T) {
	sequence := Upload([]byte("png"), 3, 2, 1, true)
	if !strings.HasPrefix(sequence, "\x1bPtmux;\x1b") || !strings.HasSuffix(sequence, "\x1b\\") {
		t.Fatalf("missing tmux wrapper: %q", sequence)
	}
	wrapped := Place(3, 2, 1, true)
	inner := strings.TrimSuffix(strings.TrimPrefix(wrapped, "\x1bPtmux;\x1b"), "\x1b\\")
	if strings.ReplaceAll(inner, "\x1b\x1b", "\x1b") != Place(3, 2, 1, false) {
		t.Fatal("tmux wrapper did not round-trip the inner graphics escapes")
	}
	if frame := Delete(3, true); !strings.Contains(frame, "\x1b\x1b_Ga=d,d=I,i=3,q=2\x1b\x1b\\") {
		t.Fatalf("delete wrapper = %q", frame)
	}
}

func TestPlaceholderRowsParseIntoOneCellPerColumn(t *testing.T) {
	rows, ok := PlaceholderRows(42, 3, 2, colorprofile.TrueColor)
	if !ok || len(rows) != 2 {
		t.Fatalf("PlaceholderRows() = %d rows, ok=%t", len(rows), ok)
	}
	if width := ansi.StringWidth(rows[0]); width != 3 {
		t.Fatalf("placeholder row width = %d, want 3", width)
	}
	line := uv.NewStyledString(rows[1]).Lines(ansi.GraphemeWidth)[0]
	if len(line) != 3 {
		t.Fatalf("cell buffer kept %d cells, want 3", len(line))
	}
	first := line[0].Content
	if !strings.HasPrefix(first, string(placeholder)) || utf8.RuneCountInString(first) != 3 {
		t.Fatalf("first cell content = %q", first)
	}
	runes := []rune(first)
	if runes[1] != diacritics[1] || runes[2] != diacritics[0] {
		t.Fatalf("row/column diacritics = %U, want %U %U", runes[1:], diacritics[1], diacritics[0])
	}
	if line[0].Width != 1 {
		t.Fatalf("placeholder cell width = %d", line[0].Width)
	}
	rendered := line.Render()
	if !strings.Contains(rendered, "38;2;0;0;42") {
		t.Fatalf("rendered placeholder lost its image id color: %q", rendered)
	}

	palette, ok := PlaceholderRows(42, 2, 1, colorprofile.ANSI256)
	if !ok || !strings.Contains(palette[0], "38;5;42") {
		t.Fatalf("256-color placeholder = %q", palette)
	}
	if _, ok := PlaceholderRows(42, 2, 1, colorprofile.ASCII); ok {
		t.Fatal("ASCII profile accepted a placeholder grid")
	}
}
