package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/document"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// The Docket Desk state language, expanded into native material: amber for
// focus and attention, teal for work in motion, coral for held and error —
// always paired with the word, following the system theme.
var (
	amber = s.LightDark(s.Hex("#af5f00"), s.Hex("#ffaf00"))
	teal  = s.LightDark(s.Hex("#008787"), s.Hex("#00d7af"))
	coral = s.LightDark(s.Hex("#af0000"), s.Hex("#ff5f5f"))
	slate = s.Hex("#262626")
	// mutedText is Palette.TextMuted raised for sub-14px text so captions,
	// counts, and health lines clear the small-text contrast floor on the
	// window surface in both appearances.
	mutedText = s.LightDark(s.Hex("#585858"), s.Hex("#bcbcbc"))
)

var (
	pageStyle    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	headStyle    = s.Of(s.Background(slate), s.PaddingX(18), s.PaddingY(11), s.Gap(12), s.Align(s.Center))
	railStyle    = s.Of(s.Width(232), s.Height(s.Fill), s.Background(s.Palette.Surface), s.Padding(14), s.Gap(4))
	rowBase      = s.Of(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.PaddingX(14), s.PaddingY(12), s.Gap(16), s.Align(s.Center))
	titleSt      = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	whySt        = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	monoSt       = s.Of(s.Font("monospace"), s.FontSize(12))
	footStyle    = s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.PaddingX(16), s.PaddingY(9), s.Gap(18), s.Align(s.Center))
	primaryStyle = s.Of(s.Background(amber), s.TextColor(s.Hex("#1c1c1c")))
)

func toneColor(tone int) s.Color {
	switch tone {
	case toneAmber:
		return amber
	case toneTeal:
		return teal
	case toneCoral:
		return coral
	default:
		return s.Palette.TextMuted
	}
}

// view builds the whole window once; signals drive every change after.
func (m *model) view() {
	m.uiCtx = ui.Current()
	applyThemes(m.uiCtx)
	ui.Shortcut(0, ui.KeyJ, func() { m.moveSelection(1) })
	ui.Shortcut(0, ui.KeyK, func() { m.moveSelection(-1) })
	ui.Shortcut(0, ui.KeyDown, func() { m.moveSelection(1) })
	ui.Shortcut(0, ui.KeyUp, func() { m.moveSelection(-1) })
	ui.Shortcut(0, ui.KeyEnter, func() { m.openSelected() })
	ui.Shortcut(0, ui.KeySlash, func() {
		if m.detailKey.Peek() == "" {
			m.tab.Set(viewSearch)
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if m.pending.Peek().kind != "" {
			m.pending.Set(pendingOp{})
			return
		}
		m.detailKey.Set("")
	})
	ui.Shortcut(ui.Cmd, ui.KeyO, func() { m.browse() })
	ui.Shortcut(ui.Ctrl, ui.KeyO, func() { m.browse() })
	ui.Shortcut(ui.Cmd, ui.KeyR, func() { m.reload() })
	ui.Shortcut(ui.Ctrl, ui.KeyR, func() { m.reload() })

	ui.Column().Style(pageStyle).Children(func() {
		m.header()
		m.pendingBanner()
		m.messageLine()
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Start)).Children(func() {
			m.rail()
			ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
				ui.Show(func() bool { return m.loadErr.Get() != "" }, func() { m.errorView() })
				ui.Show(func() bool { return m.loadErr.Get() == "" && m.detailKey.Get() != "" }, func() { m.detailView() })
				ui.Show(func() bool {
					return m.loadErr.Get() == "" && m.detailKey.Get() == "" && m.tab.Get() == viewSearch
				}, func() { m.searchView() })
				ui.Show(func() bool {
					return m.loadErr.Get() == "" && m.detailKey.Get() == "" && m.tab.Get() != viewSearch
				}, func() { m.streamView() })
			})
		})
		m.footer()
	})

	m.startSessionHeartbeat()
	m.reload()
}

func (m *model) header() {
	ui.Row().Style(headStyle).Children(func() {
		ui.Text("DYAD").Style(s.FontWeight(s.Bold), s.FontSize(16), s.TextColor(s.Hex("#f5f5f5")))
		ui.Text(func() string { return displayPath(m.path.Get()) }).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Hex("#a8a8a8")), s.Width(230))
		ui.Show(func() bool { return m.loading.Get() }, func() { ui.Spinner() })
		ui.Box().Style(s.Width(s.Fill))
		ui.PrimaryButton("Browse…").Style(primaryStyle).OnClick(func() { m.browse() })
		ui.Button("Rescan").OnClick(func() { m.reload() })
	})
}

