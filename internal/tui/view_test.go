package tui

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/termimage"
)

var updateGolden = flag.Bool("update-tui-golden", false, "update TUI golden files")

type frameCase struct {
	name         string
	width        int
	height       int
	inspectorTab bool
	color        bool
	light        bool
	images       bool
	prepare      func(t *testing.T, m Model) Model
}

// prepareNewForm opens the new-task form with a title typed.
func prepareNewForm(t *testing.T, m Model) Model {
	t.Helper()
	m = leader(t, m, 't', 'n')
	return typeText(t, m, "Draft task")
}

// prepareParentPicker opens the new-task form with its parent dropdown open.
func prepareParentPicker(t *testing.T, m Model) Model {
	t.Helper()
	m = leader(t, m, 't', 'n')
	m = typeText(t, m, "Draft task")
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))
	return m
}

// prepareDescriptionPreview opens the new-task form on DESC with Markdown and
// renders the preview.
func prepareDescriptionPreview(t *testing.T, m Model) Model {
	t.Helper()
	m = leader(t, m, 't', 'n')
	m = typeText(t, m, "Draft task")
	for range 4 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m = typeText(t, m, "## Context **bold** `code`")
	m, _ = send(t, m, ctrlKey('p'))
	return m
}

// prepareAttachmentImageReader loads the image preview for ATT-2.
func prepareAttachmentImageReader(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareAttachmentImage(t, m)
	m, load := send(t, m, specialKey(tea.KeyEnter))
	if load == nil {
		t.Fatal("image enter returned no load command")
	}
	m, _ = send(t, m, runCmd(t, load))
	return m
}

// prepareFinder opens the cross-project finder on a query and waits for its
// result.
func prepareFinder(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, ctrlKey('f'))
	for _, r := range "oauth" {
		var cmd tea.Cmd
		m, cmd = send(t, m, keyPress(r))
		if cmd != nil {
			m, _ = send(t, m, runCmd(t, cmd))
		}
	}
	return m
}

// prepareAttachments opens the file drawer for the selected task.
func prepareAttachments(t *testing.T, m Model) Model {
	t.Helper()
	m = leader(t, m, 'f', 't')
	return m
}

// prepareAttachmentsEmpty selects a task with no files and opens its drawer.
func prepareAttachmentsEmpty(t *testing.T, m Model) Model {
	t.Helper()
	m, cmd := send(t, m, keyPress('j'))
	if cmd != nil {
		m, _ = send(t, m, runCmd(t, cmd))
	}
	m = leader(t, m, 'f', 't')
	return m
}

// prepareAttachmentPreview opens the Markdown reader on the first file.
func prepareAttachmentPreview(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareAttachments(t, m)
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("attachment preview returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	return m
}

// prepareAttachmentTOC opens the Markdown reader's full-width table of
// contents at a narrow width.
func prepareAttachmentTOC(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareAttachmentPreview(t, m)
	m, _ = send(t, m, keyPress('t'))
	return m
}

// prepareAttachmentImage selects the non-text file in the drawer.
func prepareAttachmentImage(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareAttachments(t, m)
	m, _ = send(t, m, keyPress('j'))
	return m
}

// prepareFinderQuery types a query and waits for its result.
func prepareFinderQuery(t *testing.T, m Model, query string) Model {
	t.Helper()
	m, _ = send(t, m, ctrlKey('f'))
	for _, r := range query {
		var cmd tea.Cmd
		m, cmd = send(t, m, keyPress(r))
		if cmd != nil {
			m, _ = send(t, m, runCmd(t, cmd))
		}
	}
	return m
}

// prepareFinderEmpty opens the finder before a query is typed.
func prepareFinderEmpty(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, ctrlKey('f'))
	return m
}

// prepareFinderNoMatches searches for a term the fixture does not hold.
func prepareFinderNoMatches(t *testing.T, m Model) Model {
	t.Helper()
	return prepareFinderQuery(t, m, "zzz")
}

// prepareDelete opens the delete card for a leaf task.
func prepareDelete(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, keyPress('j'))
	m = leader(t, m, 't', 'd')
	return m
}

// prepareDeleteArmed arms the deletion of a leaf task.
func prepareDeleteArmed(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareDelete(t, m)
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	return m
}

// prepareDeleteBlocked opens the delete card for a parent task.
func prepareDeleteBlocked(t *testing.T, m Model) Model {
	t.Helper()
	m = leader(t, m, 't', 'd')
	return m
}

// prepareDecisions opens the decisions drawer.
func prepareDecisions(t *testing.T, m Model) Model {
	t.Helper()
	m, cmd := leaderCmd(t, m, 'd')
	if cmd == nil {
		t.Fatal("drawer did not load records")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	return m
}

// prepareReleases opens the releases drawer on its first planned milestone.
func prepareReleases(t *testing.T, m Model) Model {
	t.Helper()
	// The release fixtures belong to TSK-2; selecting it first makes the
	// page's task-to-release preselection deterministic.
	m.tree.SelectID(2)
	m, cmd := send(t, m, keyPress('3'))
	if cmd == nil {
		t.Fatal("release page did not load records")
	}
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}
	return m
}

