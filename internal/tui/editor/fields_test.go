package editor

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// keyPress sends a rune as a key press.
func keyPress(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// specialKey sends a non-printing key.
func specialKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

// ctrlKey sends a control chord.
func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

func TestInputFieldEditing(t *testing.T) {
	field := inputField{value: "abc", cursor: 3}
	field.handleKey(keyPress('d'), 10)
	field.handleKey(specialKey(tea.KeyLeft), 10)
	field.handleKey(keyPress('X'), 10)
	if field.value != "abcXd" || field.cursor != 4 {
		t.Fatalf("value = %q cursor = %d, want abcXd at 4", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyBackspace), 10)
	if field.value != "abcXd"[:3]+"d" || field.cursor != 3 {
		t.Fatalf("after backspace value = %q cursor = %d", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyHome), 10)
	field.handleKey(keyPress('Z'), 10)
	if field.value != "Zabcd" || field.cursor != 1 {
		t.Fatalf("after home insert value = %q cursor = %d", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyEnd), 10)
	field.handleKey(specialKey(tea.KeyDelete), 10)
	if field.value != "Zabcd" {
		t.Fatalf("delete at end changed the value to %q", field.value)
	}
	field.insert(" multi\nline")
	if strings.ContainsAny(field.value, "\n") {
		t.Fatalf("insert kept a newline: %q", field.value)
	}
}

func TestTextareaKeepsLinesAndMovesByWrappedLine(t *testing.T) {
	field := inputField{value: "one two", cursor: 3, multiline: true}
	field.handleKey(keyPress('\n'), 10)
	field.handleKey(keyPress('x'), 10)
	if field.value != "one\nx two" || field.cursor != 5 {
		t.Fatalf("value = %q cursor = %d, want a newline inserted", field.value, field.cursor)
	}

	field = inputField{value: "ab\ncdef", cursor: 1, multiline: true}
	field.handleKey(specialKey(tea.KeyDown), 10)
	if field.cursor != 4 {
		t.Fatalf("down moved the cursor to %d, want the same column on line two", field.cursor)
	}
	field.handleKey(specialKey(tea.KeyDown), 10)
	if field.cursor != 4 {
		t.Fatalf("down on the last line moved the cursor to %d", field.cursor)
	}
	field.handleKey(specialKey(tea.KeyHome), 10)
	if field.cursor != 3 {
		t.Fatalf("home moved the cursor to %d, want the line start", field.cursor)
	}
	field.handleKey(specialKey(tea.KeyEnd), 10)
	if field.cursor != 7 {
		t.Fatalf("end moved the cursor to %d, want the line end", field.cursor)
	}
	field.handleKey(specialKey(tea.KeyUp), 10)
	if field.cursor != 2 {
		t.Fatalf("up moved the cursor to %d, want the same column clamped to line one", field.cursor)
	}

	if got := formatCriteria(nil); got != "" {
		t.Fatalf("empty criteria = %q", got)
	}
}

func TestChecklistFieldTypesAndToggles(t *testing.T) {
	field := inputField{multiline: true, checklist: true}

	field.handleKey(keyPress('a'), 20)
	if field.value != "[ ] a" || field.cursor != 5 {
		t.Fatalf("first character = %q at %d, want a seeded unchecked item", field.value, field.cursor)
	}

	field.handleKey(specialKey(tea.KeyEnter), 20)
	field.insert("b")
	if field.value != "[ ] a\n[ ] b" {
		t.Fatalf("new line = %q, want an unchecked item prefix", field.value)
	}

	field.toggleCheck()
	if field.value != "[ ] a\n[x] b" {
		t.Fatalf("toggle on = %q", field.value)
	}
	field.toggleCheck()
	if field.value != "[ ] a\n[ ] b" {
		t.Fatalf("toggle off = %q", field.value)
	}

	field.handleKey(specialKey(tea.KeyEnter), 20)
	if field.value != "[ ] a\n[ ] b\n[ ] " {
		t.Fatalf("empty item = %q", field.value)
	}
	field.handleKey(specialKey(tea.KeyBackspace), 20)
	if field.value != "[ ] a\n[ ] b" {
		t.Fatalf("backspace on an empty item = %q, want the item and its newline gone", field.value)
	}

	if got := parseCriteria("[ ] \n[x]\n[x] done\nplain"); len(got) != 2 ||
		got[0].Text != "done" || !got[0].Satisfied || got[1].Text != "plain" {
		t.Fatalf("criteria = %+v, want empty items dropped", got)
	}
}

func TestWrapFieldTracksOffsets(t *testing.T) {
	wrapped := wrapField("abcd\nef", 2)
	if len(wrapped.lines) != 3 || wrapped.lines[0] != "ab" || wrapped.lines[1] != "cd" || wrapped.lines[2] != "ef" {
		t.Fatalf("lines = %q", wrapped.lines)
	}
	if wrapped.starts[0] != 0 || wrapped.starts[1] != 2 || wrapped.starts[2] != 5 {
		t.Fatalf("starts = %v", wrapped.starts)
	}
	if wrapped.ends[0] != 2 || wrapped.ends[1] != 4 || wrapped.ends[2] != 7 {
		t.Fatalf("ends = %v", wrapped.ends)
	}
	if got := ansi.Strip(wrapped.lines[1]); got != "cd" {
		t.Fatalf("line one = %q", got)
	}
}
