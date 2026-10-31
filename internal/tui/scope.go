package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// knownScopes is the searchable option set for the SCOPES field: every unique
// path scope already used by the project's tasks, decisions, and questions,
// plus the scopes currently selected. It never lists task rows.
func (m Model) knownScopes() []string {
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
	for _, d := range m.decisions {
		add(d.PathScopes)
	}
	for _, q := range m.questions {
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

func (m Model) currentScopes() []string {
	if m.form.kind == formStatus || len(m.form.fields) <= fieldScopes {
		return nil
	}
	return splitScopes(m.form.fields[fieldScopes].value)
}

func (m Model) filteredScopes() []string {
	all := m.knownScopes()
	query := strings.ToLower(strings.TrimSpace(m.form.scopeQuery))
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

// scopeAddQuery returns the typed scope when it is new, so the picker can offer
// an explicit add row instead of silently turning free text into a selection.
func (m Model) scopeAddQuery() (string, bool) {
	query := strings.TrimSpace(m.form.scopeQuery)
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

func (m Model) scopeSelected(scope string) bool {
	return slices.Contains(m.currentScopes(), scope)
}

func (m Model) scopeTotal() int {
	total := len(m.filteredScopes())
	if _, ok := m.scopeAddQuery(); ok {
		total++
	}
	return total
}

// openScopePicker opens the searchable scope dropdown and asks the catalog for
// decision and question scopes when they are not loaded yet.
func (m *Model) openScopePicker(seed string) tea.Cmd {
	m.form.scopeOpen = true
	m.form.scopeQuery = strings.NewReplacer("\r", " ", "\n", " ").Replace(seed)
	m.form.scopeIndex = 0
	m.form.scopeOffset = 0
	if m.catalog != nil && !m.recordsLoaded && !m.recordsLoading {
		m.recordsLoading = true
		return m.recordsCmd()
	}
	return nil
}

func (m *Model) closeScopePicker() {
	m.form.scopeOpen = false
	m.form.scopeQuery = ""
	m.form.scopeIndex = 0
	m.form.scopeOffset = 0
}

func (m *Model) handleScopeKey(msg tea.KeyPressMsg) tea.Cmd {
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
		m.moveScope(-m.pickerRows(m.paneRows))
		return nil
	case tea.KeyPgDown:
		m.moveScope(m.pickerRows(m.paneRows))
		return nil
	case tea.KeyBackspace:
		runes := []rune(m.form.scopeQuery)
		if len(runes) > 0 {
			m.form.scopeQuery = string(runes[:len(runes)-1])
			m.resetScopeFilter()
		}
		return nil
	case tea.KeySpace:
		m.appendScopeQuery(" ")
		return nil
	}
	if msg.Code == 'u' && msg.Mod.Contains(tea.ModCtrl) {
		m.form.scopeQuery = ""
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
	m.form.scopeQuery += text
	m.resetScopeFilter()
}

func (m *Model) resetScopeFilter() {
	m.form.scopeIndex = 0
	m.form.scopeOffset = 0
}

func (m *Model) moveScope(delta int) {
	total := m.scopeTotal()
	if total == 0 {
		m.form.scopeIndex = 0
		m.form.scopeOffset = 0
		return
	}
	m.form.scopeIndex = clamp(m.form.scopeIndex+delta, 0, total-1)
	m.ensureScopeVisible()
}

func (m *Model) chooseScope() {
	options := m.filteredScopes()
	if m.form.scopeIndex >= 0 && m.form.scopeIndex < len(options) {
		m.toggleScope(options[m.form.scopeIndex])
		return
	}
	query, ok := m.scopeAddQuery()
	if !ok {
		return
	}
	m.toggleScope(query)
	m.form.scopeQuery = ""
	m.form.scopeIndex = 0
	m.form.scopeOffset = 0
	if index := slices.Index(m.filteredScopes(), query); index >= 0 {
		m.form.scopeIndex = index
	}
	m.ensureScopeVisible()
}

func (m *Model) toggleScope(scope string) {
	scope = strings.TrimSpace(scope)
	if scope == "" || m.form.kind == formStatus || len(m.form.fields) <= fieldScopes {
		return
	}
	field := &m.form.fields[fieldScopes]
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
	options := m.filteredScopes()
	total := len(options)
	if _, ok := m.scopeAddQuery(); ok {
		total++
	}
	rows := m.pickerRows(m.paneRows)
	if m.form.scopeIndex < m.form.scopeOffset {
		m.form.scopeOffset = m.form.scopeIndex
	}
	if m.form.scopeIndex >= m.form.scopeOffset+rows {
		m.form.scopeOffset = m.form.scopeIndex - rows + 1
	}
	m.form.scopeOffset = clamp(m.form.scopeOffset, 0, max(0, total-rows))
}

// clampScopePicker keeps the selection valid after records arrive or a toggle
// changes the option list.
func (m *Model) clampScopePicker() {
	if !m.form.scopeOpen {
		return
	}
	total := m.scopeTotal()
	m.form.scopeIndex = clamp(m.form.scopeIndex, 0, max(0, total-1))
	m.ensureScopeVisible()
}

// scopeLayout resolves the current filter, scroll offset, and row budget. The
// sheet spans the form's content width; the flat picker uses the full card.
func (m Model) scopeLayout(width, height int, indent string) pickerLayout {
	options := m.filteredScopes()
	_, hasAdd := m.scopeAddQuery()
	total := len(options)
	if hasAdd {
		total++
	}
	rows := m.pickerRows(height)
	return pickerLayout{
		width:  width,
		indent: indent,
		rows:   rows,
		start:  clamp(m.form.scopeOffset, 0, max(0, total-rows)),
		total:  total,
		status: m.scopePickerStatus(total, rows),
	}
}

// scopePickerStatus reports the position, the catalog load, or its failure in
// the picker's right label.
func (m Model) scopePickerStatus(total, rows int) string {
	switch {
	case m.recordsLoading:
		return "loading"
	case m.recordsErr != nil && !m.recordsLoaded:
		return "! catalog"
	default:
		return pickerStatus(m.form.scopeIndex, total, rows)
	}
}

// scopePickerLines renders the searchable scope picker as a nested sheet or
// the flat inset the 60x12 floor needs.
func (m Model) scopePickerLines(width, height int) []string {
	winWidth, indent := width, ""
	if height >= 16 {
		winWidth = max(1, width-4)
	} else {
		indent = strings.Repeat(" ", labelWidth+2)
	}
	win := m.scopeLayout(winWidth, height, indent)
	return m.pickerSheet(width, height, "SCOPES", m.form.scopeQuery, win, m.form.scopeIndex, m.scopeEntries(win))
}

// scopeEntries renders the visible option rows: known scopes with their check
// marks, the empty hint, and the typed-scope add row.
func (m Model) scopeEntries(win pickerLayout) []string {
	total := win.total
	if total == 0 {
		return []string{win.indent + m.styles.Muted.Render("no known scopes; type to add one")}
	}

	options := m.filteredScopes()
	addQuery, _ := m.scopeAddQuery()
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
		if i == m.form.scopeIndex {
			base = m.styles.SelectedRow
		}
		lines = append(lines, renderSpans(win.width, base, span{text: text}))
	}
	return lines
}
