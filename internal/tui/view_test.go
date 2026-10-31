package tui

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var updateGolden = flag.Bool("update", false, "update golden files")

type frameCase struct {
	name         string
	width        int
	height       int
	inspectorTab bool
}

func frameCases() []frameCase {
	return []frameCase{
		{name: "wide_120x30", width: 120, height: 30},
		{name: "wide_90x24", width: 90, height: 24},
		{name: "wide_80x24", width: 80, height: 24},
		{name: "narrow_60x24", width: 60, height: 24},
		{name: "narrow_inspector_60x24", width: 60, height: 24, inspectorTab: true},
		{name: "too_small_50x10", width: 50, height: 10},
	}
}

// buildFrameCase builds the shared fixture state for a golden frame.
func buildFrameCase(t *testing.T, c frameCase) Model {
	t.Helper()
	m, loader := newTestModel(t, baseOptions())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: c.width, Height: c.height})
	m, _ = send(t, m, loadedMsgFor(t, loader))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})
	if c.inspectorTab {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	return m
}

func TestFrames(t *testing.T) {
	for _, c := range frameCases() {
		t.Run(c.name, func(t *testing.T) {
			m := buildFrameCase(t, c)
			got := m.View().Content
			path := filepath.Join("testdata", c.name+".golden")

			if *updateGolden {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatalf("MkdirAll() error = %v", err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatalf("WriteFile() error = %v", err)
				}
				return
			}

			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile() error = %v", err)
			}
			if got != string(want) {
				t.Fatalf("frame mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}

func TestFrameWidths(t *testing.T) {
	for _, c := range frameCases() {
		t.Run(c.name, func(t *testing.T) {
			m := buildFrameCase(t, c)
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != c.height {
				t.Fatalf("frame has %d lines, want %d", len(lines), c.height)
			}
			for i, line := range lines {
				if width := lipgloss.Width(line); width > c.width {
					t.Fatalf("line %d is %d cells wide, want <= %d: %q", i, width, c.width, line)
				}
			}
		})
	}
}

func TestFooterHints(t *testing.T) {
	wide, _ := sizedLoaded(t, baseOptions(), 80, 24)
	line, _ := wide.footerLayout()
	if want := "q quit | tab pane | j/k move | h/l fold | enter toggle | r refresh"; line != want {
		t.Fatalf("wide tree footer = %q, want %q", line, want)
	}

	narrow, _ := sizedLoaded(t, baseOptions(), 60, 24)
	line, _ = narrow.footerLayout()
	if want := "q quit | tab inspector | j/k move | h/l fold | enter toggle"; line != want {
		t.Fatalf("narrow tree footer = %q, want %q", line, want)
	}

	narrow, _ = send(t, narrow, specialKey(tea.KeyTab))
	line, _ = narrow.footerLayout()
	if want := "q quit | tab tasks | j/k scroll | r refresh"; line != want {
		t.Fatalf("narrow inspector footer = %q, want %q", line, want)
	}
}
