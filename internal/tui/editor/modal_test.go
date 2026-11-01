package editor

import (
	"context"
	"testing"

	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

func TestModalRowCountMatchesBuiltContent(t *testing.T) {
	build := func() Model {
		m := New(context.Background(), nil, task.AgentInfo{}, theme.New(false, false), keys.Default())
		m.OpenNew()
		return m
	}

	for _, height := range []int{8, 12, 15, 20, 23, 30} {
		m := build()
		m.SetGeometry(70, height)
		if got, want := len(m.buildModal().lines), m.modalTotal(); got != want {
			t.Fatalf("height %d: built %d rows, modalTotal reports %d", height, got, want)
		}
	}

	m := build()
	m.SetGeometry(70, 20)
	m.openParentPicker("")
	if got, want := len(m.buildModal().lines), m.modalTotal(); got != want {
		t.Fatalf("parent picker: built %d rows, modalTotal reports %d", got, want)
	}

	m = build()
	m.SetGeometry(70, 20)
	m.err = "title is required"
	m.busy = true
	if got, want := len(m.buildModal().lines), m.modalTotal(); got != want {
		t.Fatalf("error and saving: built %d rows, modalTotal reports %d", got, want)
	}

	m = build()
	m.SetGeometry(70, 8)
	m.syncScroll()
	if got := m.ModalRight(); got != "1/16" {
		t.Fatalf("modal scroll label = %q, want 1/16", got)
	}
}
