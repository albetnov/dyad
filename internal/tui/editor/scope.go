package editor

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/tui/render"
)

// knownScopes is the searchable option set for the SCOPES field: every unique
// path scope already used by the project's tasks, decisions, and questions,
// plus the scopes currently selected. It never lists task rows.
func (m *Model) knownScopes() []string {
	seen := make(map[string]struct{}, len(m.tasks))
	add := func(scopes []string) {
		for _, scope := range scopes {
			if scope = strings.TrimSpace(scope); scope != "" {
				seen[scope] = struct{}{}
			}
		}
	}
	for _, t := range m.tasks {
		add(t.PathScopes)
	}
	for _, d := range m.catalog.Decisions {
		add(d.PathScopes)
	}
	for _, q := range m.catalog.Questions {
		add(q.PathScopes)
	}
	add(m.currentScopes())

	scopes := make([]string, 0, len(seen))
	for scope := range seen {
		scopes = append(scopes, scope)
	}
	slices.Sort(scopes)
	return scopes
}

func (m *Model) currentScopes() []string {
	if m.kind == KindStatus || len(m.fields) <= ScopesField {
		return nil
	}
	return splitScopes(m.fields[ScopesField].value)
}

// FilteredScopes matches the typed filter against the known scopes.
func (m *Model) FilteredScopes() []string {
	all := m.knownScopes()
	query := strings.ToLower(strings.TrimSpace(m.scopeQuery))
	if query == "" {
		return all
	}
	filtered := make([]string, 0, len(all))
	for _, scope := range all {
		if strings.Contains(strings.ToLower(scope), query) {
			filtered = append(filtered, scope)
		}
	}
	return filtered
}

// ScopeAddQuery returns the typed scope when it is new, so the picker can offer
// an explicit add row instead of silently turning free text into a selection.
func (m *Model) ScopeAddQuery() (string, bool) {
	query := strings.TrimSpace(m.scopeQuery)
	if query == "" {
		return "", false
	}
	for _, scope := range m.knownScopes() {
		if scope == query {
			return "", false
		}
	}
	return query, true
}

func (m *Model) scopeSelected(scope string) bool {
	return slices.Contains(m.currentScopes(), scope)
}

func (m *Model) scopeTotal() int {
	total := len(m.FilteredScopes())
	if _, ok := m.ScopeAddQuery(); ok {
		total++
	}
	return total
}

// openScopePicker opens the searchable scope dropdown and records that the
// picker wants the project's records when they are not loaded yet.
func (m *Model) openScopePicker(seed string) tea.Cmd {
	m.scopeOpen = true
	m.scopeQuery = strings.NewReplacer("\r", " ", "\n", " ").Replace(seed)
	m.scopeIndex = 0
	m.scopeOffset = 0
	m.needRecords()
	return nil
}

func (m *Model) closeScopePicker() {
	m.scopeOpen = false
	m.scopeQuery = ""
	m.scopeIndex = 0
	m.scopeOffset = 0
}

func (m *Model) scopeKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.Code {
	case tea.KeyEscape:
		m.closeScopePicker()
		return nil
	case tea.KeyEnter:
		m.chooseScope()
		return nil
	case tea.KeyUp:
		m.moveScope(-1)
		return nil
	case tea.KeyDown:
		m.moveScope(1)
		return nil
	case tea.KeyPgUp:
		m.moveScope(-m.pickerRows(m.height))
		return nil
	case tea.KeyPgDown:
		m.moveScope(m.pickerRows(m.height))
		return nil
	case tea.KeyBackspace:
		runes := []rune(m.scopeQuery)
		if len(runes) > 0 {
			m.scopeQuery = string(runes[:len(runes)-1])
			m.resetScopeFilter()
		}
		return nil
	case tea.KeySpace:
		m.appendScopeQuery(" ")
		return nil
	}
	if msg.Code == 'u' && msg.Mod.Contains(tea.ModCtrl) {
		m.scopeQuery = ""
		m.resetScopeFilter()
		return nil
	}
	if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		m.appendScopeQuery(msg.Text)
	}
	return nil
}

func (m *Model) appendScopeQuery(text string) {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	if text == "" {
		return
	}
	m.scopeQuery += text
	m.resetScopeFilter()
}

func (m *Model) resetScopeFilter() {
	m.scopeIndex = 0
	m.scopeOffset = 0
}