func (m *model) pendingBanner() {
	ui.Show(func() bool { return m.pending.Get().kind != "" }, func() {
		ui.Column().Style(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Warning), s.PaddingX(18), s.PaddingY(10), s.Gap(6)).Children(func() {
			ui.Text(func() string { return m.pending.Get().title }).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
			ui.Text(func() string { return m.pending.Get().body }).Style(whySt)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton("Confirm").Style(primaryStyle).OnClick(func() { m.confirmPending() })
				ui.Button("Cancel").OnClick(func() { m.pending.Set(pendingOp{}) })
			})
		})
	})
}

func (m *model) messageLine() {
	ui.Show(func() bool { return m.message.Get() != "" }, func() {
		ui.Text(m.message).Style(s.PaddingX(18), s.PaddingY(6), s.TextColor(s.Palette.TextMuted), s.FontSize(13))
	})
}

type railDef struct {
	caption string
	label   string
	view    int
	count   func(viewCounts) int
	hot     func(viewCounts) bool
}

func railDefs() []railDef {
	return []railDef{
		{caption: "INBOX"},
		{label: "Needs attention", view: viewInbox, count: func(c viewCounts) int { return c.Inbox }, hot: func(c viewCounts) bool { return c.Inbox > 0 }},
		{label: "Ready", view: viewReady, count: func(c viewCounts) int { return c.Ready }},
		{label: "In flight", view: viewFlight, count: func(c viewCounts) int { return c.Flight }},
		{label: "Blocked", view: viewBlocked, count: func(c viewCounts) int { return c.Blocked }, hot: func(c viewCounts) bool { return c.Blocked > 0 }},
		{caption: "RECORDS"},
		{label: "All tasks", view: viewAll, count: func(c viewCounts) int { return c.Tasks }},
		{label: "Decisions", view: viewDecisions, count: func(c viewCounts) int { return c.Decisions }},
		{label: "Questions", view: viewQuestions, count: func(c viewCounts) int { return c.Questions }, hot: func(c viewCounts) bool { return c.Questions > 0 }},
		{label: "Releases", view: viewReleases, count: func(c viewCounts) int { return c.Releases }},
		{caption: "SYSTEM"},
		{label: "Diagnostics", view: viewDiagnostics, count: func(c viewCounts) int { return c.Diagnostics }, hot: func(c viewCounts) bool { return c.Diagnostics > 0 }},
		{label: "Search", view: viewSearch},
	}
}

func (m *model) rail() {
	ui.Column().Style(railStyle).Children(func() {
		for _, def := range railDefs() {
			if def.caption != "" {
				ui.Text(def.caption).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(mutedText), s.PaddingTop(12))
				continue
			}
			def := def
			view := def.view
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button(def.label).Style(s.Grow(1), s.Dynamic(func() s.Attr {
					if m.loadErr.Get() == "" && m.tab.Get() == view {
						return s.Of(s.Background(slate), s.TextColor(amber))
					}
					return s.Of(s.Background(s.Palette.Surface))
				})).OnClick(func() {
					m.tab.Set(view)
					m.detailKey.Set("")
					m.selectFirst()
				})
				if def.count != nil {
					ui.Text(func() string {
						n := def.count(deriveCounts(m.data.Get(), m))
						return fmt.Sprintf("%d", n)
					}).Style(monoSt, s.Dynamic(func() s.Attr {
						if def.hot != nil && def.hot(deriveCounts(m.data.Get(), m)) {
							return s.Of(s.TextColor(coral), s.FontWeight(s.Bold))
						}
						return s.Of(s.TextColor(mutedText))
					}))
				}
			})
		}
	})
}

func viewTitle(view int) string {
	switch view {
	case viewReady:
		return "Ready"
	case viewFlight:
		return "In flight"
	case viewBlocked:
		return "Blocked"
	case viewAll:
		return "All tasks"
	case viewDecisions:
		return "Decisions"
	case viewQuestions:
		return "Questions"
	case viewReleases:
		return "Releases"
	case viewDiagnostics:
		return "Diagnostics"
	default:
		return "Inbox"
	}
}

