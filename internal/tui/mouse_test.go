package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func mouseOptions() Options {
	options := baseOptions()
	options.Mouse = true
	return options
}

func click(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func wheel(button tea.MouseButton, x, y int) tea.MouseWheelMsg {
	return tea.MouseWheelMsg{X: x, Y: y, Button: button}
}

func TestMouseClickSelectsRow(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)

	m, cmd := send(t, m, click(5, 13))
	if m.selectedID != 3 {
		t.Fatalf("selectedID = %s, want TSK-3", m.selectedID)
	}
	if m.focus != FocusTree {
		t.Fatalf("focus = %v, want FocusTree", m.focus)
	}
	if msg := runCmd(t, cmd).(detailMsg); msg.taskID != 3 {
		t.Fatalf("detail taskID = %s, want TSK-3", msg.taskID)
	}
}

func TestMouseClickGapBetweenTiles(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)
	before := m.selectedID

	// Row 6 is the gap between the first two tiles; row 7 is TSK-2's top edge.
	m, _ = send(t, m, click(5, 6))
	if m.selectedID != before {
		t.Fatalf("clicking the tile gap selected %s", m.selectedID)
	}
	m, _ = send(t, m, click(5, 7))
	if m.selectedID != 2 {
		t.Fatalf("clicking the second tile selected %s, want TSK-2", m.selectedID)
	}
}

func TestMouseClickMarkerToggles(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)

	m, _ = send(t, m, click(4, 8))
	if !m.collapsed[2] {
		t.Fatal("clicking the TSK-2 marker did not collapse it")
	}
	if len(m.rows) != 3 {
		t.Fatalf("rows after click = %d, want 3", len(m.rows))
	}
	if m.selectedID != 2 {
		t.Fatalf("selectedID = %s, want TSK-2", m.selectedID)
	}
}

func TestMouseClickFocusesInspector(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)

	m, _ = send(t, m, click(m.treeWidth+3+5, 2+5))
	if m.focus != FocusInspector {
		t.Fatalf("focus = %v, want FocusInspector", m.focus)
	}
}

func TestMouseClickFooterQuit(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)

	_, spans := m.footerLayout()
	if len(spans) == 0 || spans[0].action != actionQuit {
		t.Fatalf("footer spans = %+v, want a quit hint first", spans)
	}

	_, cmd := send(t, m, click(spans[0].start, m.height-1))
	if _, ok := runCmd(t, cmd).(tea.QuitMsg); !ok {
		t.Fatal("footer quit click did not quit")
	}
}

func TestMouseWheelTreeMovesSelection(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)

	m, _ = send(t, m, wheel(tea.MouseWheelDown, 2, 2+2))
	if m.selectedID != 2 {
		t.Fatalf("selectedID after wheel down = %s, want TSK-2", m.selectedID)
	}
	m, _ = send(t, m, wheel(tea.MouseWheelUp, 2, 2+2))
	if m.selectedID != 1 {
		t.Fatalf("selectedID after wheel up = %s, want TSK-1", m.selectedID)
	}
}

func TestMouseWheelInspectorScrolls(t *testing.T) {
	// A 24-row terminal fits the whole card, so scroll at a height where the
	// document actually overflows.
	m, _ := sizedLoaded(t, mouseOptions(), 80, 14)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})
	if m.maxInspectorOffset() < 3 {
		t.Fatalf("inspector does not overflow: max = %d", m.maxInspectorOffset())
	}

	m, _ = send(t, m, wheel(tea.MouseWheelDown, m.treeWidth+3, 2+8))
	if m.inspectorOffset != 3 {
		t.Fatalf("inspectorOffset = %d, want 3", m.inspectorOffset)
	}
}

func TestMouseWheelNavigatesDrawer(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)
	m, cmd := send(t, m, keyPress('d'))
	m, _ = send(t, m, runCmd(t, cmd))

	m, _ = send(t, m, wheel(tea.MouseWheelDown, m.treeWidth+3, 2+8))
	if m.drawerIndex != 1 {
		t.Fatalf("drawerIndex = %d, want the wheel to select DEC-2", m.drawerIndex)
	}
}

func TestMouseIgnoredWhileEditing(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))

	before := m.selectedID
	m, _ = send(t, m, click(5, 4))
	if m.selectedID != before {
		t.Fatalf("tree click moved the selection to %s while the form was open", m.selectedID)
	}
	m, _ = send(t, m, wheel(tea.MouseWheelDown, 2, 2+2))
	if m.selectedID != before {
		t.Fatalf("wheel moved the selection to %s while the form was open", m.selectedID)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	m, _ = send(t, m, keyPress('/'))
	m, _ = send(t, m, click(5, 4))
	if m.selectedID != before {
		t.Fatalf("tree click moved the selection to %s while searching", m.selectedID)
	}
}

func TestMouseDisabled(t *testing.T) {
	options := baseOptions()
	m, _ := sizedLoaded(t, options, 80, 24)
	if got := m.View().MouseMode; got != tea.MouseModeNone {
		t.Fatalf("MouseMode = %v, want MouseModeNone", got)
	}

	before := m.selectedID
	m, _ = send(t, m, click(5, 4))
	if m.selectedID != before {
		t.Fatalf("selectedID = %s, want unchanged %s", m.selectedID, before)
	}
}

func TestMouseIgnoredWhenTooSmall(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 50, 10)

	_, cmd := send(t, m, click(0, m.height-1))
	if cmd != nil {
		t.Fatal("footer click acted on an undrawn frame")
	}
	m, _ = send(t, m, wheel(tea.MouseWheelDown, 2, 2))
	if m.selectedID != 1 {
		t.Fatalf("wheel changed the selection to %s", m.selectedID)
	}
}

func TestMouseClickOutsideRegionsIgnored(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 80, 24)
	before := m.selectedID

	m, _ = send(t, m, click(5, 0))
	if m.selectedID != before || m.selected != 0 || m.focus != FocusTree || m.inspectorOffset != 0 {
		t.Fatalf("band click changed state: selectedID=%s selected=%d focus=%v offset=%d",
			m.selectedID, m.selected, m.focus, m.inspectorOffset)
	}
}