// prepareBlockedRelease selects the planned release with a critical blocker.
func prepareBlockedRelease(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareReleases(t, m)
	m, _ = send(t, m, keyPress('j'))
	return m
}

// prepareArmedRelease arms the forced cut on the blocked release.
func prepareArmedRelease(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareBlockedRelease(t, m)
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	return m
}

// prepareCutRelease cuts the clean planned release and reloads the drawer.
func prepareCutRelease(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareReleases(t, m)
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("release cut returned no command")
	}
	m, cmd = send(t, m, runCmd(t, cmd))
	if cmd == nil {
		t.Fatal("release cut did not request a records reload")
	}
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}
	return m
}

func frameCases() []frameCase {
	return []frameCase{
		{name: "wide_120x30", width: 120, height: 30},
		{
			name: "wide_nested_120x30", width: 120, height: 30,
			prepare: func(t *testing.T, m Model) Model {
				m, cmd := send(t, m, keyPress('j'))
				if cmd != nil {
					m, _ = send(t, m, runCmd(t, cmd))
				}
				return m
			},
		},
		{name: "wide_90x24", width: 90, height: 24},
		{name: "wide_80x24", width: 80, height: 24},
		{name: "wide_80x26", width: 80, height: 26},
		{name: "narrow_60x24", width: 60, height: 24},
		{name: "narrow_inspector_60x24", width: 60, height: 24, inspectorTab: true},
		{name: "narrow_60x12", width: 60, height: 12},
		{name: "too_small_50x10", width: 50, height: 10},
		{name: "form_new_80x24", width: 80, height: 24, prepare: prepareNewForm},
		{name: "form_new_120x30", width: 120, height: 30, prepare: prepareNewForm},
		{name: "form_preview_80x24", width: 80, height: 24, prepare: prepareDescriptionPreview},
		{name: "form_preview_120x30", width: 120, height: 30, prepare: prepareDescriptionPreview},
		{name: "form_preview_60x12", width: 60, height: 12, prepare: prepareDescriptionPreview},
		{
			name: "form_criteria_80x24", width: 80, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m = leader(t, m, 't', 'n')
				m = typeText(t, m, "Draft task")
				for range 3 {
					m, _ = send(t, m, specialKey(tea.KeyTab))
				}
				m = typeText(t, m, "first")
				m, _ = send(t, m, specialKey(tea.KeyEnter))
				m = typeText(t, m, "second")
				m, _ = send(t, m, ctrlKey('t'))
				return m
			},
		},
		{name: "form_new_60x24", width: 60, height: 24, prepare: prepareNewForm},
		{name: "form_new_60x12", width: 60, height: 12, prepare: prepareNewForm},
		{name: "form_parents_80x24", width: 80, height: 24, prepare: prepareParentPicker},
		{name: "form_parents_60x24", width: 60, height: 24, prepare: prepareParentPicker},
		{name: "form_parents_60x12", width: 60, height: 12, prepare: prepareParentPicker},
		{
			name: "form_scopes_80x24", width: 80, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m = leader(t, m, 't', 'n')
				m = typeText(t, m, "Draft task")
				m, _ = send(t, m, specialKey(tea.KeyTab))
				m, _ = send(t, m, specialKey(tea.KeyTab))
				var cmd tea.Cmd
				m, cmd = send(t, m, specialKey(tea.KeySpace))
				if cmd == nil {
					t.Fatal("the scope picker did not load ledger records")
				}
				m, _ = send(t, m, runCmd(t, cmd))
				m = typeText(t, m, "auth")
				m, _ = send(t, m, specialKey(tea.KeyEnter))
				return m
			},
		},
		{
			name: "form_scopes_60x24", width: 60, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m = leader(t, m, 't', 'n')
				m = typeText(t, m, "Draft task")
				m, _ = send(t, m, specialKey(tea.KeyTab))
				m, _ = send(t, m, specialKey(tea.KeyTab))
				var cmd tea.Cmd
				m, cmd = send(t, m, specialKey(tea.KeySpace))
				if cmd == nil {
					t.Fatal("the scope picker did not load ledger records")
				}
				m, _ = send(t, m, runCmd(t, cmd))
				m = typeText(t, m, "auth")
				m, _ = send(t, m, specialKey(tea.KeyEnter))
				return m
			},
		},
		{
			name: "form_scopes_60x12", width: 60, height: 12,
			prepare: func(t *testing.T, m Model) Model {
				m = leader(t, m, 't', 'n')
				m = typeText(t, m, "Draft task")
				m, _ = send(t, m, specialKey(tea.KeyTab))
				m, _ = send(t, m, specialKey(tea.KeyTab))
				var cmd tea.Cmd
				m, cmd = send(t, m, specialKey(tea.KeySpace))
				if cmd == nil {
					t.Fatal("the scope picker did not load ledger records")
				}
				m, _ = send(t, m, runCmd(t, cmd))
				m = typeText(t, m, "auth")
				m, _ = send(t, m, specialKey(tea.KeyEnter))
				return m
			},
		},
		{
			name: "form_edit_80x24", width: 80, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m = leader(t, m, 't', 'e')
				return m
			},
		},
		{
			name: "form_status_80x24", width: 80, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m = leader(t, m, 't', 's')
				return m
			},
		},
		{name: "delete_120x30", width: 120, height: 30, prepare: prepareDelete},
		{name: "delete_80x24", width: 80, height: 24, prepare: prepareDelete},
		{name: "delete_60x12", width: 60, height: 12, prepare: prepareDelete},
		{name: "delete_armed_80x24", width: 80, height: 24, prepare: prepareDeleteArmed},
		{name: "delete_blocked_80x24", width: 80, height: 24, prepare: prepareDeleteBlocked},
		{name: "color_delete_80x24", width: 80, height: 24, color: true, prepare: prepareDelete},
		{name: "light_delete_80x24", width: 80, height: 24, color: true, light: true, prepare: prepareDelete},
		{name: "drawer_decisions_120x30", width: 120, height: 30, prepare: prepareDecisions},
		{name: "releases_120x30", width: 120, height: 30, prepare: prepareReleases},
		{name: "releases_80x24", width: 80, height: 24, prepare: prepareReleases},
		{name: "releases_60x12", width: 60, height: 12, prepare: prepareReleases},
		{name: "releases_blocked_80x24", width: 80, height: 24, prepare: prepareBlockedRelease},
		{name: "releases_armed_80x24", width: 80, height: 24, prepare: prepareArmedRelease},
		{name: "releases_cut_80x24", width: 80, height: 24, prepare: prepareCutRelease},
		{name: "color_releases_80x24", width: 80, height: 24, color: true, prepare: prepareReleases},
		{name: "finder_120x30", width: 120, height: 30, prepare: prepareFinder},
		{name: "finder_empty_80x24", width: 80, height: 24, prepare: prepareFinderEmpty},
		{name: "finder_no_matches_80x24", width: 80, height: 24, prepare: prepareFinderNoMatches},
		{name: "finder_80x24", width: 80, height: 24, prepare: prepareFinder},
		{name: "finder_60x24", width: 60, height: 24, prepare: prepareFinder},
		{name: "finder_60x12", width: 60, height: 12, prepare: prepareFinder},
		{name: "attachments_120x30", width: 120, height: 30, prepare: prepareAttachments},
		{name: "attachments_80x24", width: 80, height: 24, prepare: prepareAttachments},
		{name: "attachments_60x12", width: 60, height: 12, prepare: prepareAttachments},
		{name: "attachments_empty_80x24", width: 80, height: 24, prepare: prepareAttachmentsEmpty},
		{name: "attachment_preview_120x30", width: 120, height: 30, prepare: prepareAttachmentPreview},
		{name: "attachment_preview_80x24", width: 80, height: 24, prepare: prepareAttachmentPreview},
		{name: "attachment_preview_60x12", width: 60, height: 12, prepare: prepareAttachmentPreview},
		{name: "attachment_toc_60x12", width: 60, height: 12, prepare: prepareAttachmentTOC},
		{name: "attachment_image_80x24", width: 80, height: 24, prepare: prepareAttachmentImage},
		{name: "attachment_image_reader_60x12", width: 60, height: 12, images: true, prepare: prepareAttachmentImageReader},
		{
			name: "drawer_questions_80x24", width: 80, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m, cmd := leaderCmd(t, m, 'q')
				if cmd == nil {
					t.Fatal("drawer did not load records")
				}
				m, _ = send(t, m, runCmd(t, cmd))
				return m
			},
		},
		{
			name: "drawer_questions_60x24", width: 60, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m, cmd := leaderCmd(t, m, 'q')
				if cmd == nil {
					t.Fatal("drawer did not load records")
				}
				m, _ = send(t, m, runCmd(t, cmd))
				return m
			},
		},
		{name: "color_wide_120x30", width: 120, height: 30, color: true},
		{name: "color_narrow_60x24", width: 60, height: 24, color: true},
		{name: "color_form_new_80x24", width: 80, height: 24, color: true, prepare: prepareNewForm},
		{name: "color_form_preview_80x24", width: 80, height: 24, color: true, prepare: prepareDescriptionPreview},
		{
			name: "color_form_criteria_80x24", width: 80, height: 24, color: true,
			prepare: func(t *testing.T, m Model) Model {
				m = leader(t, m, 't', 'n')
				m = typeText(t, m, "Draft task")
				for range 3 {
					m, _ = send(t, m, specialKey(tea.KeyTab))
				}
				m = typeText(t, m, "first")
				m, _ = send(t, m, specialKey(tea.KeyEnter))
				m = typeText(t, m, "second")
				m, _ = send(t, m, ctrlKey('t'))
				return m
			},
		},
		{name: "color_form_parents_80x24", width: 80, height: 24, color: true, prepare: prepareParentPicker},
		{name: "color_drawer_decisions_120x30", width: 120, height: 30, color: true, prepare: prepareDecisions},
		{name: "color_finder_120x30", width: 120, height: 30, color: true, prepare: prepareFinder},
		{name: "color_attachments_80x24", width: 80, height: 24, color: true, prepare: prepareAttachments},
		{name: "color_attachment_preview_120x30", width: 120, height: 30, color: true, prepare: prepareAttachmentPreview},
		{name: "color_attachment_preview_80x24", width: 80, height: 24, color: true, prepare: prepareAttachmentPreview},
		{name: "color_attachment_toc_60x12", width: 60, height: 12, color: true, prepare: prepareAttachmentTOC},
		{name: "light_attachment_preview_80x24", width: 80, height: 24, color: true, light: true, prepare: prepareAttachmentPreview},
		{name: "color_light_wide_120x30", width: 120, height: 30, color: true, light: true},
		{name: "light_form_preview_80x24", width: 80, height: 24, color: true, light: true, prepare: prepareDescriptionPreview},
		{
			name: "search_80x24", width: 80, height: 24,
			prepare: func(t *testing.T, m Model) Model {
				m, _ = send(t, m, keyPress('/'))
				for _, r := range "route" {
					m, _ = send(t, m, keyPress(r))
				}
				return m
			},
		},
		{name: "filter_80x24", width: 80, height: 24, prepare: prepareFilterCard},
		{name: "filter_120x30", width: 120, height: 30, prepare: prepareFilterCard},
		{name: "filter_60x12", width: 60, height: 12, prepare: prepareFilterCard},
		{name: "filter_sheet_60x12", width: 60, height: 12, prepare: prepareFilterSheet},
		{name: "filter_active_60x12", width: 60, height: 12, prepare: prepareFilterApplied},
		{name: "filter_sheet_80x24", width: 80, height: 24, prepare: prepareFilterSheet},
		{name: "filter_active_120x30", width: 120, height: 30, prepare: prepareFilterApplied},
		{name: "filter_active_80x24", width: 80, height: 24, prepare: prepareFilterApplied},
		{name: "filter_empty_80x24", width: 80, height: 24, prepare: prepareFilterEmpty},
		{name: "keys_80x24", width: 80, height: 24, prepare: prepareKeys},
		{name: "keys_120x30", width: 120, height: 30, prepare: prepareKeys},
		{name: "keys_task_80x24", width: 80, height: 24, prepare: prepareKeysTask},
		{name: "keys_all_80x24", width: 80, height: 24, prepare: prepareKeysAll},
		{name: "keys_all_120x30", width: 120, height: 30, prepare: prepareKeysAll},
		{name: "keys_task_60x12", width: 60, height: 12, prepare: prepareKeysTask},
		{name: "keys_60x12", width: 60, height: 12, prepare: prepareKeys},
		{name: "keys_all_60x12", width: 60, height: 12, prepare: prepareKeysAll},
		{name: "color_keys_80x24", width: 80, height: 24, color: true, prepare: prepareKeys},
		{name: "color_keys_task_80x24", width: 80, height: 24, color: true, prepare: prepareKeysTask},
		{name: "color_keys_all_80x24", width: 80, height: 24, color: true, prepare: prepareKeysAll},
		{name: "color_filter_80x24", width: 80, height: 24, color: true, prepare: prepareFilterCard},
		{name: "color_filter_active_80x24", width: 80, height: 24, color: true, prepare: prepareFilterApplied},
	}
}