func viewSubtitle(view int) string {
	switch view {
	case viewReady:
		return "Claimable now · dependencies met"
	case viewFlight:
		return "Leased work · self-reported owners"
	case viewBlocked:
		return "Blocked and stale claims"
	case viewAll:
		return "The whole docket, tree order"
	case viewDecisions:
		return "Accepted and proposed decisions"
	case viewQuestions:
		return "Open questions, critical first"
	case viewReleases:
		return "Planned releases before cut ones"
	case viewDiagnostics:
		return "Validation and index diagnostics"
	default:
		return "Everything needing a decision, oldest evidence first"
	}
}

func emptyText(view int) string {
	switch view {
	case viewReady:
		return "No ready tasks. Nothing is claimable right now."
	case viewFlight:
		return "Nothing in flight. No active claims in this workspace."
	case viewBlocked:
		return "Nothing blocked. No stale claims either."
	case viewAll:
		return "No tasks in this workspace yet."
	case viewDecisions:
		return "No decisions recorded yet."
	case viewQuestions:
		return "No open questions. Good quiet."
	case viewReleases:
		return "No release records yet."
	case viewDiagnostics:
		return "No diagnostics. The workspace validates clean."
	default:
		return "All clear — nothing needs a decision."
	}
}

func (m *model) streamView() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(24), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(14)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
				ui.Text(func() string { return viewTitle(m.tab.Get()) }).Style(s.FontSize(24), s.FontWeight(s.Bold))
				ui.Text(func() string { return viewSubtitle(m.tab.Get()) }).Style(whySt)
			})
			ui.Show(func() bool { return m.tab.Get() == viewQuestions }, func() {
				ui.Button(func() string {
					if m.showAllQ.Get() {
						return "Open only"
					}
					return "Show resolved too"
				}).OnClick(func() { m.showAllQ.Set(!m.showAllQ.Peek()) })
			})
		})
		ui.Show(func() bool {
			return !m.loading.Get() && len(m.itemsMemo.Get()) == 0
		}, func() {
			ui.Text(func() string { return emptyText(m.tab.Get()) }).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.PaddingTop(36))
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.For(m.itemsMemo, func(item rowItem) string { return item.Key }, func(item rowItem) {
				m.rowView(item)
			})
		})
	})
}

func (m *model) rowView(item rowItem) {
	key := item.Key
	color := toneColor(item.Tone)
	ui.Row().Style(rowBase, s.Dynamic(func() s.Attr {
		if m.selected.Get() == key {
			return s.Of(s.BorderWidth(2), s.BorderColor(amber))
		}
		return s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	})).Children(func() {
		ui.Box().Style(s.Width(118), s.Align(s.Center)).Children(func() {
			ui.Text(item.Stamp).Style(s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(color), s.BorderWidth(1), s.BorderColor(color), s.Radius(3), s.PaddingX(8), s.PaddingY(3))
		})
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(item.Title).Style(titleSt).OnClick(func() {
				m.selected.Set(key)
				m.openKey(key)
			})
			ui.Text(item.Why).Style(whySt)
		})
		if item.Primary != "" {
			action, taskID, label := item.Primary, item.ID, item.PrimaryLabel
			ui.PrimaryButton(label).Style(primaryStyle).OnClick(func() { m.requestTaskAction(action, taskID) })
			ui.Button("Open").OnClick(func() {
				m.selected.Set(key)
				m.openKey(key)
			})
		} else if item.PrimaryLabel != "" {
			label := item.PrimaryLabel
			ui.Button(label).OnClick(func() {
				m.selected.Set(key)
				m.openKey(key)
			})
		} else {
			ui.Button("Open").OnClick(func() {
				m.selected.Set(key)
				m.openKey(key)
			})
		}
	})
}

func (m *model) searchView() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(24), s.Gap(14)).Children(func() {
		ui.Text("Search").Style(s.FontSize(24), s.FontWeight(s.Bold))
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.TextInput(m.searchQuery).Placeholder("Search tasks, decisions, questions…").OnSubmit(func() { m.submitSearch() }).Style(s.Width(420)).FocusRingColor(amber)
			ui.PrimaryButton("Search workspace").Style(primaryStyle).OnClick(func() { m.submitSearch() })
		})
		ui.Show(func() bool { return m.searchErr.Get() != "" }, func() {
			ui.Text(m.searchErr).Style(s.TextColor(coral))
		})
		ui.Show(func() bool {
			return m.searchSubmit.Get() != "" && m.searchErr.Get() == "" && !m.busy.Get() && len(m.resultsMemo.Get()) == 0
		}, func() {
			ui.Text(func() string { return "No results for “" + m.searchSubmit.Get() + "”." }).Style(whySt)
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.For(m.resultsMemo, func(item rowItem) string { return item.Key }, func(item rowItem) {
				m.rowView(item)
			})
		})
	})
}

