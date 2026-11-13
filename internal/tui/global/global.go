// Package global renders the cross-project Glance and owns its selection state.
package global

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/glance"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/render"
	"github.com/albetnov/dyad/internal/tui/theme"
)

var errUnavailable = errors.New("global project service is unavailable")

// Backend provides the cross-project snapshot and first-run registration.
type Backend interface {
	Portfolio(context.Context) ([]glance.ProjectSummary, error)
	Register(context.Context, project.RegisterInput) (project.Project, error)
}

// Funcs adapts feature services to Backend without coupling this component to
// the application or SQLite adapters.
type Funcs struct {
	ListProjects func(context.Context) ([]project.Project, error)
	ListTasks    func(context.Context, core.ProjectID) ([]task.Task, error)
	RegisterPath func(context.Context, project.RegisterInput) (project.Project, error)
}

// Portfolio loads all project summaries in stable project order.
func (f Funcs) Portfolio(ctx context.Context) ([]glance.ProjectSummary, error) {
	if f.ListProjects == nil || f.ListTasks == nil {
		return nil, errUnavailable
	}
	projects, err := f.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	byProject := make(map[core.ProjectID][]task.Task, len(projects))
	for _, item := range projects {
		items, err := f.ListTasks(ctx, item.ID)
		if err != nil {
			return nil, fmt.Errorf("list tasks for project %s: %w", item.ID, err)
		}
		byProject[item.ID] = items
	}
	return glance.Portfolio(projects, byProject), nil
}

// Register registers a current or explicitly supplied directory.
func (f Funcs) Register(ctx context.Context, input project.RegisterInput) (project.Project, error) {
	if f.RegisterPath == nil {
		return project.Project{}, errUnavailable
	}
	return f.RegisterPath(ctx, input)
}

// Options configures the global cover's terminal presentation.
type Options struct {
	Color bool
	Mouse bool
}

type loadedMsg struct {
	items []glance.ProjectSummary
	err   error
}

type registeredMsg struct {
	project project.Project
	err     error
}

type model struct {
	ctx      context.Context
	backend  Backend
	styles   theme.Styles
	color    bool
	mouse    bool
	width    int
	height   int
	items    []glance.ProjectSummary
	selected int
	loading  bool
	loadErr  error
	register bool
	path     string
	regErr   error
}

// Run opens the Global Cover and returns the selected project when the user
// chooses to open its existing Glance. Quitting without a choice returns a
// zero project ID.
func Run(ctx context.Context, backend Backend, out io.Writer, options Options) (core.ProjectID, error) {
	if backend == nil {
		return 0, errUnavailable
	}
	m := model{
		ctx: ctx, backend: backend, styles: theme.New(options.Color, false),
		color: options.Color, mouse: options.Mouse, loading: true,
	}
	program := tea.NewProgram(m, tea.WithContext(ctx), tea.WithOutput(out))
	result, err := program.Run()
	if err != nil {
		return 0, err
	}
	finished, ok := result.(model)
	if !ok || finished.selected < 0 || finished.selected >= len(finished.items) {
		return 0, nil
	}
	return finished.items[finished.selected].Project.ID, nil
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.loadCmd(), tea.RequestBackgroundColor)
}

func (m model) loadCmd() tea.Cmd {
	return func() tea.Msg {
		items, err := m.backend.Portfolio(m.ctx)
		return loadedMsg{items: items, err: err}
	}
}