// prepareKeys opens the leader index.
func prepareKeys(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, specialKey(tea.KeySpace))
	return m
}

// prepareKeysTask opens the leader index on the task group.
func prepareKeysTask(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareKeys(t, m)
	m, _ = send(t, m, keyPress('t'))
	return m
}

// prepareKeysAll opens the full key reference.
func prepareKeysAll(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, keyPress('?'))
	return m
}

// prepareFilterCard opens the filter card.
func prepareFilterCard(t *testing.T, m Model) Model {
	t.Helper()
	m = leader(t, m, 'v', 'f')
	return m
}

// prepareFilterSheet opens the owner facet inside the filter card.
func prepareFilterSheet(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareFilterCard(t, m)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	return m
}

// prepareFilterApplied filters to unclaimed work and closes the card.
func prepareFilterApplied(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareFilterSheet(t, m)
	m, _ = send(t, m, specialKey(tea.KeySpace))
	m = leader(t, m, 'v', 'f')
	return m
}

// prepareFilterEmpty filters to the local claim and closes the card, leaving no
// matching record in the fixture.
func prepareFilterEmpty(t *testing.T, m Model) Model {
	t.Helper()
	m = prepareFilterSheet(t, m)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeySpace))
	m = leader(t, m, 'v', 'f')
	return m
}