func (m *model) errorView() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(40), s.Gap(14), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text("No workspace loaded").Style(s.FontSize(24), s.FontWeight(s.Bold))
		ui.Text(m.loadErr).Style(whySt, s.Width(560))
		ui.Text("Browse for a repository with the Browse button in the header, or initialize a Dyad workspace at the current path.").Style(whySt)
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.PrimaryButton("Initialize workspace").Style(primaryStyle).OnClick(func() { m.initWorkspace() })
			ui.Button("Rescan").OnClick(func() { m.reload() })
		})
	})
}

func (m *model) detailView() {
	ui.Dynamic(func() {
		key := m.detailKey.Get()
		if key == "" {
			return
		}
		kind, id, _ := strings.Cut(key, ":")
		ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(s.PaddingX(18), s.PaddingY(10), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Button("Back to inbox").OnClick(func() { m.detailKey.Set("") })
				ui.Text(strings.ToUpper(kind)).Style(monoSt, s.TextColor(s.Palette.TextMuted))
				ui.Text(id).Style(monoSt, s.TextColor(s.Palette.TextMuted))
			})
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.PaddingX(30), s.PaddingY(8), s.Gap(12), s.Width(880)).Children(func() {
					m.detailBody(kind, id)
				})
			})
		})
	})
}

func (m *model) detailBody(kind, id string) {
	if kind == "task" {
		task, ok := m.findTask(id)
		if !ok {
			ui.Text("This task is no longer in the workspace snapshot.").Style(whySt)
			return
		}
		doc := task.Document
		ui.Text(docTitle(doc)).Style(s.FontSize(26), s.FontWeight(s.Bold))
		stamp := stampForTask(task, m.now(), m.data.Peek().CoordinatorErr != nil)
		ui.Text(stamp.Stamp+" · "+stamp.Why).Style(s.FontSize(14), s.TextColor(toneColor(stamp.Tone)))
		ui.Text("Status " + words(task.Status) + " · " + doc.Path).Style(monoSt2())
		if task.Lease != nil {
			ui.Text(fmt.Sprintf("Lease %s · self-reported · claimed %s · heartbeat %s · expires %s",
				shortID(task.Lease.LeaseID), task.Lease.AcquiredAt.Format("15:04"), task.Lease.Heartbeat.Format("15:04"), task.Lease.ExpiresAt.Format("15:04"))).Style(monoSt2())
		}
		for _, reason := range task.Reasons {
			ui.Text(reason).Style(whySt)
		}
		if task.ParentID != "" {
			ui.Text("Parent " + shortID(task.ParentID)).Style(monoSt2())
		}
		m.taskActions(task)
		ui.Divider()
		markdown.View(string(doc.Body), &m.mdOptions)
		return
	}

	doc, ok := m.findDoc(kind, id)
	if !ok {
		ui.Text("This record is no longer in the workspace snapshot.").Style(whySt)
		return
	}
	ui.Text(docTitle(doc)).Style(s.FontSize(26), s.FontWeight(s.Bold))
	ui.Text(doc.Path).Style(monoSt2())
	if kind == "release" {
		m.releaseFacts(doc)
	}
	for _, line := range factLines(doc, map[string]bool{"title": true}) {
		ui.Text(line).Style(monoSt2())
	}
	ui.Divider()
	markdown.View(string(doc.Body), &m.mdOptions)
}

func monoSt2() s.Attr {
	return s.Of(s.Font("monospace"), s.FontSize(12), s.TextColor(mutedText))
}

func (m *model) taskActions(task app.Task) {
	data := m.data.Peek()
	if data.CoordinatorErr != nil {
		ui.Text("Coordinator unavailable: " + data.CoordinatorErr.Message).Style(s.TextColor(coral))
		ui.Text(data.CoordinatorErr.Remediation).Style(whySt)
		return
	}
	actions := app.AvailableActions(task)
	if len(actions) == 0 {
		ui.Text("No guarded action is available for this task state.").Style(whySt)
		return
	}
	ui.Row().Style(s.Gap(8)).Children(func() {
		for i, action := range actions {
			action := action
			label := app.ActionLabel(action)
			taskID := task.Document.ID
			if i == 0 {
				ui.PrimaryButton(label).Style(primaryStyle).OnClick(func() { m.requestTaskAction(action, taskID) })
			} else {
				ui.Button(label).OnClick(func() { m.requestTaskAction(action, taskID) })
			}
		}
	})
}

