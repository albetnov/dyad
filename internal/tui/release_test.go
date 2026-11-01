package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestReleasePageListsAndShowsWorkSet(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = prepareReleases(t, m)
	if m.page != PageReleases || m.focus != FocusReleaseList {
		t.Fatalf("page = %v focus = %v", m.page, m.focus)
	}

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{
		"RELEASES", "REL-1", "PLANNED", "v1.0.0-beta", "OAuth beta",
		"TASKS", "TSK-2", "OAuth middleware", "Ready. Enter cuts.",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("release page is missing %q:\n%s", want, frame)
		}
	}

	m, _ = send(t, m, keyPress('j'))
	frame = ansi.Strip(m.View().Content)
	for _, want := range []string{"Search GA", "BLOCKED", "Q-4", "Ship with the known auth gap?"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("blocked release is missing %q:\n%s", want, frame)
		}
	}
}

func TestReleasePageCutsCleanRelease(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m = prepareReleases(t, m)

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("clean release did not return a cut command")
	}
	m, cmd = send(t, m, runCmd(t, cmd))
	if cmd == nil {
		t.Fatal("successful cut did not request a records reload")
	}
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}

	if len(loader.cuts) != 1 || loader.cuts[0].Force {
		t.Fatalf("cut calls = %+v, want one unforced cut", loader.cuts)
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "CUT") || !strings.Contains(frame, "Cut recorded.") {
		t.Fatalf("release page did not show the cut state:\n%s", frame)
	}
}

func TestReleasePageArmsAndForcesBlockedCut(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m = prepareBlockedRelease(t, m)

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd != nil {
		t.Fatal("first Enter on a blocked release should only arm the cut")
	}
	if !m.releases.CutArmed() {
		t.Fatal("release page is not armed after the first Enter")
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "Forced cut armed.") {
		t.Fatalf("armed state is not visible:\n%s", frame)
	}

	m, cmd = send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("second Enter did not return a cut command")
	}
	m, cmd = send(t, m, runCmd(t, cmd))
	if cmd == nil {
		t.Fatal("forced cut did not request a records reload")
	}
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}

	if len(loader.cuts) != 1 || !loader.cuts[0].Force {
		t.Fatalf("cut calls = %+v, want one forced cut", loader.cuts)
	}
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"CUT", "FORCED", "Cut recorded."} {
		if !strings.Contains(frame, want) {
			t.Fatalf("forced cut is missing %q:\n%s", want, frame)
		}
	}
}

func TestReleasePageArmResetsOnMove(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = prepareArmedRelease(t, m)
	if !m.releases.CutArmed() {
		t.Fatal("release page is not armed")
	}

	m, _ = send(t, m, keyPress('k'))
	if m.releases.CutArmed() {
		t.Fatal("moving the selection did not disarm the forced cut")
	}
}

func TestReleasePageEmptyState(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	loader.releases = nil

	m = prepareReleases(t, m)
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{
		"No releases declared.",
		"dyad release declare",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("empty release page is missing %q:\n%s", want, frame)
		}
	}
}

func TestReleasePageErrorsStayInDetail(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = prepareReleases(t, m)

	m, cmd := send(t, m, releaseCutMsg{err: errors.New("blocked by critical questions")})
	if cmd != nil {
		t.Fatal("failed cut returned a command")
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! blocked by critical questions") {
		t.Fatalf("cut failure is not in the detail card:\n%s", frame)
	}
}

func TestReleasePageEscReturnsToOrigin(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = prepareReleases(t, m)
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.page != PageDocket || m.focus != FocusTree {
		t.Fatalf("page = %v focus = %v after escape", m.page, m.focus)
	}
}

func TestReleasePageTabTogglesNarrowCard(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 60, 24)
	m = prepareReleases(t, m)
	if m.focus != FocusReleaseList {
		t.Fatalf("focus = %v", m.focus)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "RELEASES") || strings.Contains(frame, "Ready. Enter cuts.") {
		t.Fatalf("narrow page shows the wrong card:\n%s", frame)
	}
	m, _ = send(t, m, specialKey(tea.KeyTab))
	if m.focus != FocusReleaseDetail {
		t.Fatalf("focus = %v after tab", m.focus)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "Ready. Enter cuts.") {
		t.Fatalf("narrow detail is not visible:\n%s", frame)
	}
}