// buildFrameCase builds the shared fixture state for a golden frame.
func buildFrameCase(t *testing.T, c frameCase) Model {
	t.Helper()
	options := baseOptions()
	options.Color = c.color
	if c.images {
		options.Images = termimage.Support{Kitty: true}
	}
	m, loader := newTestModel(t, options)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: c.width, Height: c.height})
	if c.images {
		m, _ = send(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	}
	if c.light {
		m, _ = send(t, m, tea.BackgroundColorMsg{Color: color.RGBA{R: 255, G: 255, B: 255, A: 255}})
	}
	m, _ = send(t, m, loadedMsgFor(t, loader))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})
	if c.inspectorTab {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	if c.prepare != nil {
		m = c.prepare(t, m)
	}
	return m
}

func TestFrames(t *testing.T) {
	cases := frameCases()
	rendered := make(map[string]string, len(cases))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := buildFrameCase(t, c)
			got := m.View().Content
			rendered[c.name] = got
			assertFrameDimensions(t, got, c.width, c.height)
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
	assertColorFramesMatchMonoLayout(t, cases, rendered)
}

func assertFrameDimensions(t *testing.T, frame string, width, height int) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	if len(lines) != height {
		t.Fatalf("frame has %d lines, want %d", len(lines), height)
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != width {
			t.Fatalf("line %d is %d cells wide, want exactly %d: %q", i, got, width, line)
		}
	}
}