func (m *model) releaseFacts(doc document.Document) {
	data := m.data.Peek()
	tasks := app.Tasks(data, nil)
	byID := make(map[string]app.Task, len(tasks))
	for _, task := range tasks {
		byID[task.Document.ID] = task
	}
	if fieldString(doc.Fields, "status", "planned") == "cut" {
		ui.Text("Cut release — facts as recorded in the case file.").Style(whySt)
		return
	}
	for _, taskID := range stringValues(doc.Fields["task_ids"]) {
		if task, ok := byID[taskID]; ok && task.Status != "done" && task.Status != "cancelled" {
			ui.Text("BLOCKED by task " + docTitle(task.Document) + " (" + words(task.Status) + ")").Style(s.TextColor(coral))
		}
	}
	linked := make(map[string]bool)
	for _, qid := range stringValues(doc.Fields["question_ids"]) {
		linked[qid] = true
	}
	for _, q := range data.Snapshot.Documents {
		if q.Kind == document.KindQuestion && linked[q.ID] && fieldString(q.Fields, "status", "") == "open" && fieldString(q.Fields, "priority", "") == "critical" {
			ui.Text("BLOCKED by critical question: " + fieldString(q.Fields, "question", q.ID)).Style(s.TextColor(coral))
		}
	}
}

func (m *model) footer() {
	ui.Row().Style(footStyle).Children(func() {
		ui.Text(func() string {
			data := m.data.Get()
			if data.IndexErr != "" {
				return "INDEX ERROR"
			}
			if data.Index == nil {
				return "INDEX UNAVAILABLE"
			}
			if data.Index.Stale {
				return fmt.Sprintf("INDEX STALE · GEN %d", data.Index.Generation)
			}
			return fmt.Sprintf("INDEX FRESH · GEN %d", data.Index.Generation)
		}).Style(monoSt, s.Width(170))
		ui.Text(func() string {
			data := m.data.Get()
			if data.CoordinatorErr != nil {
				return "COORDINATOR UNAVAILABLE"
			}
			if data.Readiness != nil {
				return "COORDINATOR HEALTHY"
			}
			return "COORDINATOR UNAVAILABLE"
		}).Style(monoSt, s.Width(235))
		ui.Text(func() string {
			return fmt.Sprintf("%d DIAGNOSTICS", len(diagnosticsOf(m.data.Get())))
		}).Style(monoSt, s.Width(130))
		ui.Box().Style(s.Width(s.Fill))
		ui.Show(func() bool {
			err := m.data.Get().CoordinatorErr
			return err != nil && (err.Code == "coordination_unavailable" || err.Code == "acknowledgement_required")
		}, func() {
			ui.Button("Initialize coordinator").OnClick(func() {
				m.pending.Set(pendingOp{
					kind:  "bootstrap",
					title: "Initialize coordinator?",
					body:  "Confirm that no prior Dyad worker remains in this repository. This creates new local coordination state; claims are self-reported, not authentication.",
				})
			})
		})
		ui.Show(func() bool { return m.data.Get().CoordinatorErr != nil }, func() {
			ui.Button("Recover coordinator").OnClick(func() {
				m.pending.Set(pendingOp{
					kind:  "recover",
					title: "Recover coordinator?",
					body:  "Confirm that no prior Dyad worker remains. Recovery may require clearing unverified local claims.",
				})
			})
		})
	})
}

// applyThemes gives the window Dyad's amber accent family over the
// platform light/dark themes, so primary buttons, focus rings, and
// selections never fall back to the system accent outside the palette.
func applyThemes(c *ui.Context) {
	light := ui.LightTheme().WithAccent(s.Hex("#af5f00"))
	light.Focus = s.Hex("#af5f00")
	light.Selection = s.RGBA(175, 95, 0, 0.28)
	dark := ui.DarkTheme().WithAccent(s.Hex("#ffaf00"))
	dark.Focus = s.Hex("#ffaf00")
	dark.Selection = s.RGBA(255, 175, 0, 0.32)
	c.SetThemes(light, dark)
}

// displayPath keeps the header path legible: "." becomes the directory
// name, long paths keep their last two segments.
func displayPath(path string) string {
	if path == "." || path == "" {
		if wd, err := os.Getwd(); err == nil {
			return filepath.Base(wd)
		}
		return path
	}
	parts := strings.Split(filepath.Clean(path), string(filepath.Separator))
	if len(parts) > 2 {
		return "…/" + strings.Join(parts[len(parts)-2:], "/")
	}
	return path
}
