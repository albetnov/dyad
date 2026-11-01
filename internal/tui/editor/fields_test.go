package editor

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// keyPress sends a rune as a key press.
func keyPress(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// specialKey sends a non-printing key.
func specialKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func TestInputFieldEditing(t *testing.T) {
	field := inputField{value: "abc", cursor: 3}
	field.handleKey(keyPress('d'))
	field.handleKey(specialKey(tea.KeyLeft))
	field.handleKey(keyPress('X'))
	if field.value != "abcXd" || field.cursor != 4 {
		t.Fatalf("value = %q cursor = %d, want abcXd at 4", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyBackspace))
	if field.value != "abcXd"[:3]+"d" || field.cursor != 3 {
		t.Fatalf("after backspace value = %q cursor = %d", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyHome))
	field.handleKey(keyPress('Z'))
	if field.value != "Zabcd" || field.cursor != 1 {
		t.Fatalf("after home insert value = %q cursor = %d", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyEnd))
	field.handleKey(specialKey(tea.KeyDelete))
	if field.value != "Zabcd" {
		t.Fatalf("delete at end changed the value to %q", field.value)
	}
	field.insert(" multi\nline")
	if strings.ContainsAny(field.value, "\n") {
		t.Fatalf("insert kept a newline: %q", field.value)
	}
}