func TestFooterHints(t *testing.T) {
	wide, _ := sizedLoaded(t, baseOptions(), 80, 24)
	line, _ := wide.footerLayout()
	if want := " space keys  ? all keys  / search  tab pane  q quit"; line != want {
		t.Fatalf("wide tree footer = %q, want %q", line, want)
	}

	widest, _ := sizedLoaded(t, baseOptions(), 120, 30)
	line, _ = widest.footerLayout()
	if !strings.Contains(line, "space keys") || !strings.Contains(line, "/ search") {
		t.Fatalf("wide tree footer lacks find/files: %q", line)
	}

	narrow, _ := sizedLoaded(t, baseOptions(), 60, 24)
	line, _ = narrow.footerLayout()
	if want := " space keys  ? all keys  / search  tab inspector  q quit"; line != want {
		t.Fatalf("narrow tree footer = %q, want %q", line, want)
	}

	narrow, _ = send(t, narrow, specialKey(tea.KeyTab))
	line, _ = narrow.footerLayout()
	if want := " space keys  ? all keys  tab tasks  j/k scroll  q quit"; line != want {
		t.Fatalf("narrow inspector footer = %q, want %q", line, want)
	}

	form, _ := sizedLoaded(t, baseOptions(), 80, 24)
	form = leader(t, form, 't', 'n')
	line, _ = form.footerLayout()
	if want := " tab field  shift+tab back  enter save  esc cancel"; line != want {
		t.Fatalf("new-task footer = %q, want %q", line, want)
	}

	form, _ = send(t, form, specialKey(tea.KeyTab))
	line, _ = form.footerLayout()
	if want := " space pick  tab field  enter save  esc cancel"; line != want {
		t.Fatalf("parent field footer = %q, want %q", line, want)
	}

	form, _ = send(t, form, specialKey(tea.KeySpace))
	line, _ = form.footerLayout()
	if want := " type find  ↑/↓ move  enter choose  esc close"; line != want {
		t.Fatalf("parent picker footer = %q, want %q", line, want)
	}

	form, _ = send(t, form, specialKey(tea.KeyEscape))
	form, _ = send(t, form, specialKey(tea.KeyTab))
	line, _ = form.footerLayout()
	if want := " space pick  tab field  enter save  esc cancel"; line != want {
		t.Fatalf("scope field footer = %q, want %q", line, want)
	}

	form, _ = send(t, form, specialKey(tea.KeySpace))
	line, _ = form.footerLayout()
	if want := " type find  ↑/↓ move  enter choose  esc close"; line != want {
		t.Fatalf("scope picker footer = %q, want %q", line, want)
	}

	form, _ = send(t, form, specialKey(tea.KeyEscape))
	form, _ = send(t, form, specialKey(tea.KeyTab))
	line, _ = form.footerLayout()
	if want := " tab field  enter newline  ctrl+t check  ctrl+s save  esc cancel"; line != want {
		t.Fatalf("criteria checklist footer = %q, want %q", line, want)
	}

	form, _ = send(t, form, specialKey(tea.KeyTab))
	line, _ = form.footerLayout()
	if want := " tab field  enter newline  ctrl+p preview  ctrl+s save  esc cancel"; line != want {
		t.Fatalf("description textarea footer = %q, want %q", line, want)
	}

	drawer, _ := sizedLoaded(t, baseOptions(), 80, 24)
	drawer = leader(t, drawer, 'd')
	line, _ = drawer.footerLayout()
	if want := " space keys  f filter  s sort  j/k move  esc close"; line != want {
		t.Fatalf("drawer footer = %q, want %q", line, want)
	}

	search, _ := sizedLoaded(t, baseOptions(), 80, 24)
	search, _ = send(t, search, keyPress('/'))
	line, _ = search.footerLayout()
	if want := " enter apply  esc clear"; line != want {
		t.Fatalf("search footer = %q, want %q", line, want)
	}

	find, _ := sizedLoaded(t, baseOptions(), 80, 24)
	find, _ = send(t, find, ctrlKey('f'))
	line, _ = find.footerLayout()
	if want := " type find  ↑/↓ move  enter open task  esc close"; line != want {
		t.Fatalf("finder footer = %q, want %q", line, want)
	}
}