func (m *Model) moveScope(delta int) {
	total := m.scopeTotal()
	if total == 0 {
		m.scopeIndex = 0
		m.scopeOffset = 0
		return
	}
	m.scopeIndex = clamp(m.scopeIndex+delta, 0, total-1)
	m.ensureScopeVisible()
}

func (m *Model) chooseScope() {
	options := m.FilteredScopes()
	if m.scopeIndex >= 0 && m.scopeIndex < len(options) {
		m.toggleScope(options[m.scopeIndex])
		return
	}
	query, ok := m.ScopeAddQuery()
	if !ok {
		return
	}
	m.toggleScope(query)
	m.scopeQuery = ""
	m.scopeIndex = 0
	m.scopeOffset = 0
	if index := slices.Index(m.FilteredScopes(), query); index >= 0 {
		m.scopeIndex = index
	}
	m.ensureScopeVisible()
}

func (m *Model) toggleScope(scope string) {
	scope = strings.TrimSpace(scope)
	if scope == "" || m.kind == KindStatus || len(m.fields) <= ScopesField {
		return
	}
	field := &m.fields[ScopesField]
	scopes := splitScopes(field.value)
	if index := slices.Index(scopes, scope); index >= 0 {
		scopes = append(scopes[:index], scopes[index+1:]...)
	} else {
		scopes = append(scopes, scope)
	}
	field.value = formatScopes(scopes)
	field.cursor = len([]rune(field.value))
	m.ensureScopeVisible()
}

func (m *Model) ensureScopeVisible() {
	options := m.FilteredScopes()
	total := len(options)
	if _, ok := m.ScopeAddQuery(); ok {
		total++
	}
	rows := m.pickerRows(m.height)
	if m.scopeIndex < m.scopeOffset {
		m.scopeOffset = m.scopeIndex
	}
	if m.scopeIndex >= m.scopeOffset+rows {
		m.scopeOffset = m.scopeIndex - rows + 1
	}
	m.scopeOffset = clamp(m.scopeOffset, 0, max(0, total-rows))
}

// scopeLayout resolves the current filter, scroll offset, and row budget. The
// sheet spans the modal's content width; the defensive flat picker uses the
// full card.
func (m *Model) scopeLayout(width, height int, indent string) pickerLayout {
	options := m.FilteredScopes()
	_, hasAdd := m.ScopeAddQuery()
	total := len(options)
	if hasAdd {
		total++
	}
	rows := m.pickerRows(height)
	return pickerLayout{
		width:  width,
		indent: indent,
		rows:   rows,
		start:  clamp(m.scopeOffset, 0, max(0, total-rows)),
		total:  total,
		status: m.scopePickerStatus(total, rows),
	}
}

// scopePickerStatus reports the position, the catalog load, or its failure in
// the picker's right label.
func (m *Model) scopePickerStatus(total, rows int) string {
	switch {
	case m.catalog.Loading:
		return "loading"
	case m.catalog.Err != nil && !m.catalog.Loaded:
		return "! catalog"
	default:
		return pickerStatus(m.scopeIndex, total, rows)
	}
}

// ScopePickerLines renders the searchable scope picker as a nested sheet sized
// to the modal, or a flat inset when the card cannot hold a frame.
func (m *Model) ScopePickerLines(width, height int) []string {
	winWidth, indent := width, ""
	if height >= 4 {
		winWidth = max(1, width-4)
	} else {
		indent = "  "
	}
	win := m.scopeLayout(winWidth, height, indent)
	return m.pickerSheet(width, height, "SCOPES", m.scopeQuery, win, m.scopeIndex, m.scopeEntries(win))
}

// scopeEntries renders the visible option rows: known scopes with their check
// marks, the empty hint, and the typed-scope add row.
func (m *Model) scopeEntries(win pickerLayout) []string {
	total := win.total
	if total == 0 {
		return []string{win.indent + m.styles.Muted.Render("no known scopes; type to add one")}
	}

	options := m.FilteredScopes()
	addQuery, _ := m.ScopeAddQuery()
	end := min(total, win.start+win.rows)
	lines := make([]string, 0, win.rows)
	for i := win.start; i < end; i++ {
		text := win.indent + `add "` + addQuery + `"`
		if i < len(options) {
			mark := "[ ]"
			if m.scopeSelected(options[i]) {
				mark = "[x]"
			}
			text = win.indent + mark + " " + options[i]
		}
		base := lipgloss.NewStyle()
		if i == m.scopeIndex {
			base = m.styles.SelectedRow
		}
		lines = append(lines, render.Spans(win.width, base, render.Span{Text: text}))
	}
	return lines
}