func (m model) registerCmd(path string) tea.Cmd {
	return func() tea.Msg {
		item, err := m.backend.Register(m.ctx, project.RegisterInput{Path: path})
		return registeredMsg{project: item, err: err}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.BackgroundColorMsg:
		m.styles = theme.New(m.color, !msg.IsDark())
		return m, nil
	case loadedMsg:
		m.loading, m.loadErr = false, msg.err
		if msg.err == nil {
			m.items = msg.items
			m.selected = max(0, min(m.selected, len(m.items)-1))
		}
		return m, nil
	case registeredMsg:
		if msg.err != nil {
			m.regErr = msg.err
			return m, nil
		}
		m.register, m.path, m.regErr = false, "", nil
		m.loading = true
		return m, m.loadCmd()
	case tea.PasteMsg:
		if m.register {
			m.path += msg.Content
		}
		return m, nil
	case tea.MouseClickMsg:
		if !m.mouse || msg.Button != tea.MouseLeft || m.loading || len(m.items) == 0 {
			return m, nil
		}
		start := 8
		if m.width < 100 {
			start = 5
		}
		index := msg.Y - start
		if m.width >= 100 {
			index /= 2
			deckHeight := max(3, m.height-7)
			visible := max(1, (deckHeight-2)/2)
			index += max(0, min(m.selected-visible/2, len(m.items)-visible))
		} else {
			visible := max(1, m.height-9)
			index += max(0, min(m.selected-visible/2, len(m.items)-visible))
		}
		if index >= 0 && index < len(m.items) {
			m.selected = index
		}
		return m, nil
	case tea.KeyPressMsg:
		if msg.Code == 'c' && msg.Mod.Contains(tea.ModCtrl) || msg.Code == 'q' && !m.register {
			return m, tea.Quit
		}
		if m.register {
			switch msg.Code {
			case tea.KeyEscape:
				m.register, m.path, m.regErr = false, "", nil
			case tea.KeyBackspace:
				if len(m.path) > 0 {
					m.path = m.path[:len(m.path)-1]
				}
			case tea.KeyEnter:
				path := strings.TrimSpace(m.path)
				if path != "" {
					m.regErr = nil
					return m, m.registerCmd(path)
				}
			default:
				if msg.Text != "" {
					m.path += msg.Text
				}
			}
			return m, nil
		}
		switch msg.Code {
		case tea.KeyUp, 'k':
			m.selected = max(0, m.selected-1)
		case tea.KeyDown, 'j':
			m.selected = min(max(0, len(m.items)-1), m.selected+1)
		case tea.KeyEnter:
			if len(m.items) > 0 {
				return m, tea.Quit
			}
		case 'r':
			m.loading = true
			return m, m.loadCmd()
		case 'c':
			m.regErr = nil
			return m, m.registerCmd("")
		case 'p':
			m.register, m.path, m.regErr = true, "", nil
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	view := tea.View{Content: m.render(), AltScreen: true, WindowTitle: "dyad · Global Glance"}
	if m.mouse {
		view.MouseMode = tea.MouseModeCellMotion
	}
	return view
}

func (m model) render() string {
	if m.width <= 0 || m.height <= 0 {
		return "Loading Global Glance…"
	}
	if m.width < 60 || m.height < 12 {
		return render.Frame([]string{"Global Glance needs 60×12", "Resize the terminal or press q to quit"}, m.width, m.height)
	}
	lines := []string{m.styles.Header.Width(m.width).Render(" DYAD  /  GLOBAL GLANCE")}
	if m.loading {
		lines = append(lines, "", m.styles.Muted.Render("Loading registered projects…"))
		return render.Frame(lines, m.width, m.height)
	}
	if m.loadErr != nil {
		lines = append(lines, "", m.styles.Held.Render("Could not load projects: "+m.loadErr.Error()), "", "r  retry     q  quit")
		return render.Frame(lines, m.width, m.height)
	}
	if len(m.items) == 0 {
		lines = append(lines, "", m.styles.FocusTitle.Render("No projects registered"), "Register this directory with c, or browse to a project path with p.")
		if m.register {
			lines = append(lines, "", "Project path: "+m.path+"▏", "enter  register     esc  cancel")
		}
		if m.regErr != nil {
			lines = append(lines, m.styles.Held.Render("Registration failed: "+m.regErr.Error()))
		}
		if m.register {
			lines = append(lines, "Project path: "+m.path+"▏", "enter register   esc cancel")
		}
		lines = append(lines, "", "c  register current directory     p  register another path     q  quit")
		return render.Frame(lines, m.width, m.height)
	}

	aggregate := glance.AddBands(m.items)
	lines = append(lines, "", m.styles.FocusTitle.Render("Choose where to work next"))
	if m.width < 100 {
		lines = append(lines, fmt.Sprintf("%d PROJECTS   OPEN %d   ACTIVE %d   HELD %d   DONE %d", len(m.items), aggregate.Open, aggregate.Active, aggregate.Held, aggregate.Done), "")
		visible := max(1, m.height-9)
		start := max(0, min(m.selected-visible/2, len(m.items)-visible))
		end := min(len(m.items), start+visible)
		for i := start; i < end; i++ {
			item := m.items[i]
			marker, style := "  ", m.styles.Ink
			if i == m.selected {
				marker, style = "> ", m.styles.FocusTitle
			}
			line := fmt.Sprintf("%s%s  O:%d A:%d H:%d D:%d", marker, item.Project.Name, item.Band.Open, item.Band.Active, item.Band.Held, item.Band.Done)
			lines = append(lines, style.Render(ansi.Truncate(line, m.width-2, "…")))
		}
		if selected, ok := m.selectedSummary(); ok {
			lines = append(lines, m.styles.FocusTitle.Render(ansi.Truncate(selected.Project.Name, m.width-2, "…")),
				m.styles.Muted.Render(ansi.Truncate(selected.Project.RootPath, m.width-2, "…")),
				m.styles.Ink.Render("enter  open project Glance"))
		}
		lines = append(lines, "↑/↓ select   enter open   r refresh   q quit")
		return render.Frame(lines, m.width, m.height)
	}
	aggregateCard := render.CardLines(m.styles, render.CardSpec{
		Title: "ALL PROJECTS · CURRENT STATE", Width: m.width, Height: 3, Marker: -1,
	}, []string{fmt.Sprintf("%d PROJECTS   OPEN %d   ACTIVE %d   HELD %d   DONE %d", len(m.items), aggregate.Open, aggregate.Active, aggregate.Held, aggregate.Done)})
	lines = append(lines, aggregateCard...)
	lines = append(lines, "")
	deckHeight := max(3, m.height-len(lines)-1)
	leftWidth := m.width * 3 / 5
	rightWidth := m.width - leftWidth
	visible := max(1, (deckHeight-2)/2)
	start := max(0, min(m.selected-visible/2, len(m.items)-visible))
	end := min(len(m.items), start+visible)
	roster := make([]string, 0, (end-start)*2)
	for i := start; i < end; i++ {
		item := m.items[i]
		marker, style := "  ", m.styles.Ink
		if i == m.selected {
			marker, style = "> ", m.styles.FocusTitle
		}
		line := fmt.Sprintf("%s%-24s O %3d  A %3d  H %3d  D %3d", marker, ansi.Truncate(item.Project.Name, 24, "…"), item.Band.Open, item.Band.Active, item.Band.Held, item.Band.Done)
		roster = append(roster, style.Render(line))
		roster = append(roster, m.styles.Muted.Render(ansi.Truncate("  "+item.Project.Description, leftWidth-8, "…")))
	}
	detail := []string{}
	if m.register {
		detail = append(detail, m.styles.FocusTitle.Render("REGISTER PROJECT"), "", "Path", m.path+"▏", "", "enter register   esc cancel")
		if m.regErr != nil {
			detail = append(detail, "", m.styles.Held.Render(ansi.Truncate(m.regErr.Error(), rightWidth-6, "…")))
		}
	} else if selected, ok := m.selectedSummary(); ok {
		detail = append(detail, m.styles.FocusTitle.Render(ansi.Truncate(selected.Project.Name, rightWidth-6, "…")), "",
			m.styles.Muted.Render("ROOT"), ansi.Truncate(selected.Project.RootPath, rightWidth-6, "…"), "",
			m.styles.Muted.Render("OPEN     ACTIVE     HELD     DONE"),
			fmt.Sprintf("%-8d %-10d %-8d %d", selected.Band.Open, selected.Band.Active, selected.Band.Held, selected.Band.Done), "")
		detail = append(detail, render.Wrap(selected.Project.Description, rightWidth-6)...)
		detail = append(detail, "", m.styles.Accent.Render("enter  open project Glance"))
	}
	leftCard := render.CardLines(m.styles, render.CardSpec{
		Title: "PROJECTS", Right: fmt.Sprintf("%d", len(m.items)), Focused: true,
		Width: leftWidth, Height: deckHeight, Marker: (m.selected - start) * 2,
	}, roster)
	rightCard := render.CardLines(m.styles, render.CardSpec{
		Title: "PROJECT DETAIL", Width: rightWidth, Height: deckHeight, Marker: -1,
	}, detail)
	for i := range min(len(leftCard), len(rightCard)) {
		lines = append(lines, leftCard[i]+rightCard[i])
	}
	if m.regErr != nil {
		lines = append(lines, m.styles.Held.Render("Registration failed: "+m.regErr.Error()))
	}
	lines = append(lines, m.styles.Muted.Render("↑/↓ or j/k select   enter open Glance   c register current   p register path   r refresh   q quit"))
	return render.Frame(lines, m.width, m.height)
}

func (m model) selectedSummary() (glance.ProjectSummary, bool) {
	if m.selected < 0 || m.selected >= len(m.items) {
		return glance.ProjectSummary{}, false
	}
	return m.items[m.selected], true
}