// monoCompanion names the monochrome case that must share a colour case's
// layout.
func monoCompanion(name string) string {
	companion := strings.TrimPrefix(name, "color_")
	return strings.TrimPrefix(companion, "light_")
}

func assertColorFramesMatchMonoLayout(t *testing.T, cases []frameCase, rendered map[string]string) {
	t.Helper()
	caseByName := make(map[string]frameCase, len(cases))
	for _, c := range cases {
		caseByName[c.name] = c
	}

	for _, c := range cases {
		if !c.color {
			continue
		}
		match, ok := caseByName[monoCompanion(c.name)]
		if !ok {
			t.Fatalf("colour case %q has no mono companion", c.name)
		}
		colorFrame, ok := rendered[c.name]
		if !ok {
			t.Fatalf("colour case %q was not rendered", c.name)
		}
		stripped := ansi.Strip(colorFrame)
		if strings.Contains(stripped, "\x1b") {
			t.Fatalf("colour case %q leaves ANSI codes behind: %q", c.name, stripped)
		}

		// Row 0 is the header: the mono tag only exists when colour is off, so
		// the deck and the footer are what has to stay cell-identical.
		colorLines := strings.Split(stripped, "\n")
		monoFrame, ok := rendered[match.name]
		if !ok {
			t.Fatalf("mono case %q was not rendered", match.name)
		}
		monoLines := strings.Split(ansi.Strip(monoFrame), "\n")
		if len(colorLines) != len(monoLines) {
			t.Fatalf("colour case %q has %d lines, want %d", c.name, len(colorLines), len(monoLines))
		}
		for i := range colorLines {
			if i == 0 {
				continue
			}
			if colorLines[i] != monoLines[i] {
				t.Fatalf("row %d of %q differs from %q:\n--- colour ---\n%s\n--- mono ---\n%s",
					i, c.name, match.name, colorLines[i], monoLines[i])
			}
		}
	}
}

func TestTreeDisclosureTracksCollapse(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, keyPress('j'))

	line, _ := treeRow(t, m, "TSK-2", "OAuth middleware")
	if !strings.Contains(ansi.Strip(line), "\u25be") {
		t.Fatalf("expanded parent tile has no disclosure: %q", ansi.Strip(line))
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	line, _ = treeRow(t, m, "TSK-2", "OAuth middleware")
	if !strings.Contains(ansi.Strip(line), "\u25b8") {
		t.Fatalf("collapsed parent tile has no disclosure: %q", ansi.Strip(line))
	}

	leaf, _ := treeRow(t, m, "TSK-1", "Repo contract and module path")
	if strings.ContainsAny(ansi.Strip(leaf), "\u25be\u25b8") {
		t.Fatalf("leaf tile carries a disclosure: %q", ansi.Strip(leaf))
	}
}

// treeRow returns the styled title line and index of a task tile inside the
// tree card. The tile's top edge, one line above, names the task.
func treeRow(t *testing.T, m Model, id, title string) (string, int) {
	t.Helper()
	lines := strings.Split(m.View().Content, "\n")
	for i, line := range lines {
		plain := ansi.Strip(line)
		if !strings.HasPrefix(plain, "\u2551") && !strings.HasPrefix(plain, "\u2502") {
			continue
		}
		if !strings.Contains(plain, title) || i == 0 {
			continue
		}
		if edge := ansi.Strip(lines[i-1]); strings.Contains(edge, "\u256d\u2500 "+id) {
			return line, i
		}
	}
	t.Fatalf("tree row %s %q is not on screen:\n%s", id, title, ansi.Strip(m.View().Content))
	return "", 0
}

func TestFocusedCardUsesDoubleFrame(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 100, 30)
	edge := func(m Model, x int) rune {
		t.Helper()
		line := []rune(ansi.Strip(strings.Split(m.View().Content, "\n")[1]))
		if x >= len(line) {
			t.Fatalf("card edge is %d cells wide, want more than %d", len(line), x)
		}
		return line[x]
	}

	if got := edge(m, 0); got != '\u2554' {
		t.Fatalf("focused tree corner = %q, want a double frame", got)
	}
	if got := edge(m, m.treeWidth+1); got != '\u256d' {
		t.Fatalf("unfocused inspector corner = %q, want a rounded frame", got)
	}

	m, _ = send(t, m, specialKey(tea.KeyTab))
	if got := edge(m, 0); got != '\u256d' {
		t.Fatalf("unfocused tree corner = %q, want a rounded frame", got)
	}
	if got := edge(m, m.treeWidth+1); got != '\u2554' {
		t.Fatalf("focused inspector corner = %q, want a double frame", got)
	}
}

func TestSelectedRowCarriesTab(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, keyPress('j'))

	line, _ := treeRow(t, m, "TSK-2", "OAuth middleware")
	if got := []rune(ansi.Strip(line))[1]; got != '\u258c' {
		t.Fatalf("focused selection tab = %q, want the card marker", got)
	}
	if !hasSGR(line, "7") {
		t.Fatalf("focused selection is not reverse video: %q", line)
	}

	m, _ = send(t, m, specialKey(tea.KeyTab))
	line, _ = treeRow(t, m, "TSK-2", "OAuth middleware")
	if got := []rune(ansi.Strip(line))[1]; got != ' ' {
		t.Fatalf("unfocused selection tab = %q, want a plain padding cell", got)
	}
	if !strings.Contains(line, "\x1b[4mO") && !strings.Contains(line, "\x1b[4;4mO") {
		t.Fatalf("unfocused selection is not underlined: %q", line)
	}
	if strings.Contains(line, "\x1b[7mO") || strings.Contains(line, "\x1b[1;7mO") {
		t.Fatalf("unfocused selection is still reversed: %q", line)
	}
}

func TestFooterRenderedMatchesLayout(t *testing.T) {
	build := func(t *testing.T, width, height int, prepare func(t *testing.T, m Model) Model) Model {
		t.Helper()
		m, _ := sizedLoaded(t, baseOptions(), width, height)
		if prepare != nil {
			m = prepare(t, m)
		}
		return m
	}
	scopes := func(t *testing.T, m Model) Model {
		t.Helper()
		m = leader(t, m, 't', 'n')
		m, _ = send(t, m, specialKey(tea.KeyTab))
		m, _ = send(t, m, specialKey(tea.KeyTab))
		m, _ = send(t, m, specialKey(tea.KeySpace))
		return m
	}
	inspector := func(t *testing.T, m Model) Model {
		t.Helper()
		m, _ = send(t, m, specialKey(tea.KeyTab))
		return m
	}
	search := func(t *testing.T, m Model) Model {
		t.Helper()
		m, _ = send(t, m, keyPress('/'))
		return m
	}

	for _, c := range []struct {
		surface string
		build   func(t *testing.T, m Model) Model
		width   int
		height  int
	}{
		{"tree", nil, 80, 24},
		{"narrow inspector", inspector, 60, 24},
		{"form", prepareNewForm, 80, 24},
		{"scope sheet", scopes, 80, 24},
		{"drawer", prepareDecisions, 120, 30},
		{"search", search, 80, 24},
	} {
		m := build(t, c.width, c.height, c.build)
		line, _ := m.footerLayout()
		if got := ansi.Strip(m.footerRendered()); got != line {
			t.Fatalf("%s footer renders %q, layout says %q", c.surface, got, line)
		}
	}
}

// hasSGR reports whether an SGR sequence on the line carries param.
func hasSGR(line, param string) bool {
	for i := 0; i+1 < len(line); i++ {
		if line[i] != 0x1b || line[i+1] != '[' {
			continue
		}
		end := i + 2
		for end < len(line) && line[end] != 'm' {
			end++
		}
		if end >= len(line) {
			return false
		}
		for _, field := range strings.Split(line[i+2:end], ";") {
			if field == param {
				return true
			}
		}
		i = end
	}
	return false
}

func TestMonoCaretStaysVisible(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = leader(t, m, 't', 'n')
	m = typeText(t, m, "Draft task")

	for _, line := range strings.Split(m.View().Content, "\n") {
		if !strings.Contains(ansi.Strip(line), "Draft task") {
			continue
		}
		if !hasSGR(line, "7") {
			t.Fatalf("the focused field's caret is not reverse video in mono: %q", line)
		}
		return
	}
	t.Fatalf("the typed title is not on screen:\n%s", ansi.Strip(m.View().Content))
}

func TestHeaderChipsAreCellStable(t *testing.T) {
	header := func(options Options) string {
		m, _ := sizedLoaded(t, options, 120, 30)
		return strings.TrimRight(ansi.Strip(strings.SplitN(m.View().Content, "\n", 2)[0]), " ")
	}
	colorHeader := header(Options{Color: true, Now: fixedNow})
	monoHeader := header(baseOptions())

	// The mono header carries one extra trailing tag; drop it and compare the
	// right-aligned state block cell for cell.
	if !strings.HasSuffix(monoHeader, "mono") {
		t.Fatalf("mono header is missing its tag: %q", monoHeader)
	}
	monoHeader = strings.TrimRight(strings.TrimSuffix(monoHeader, "mono"), " ")

	const anchor = "updated 2m ago"
	colorState := colorHeader[strings.Index(colorHeader, anchor):]
	monoState := monoHeader[strings.Index(monoHeader, anchor):]
	if colorState != monoState {
		t.Fatalf("header state differs between modes:\ncolour %q\nmono   %q", colorState, monoState)
	}
}

func TestHeaderKeepsALongErrorAtNarrowWidths(t *testing.T) {
	loadErr := errors.New("db offline: disk I/O error while opening the ledger")
	loader := &fakeLoader{loadErr: loadErr}
	m := docketModel(New(context.Background(), Backend{Loader: loader}, baseOptions()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 14})
	m, _ = send(t, m, loadedMsg{err: loadErr})

	header := strings.SplitN(ansi.Strip(m.View().Content), "\n", 2)[0]
	if !strings.Contains(header, "! db offline") {
		t.Fatalf("header dropped the load error: %q", header)
	}
	if width := lipgloss.Width(header); width != 60 {
		t.Fatalf("header is %d cells wide, want 60: %q", width, header)
	}
}

func TestStatusPickerFitsTheFloor(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 60, 12)
	m, _ = send(t, m, keyPress('j'))
	m = leader(t, m, 't', 's')

	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "SUMMARY") {
		t.Fatalf("the status picker hides its summary field at 60x12:\n%s", frame)
	}

	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	if m.form.Choices()[m.form.Choice()] != task.StatusDone {
		t.Fatalf("choice = %v, want done", m.form.Choices()[m.form.Choice()])
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if !m.form.Confirming() {
		t.Fatal("the first enter did not arm the terminal transition")
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "press enter again to mark") {
		t.Fatalf("the confirmation warning is clipped at 60x12:\n%s", frame)
	}
}

func TestShortScopePickerKeepsItsStatus(t *testing.T) {
	tasks := make([]task.Task, 0, 12)
	for i := 1; i <= 12; i++ {
		tasks = append(tasks, task.Task{
			ID:         core.TaskID(i),
			ProjectID:  1,
			Title:      "Task",
			PathScopes: []string{fmt.Sprintf("area/%02d/**", i)},
			Status:     task.StatusUnassigned,
		})
	}
	loader := &fakeLoader{project: fixtureProject(), tasks: tasks}
	m := docketModel(New(context.Background(), Backend{Loader: loader}, baseOptions()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 18})
	m, _ = send(t, m, loadedMsg{project: fixtureProject(), tasks: tasks})
	m = leader(t, m, 't', 'n')
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))

	picker := ansi.Strip(strings.Join(m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight()), "\n"))
	if !strings.Contains(picker, "1/12") {
		t.Fatalf("the flat picker lost its position:\n%s", picker)
	}
}

func TestDrawerWithoutRecordsDrawsNoTab(t *testing.T) {
	loader := &fakeLoader{project: fixtureProject()}
	m := docketModel(New(context.Background(), Backend{Loader: loader, Catalog: loader}, baseOptions()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsg{project: fixtureProject()})
	m, cmd := leaderCmd(t, m, 'd')
	if cmd == nil {
		t.Fatal("the drawer did not load records")
	}
	m, _ = send(t, m, runCmd(t, cmd))

	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "No records yet.") {
		t.Fatalf("the empty drawer is missing its copy:\n%s", frame)
	}
	if strings.Contains(frame, "\u258c") {
		t.Fatalf("the empty drawer drew a selection tab:\n%s", frame)
	}
}

func TestNarrowDrawerFollowsFocus(t *testing.T) {
	m, _ := sizedLoaded(t, mouseOptions(), 60, 24)
	m, cmd := leaderCmd(t, m, 'd')
	if cmd == nil {
		t.Fatal("the drawer did not load records")
	}
	m, _ = send(t, m, runCmd(t, cmd))

	// The drawer owns the only card, so it is focused and carries the tab.
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "DECISIONS") || !strings.Contains(frame, "\u258cDEC-2") {
		t.Fatalf("the narrow drawer is not the focused card:\n%s", frame)
	}

	// Tab hands the single card back to the tree; the drawer stays open but is
	// no longer on screen, so no drawer hints or hidden rows are clickable.
	m, _ = send(t, m, specialKey(tea.KeyTab))
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "TASKS") || strings.Contains(frame, "DECISIONS") {
		t.Fatalf("Tab did not return the tree card:\n%s", frame)
	}
	if line, _ := m.footerLayout(); strings.Contains(line, "d adrs") {
		t.Fatalf("footer still advertises drawer keys: %q", line)
	}
	before := m.tree.SelectedID()
	if _, ok := m.treeRowAt(5, 8); !ok {
		t.Fatal("the visible tree rows are not clickable")
	}
	m, _ = send(t, m, click(5, 8))
	if m.tree.SelectedID() == before {
		t.Fatalf("clicking the visible tree did not move the selection")
	}
}
