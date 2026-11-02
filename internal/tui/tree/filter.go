package tree

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

const (
	ownerUnclaimed = "unclaimed"
	ownerClaimed   = "claimed"
	ownerMine      = "mine"
	ownerStale     = "stale"

	criteriaUnmet   = "unmet"
	criteriaMet     = "met"
	criteriaPartial = "partial"

	releaseUnassigned = "unreleased"
)

// facet is one filter dimension. Within a facet the chosen values are OR;
// across facets they are AND.
type facet int

const (
	facetStatus facet = iota
	facetOwner
	facetRelease
	facetCriteria
	facetCount
)

// facetNames label the facets in the card and the filter strip.
var facetNames = [facetCount]string{"STATUS", "OWNER", "RELEASE", "CRITERIA"}

// facetOption is one selectable value of a facet.
type facetOption struct {
	key   string
	label string
}

// filterSet holds the active facet values. A nil set means the facet is
// unconstrained; an empty set is never stored.
type filterSet struct {
	statuses map[task.Status]bool
	owners   map[string]bool
	releases map[string]bool
	criteria map[string]bool
}

// active reports whether any facet constrains the tree.
func (f filterSet) active() bool {
	return len(f.statuses) > 0 || len(f.owners) > 0 || len(f.releases) > 0 || len(f.criteria) > 0
}

// has reports whether a facet value is selected.
func (f filterSet) has(which facet, key string) bool {
	switch which {
	case facetStatus:
		return f.statuses[task.Status(key)]
	case facetOwner:
		return f.owners[key]
	case facetRelease:
		return f.releases[key]
	case facetCriteria:
		return f.criteria[key]
	default:
		return false
	}
}

// toggle flips one facet value and drops the set when it empties.
func (f *filterSet) toggle(which facet, key string) {
	switch which {
	case facetStatus:
		f.statuses = toggleSet(f.statuses, task.Status(key))
	case facetOwner:
		f.owners = toggleSet(f.owners, key)
	case facetRelease:
		f.releases = toggleSet(f.releases, key)
	case facetCriteria:
		f.criteria = toggleSet(f.criteria, key)
	}
}

// clearFacet removes every value of one facet.
func (f *filterSet) clearFacet(which facet) {
	switch which {
	case facetStatus:
		f.statuses = nil
	case facetOwner:
		f.owners = nil
	case facetRelease:
		f.releases = nil
	case facetCriteria:
		f.criteria = nil
	}
}

func toggleSet[K comparable](set map[K]bool, key K) map[K]bool {
	if set[key] {
		delete(set, key)
		if len(set) == 0 {
			return nil
		}
		return set
	}
	if set == nil {
		set = make(map[K]bool, 1)
	}
	set[key] = true
	return set
}

// matches reports whether a task survives every active facet.
func (f filterSet) matches(t task.Task, self string, now time.Time) bool {
	return f.matchesExcept(t, self, now, facetCount)
}

// matchesExcept applies every facet except skip, so option counts can follow
// the sibling facets without hiding their own alternatives.
func (f filterSet) matchesExcept(t task.Task, self string, now time.Time, skip facet) bool {
	for which := facet(0); which < facetCount; which++ {
		if which == skip {
			continue
		}
		if !f.matchesFacet(which, t, self, now) {
			return false
		}
	}
	return true
}

// matchesFacet applies one facet; an unset facet always matches.
func (f filterSet) matchesFacet(which facet, t task.Task, self string, now time.Time) bool {
	switch which {
	case facetStatus:
		if len(f.statuses) == 0 {
			return true
		}
		return f.statuses[t.Status]
	case facetOwner:
		if len(f.owners) == 0 {
			return true
		}
		for owner := range f.owners {
			if matchesOwner(owner, t, self, now) {
				return true
			}
		}
		return false
	case facetRelease:
		if len(f.releases) == 0 {
			return true
		}
		return f.releases[releaseKey(t)]
	case facetCriteria:
		if len(f.criteria) == 0 {
			return true
		}
		for criterion := range f.criteria {
			if matchesCriteria(criterion, t) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func matchesOwner(owner string, t task.Task, self string, now time.Time) bool {
	switch owner {
	case ownerUnclaimed:
		return !t.HasClaim()
	case ownerClaimed:
		return t.HasClaim()
	case ownerMine:
		return t.HasClaim() && self != "" && t.ClaimedBy != nil && *t.ClaimedBy == self
	case ownerStale:
		return t.StaleClaim(now)
	default:
		return false
	}
}

func matchesCriteria(criterion string, t task.Task) bool {
	criteria := t.AcceptanceCriteria
	switch criterion {
	case criteriaUnmet:
		for _, c := range criteria {
			if !c.Satisfied {
				return true
			}
		}
		return false
	case criteriaMet:
		if len(criteria) == 0 {
			return false
		}
		for _, c := range criteria {
			if !c.Satisfied {
				return false
			}
		}
		return true
	case criteriaPartial:
		return t.CompletionRatio != nil
	default:
		return false
	}
}

// releaseKey names a task's release in the filter vocabulary.
func releaseKey(t task.Task) string {
	if t.ReleaseNumber != nil {
		return t.ReleaseNumber.String()
	}
	if t.ReleaseID != nil {
		return fmt.Sprintf("REL-%d", *t.ReleaseID)
	}
	return releaseUnassigned
}

// filterTasks keeps the tasks that match the facet set plus the ancestors
// needed to place them in the tree. matched counts only the records themselves.
func filterTasks(tasks []task.Task, filter filterSet, self string, now time.Time) (kept []task.Task, matched int) {
	keep := make(map[core.TaskID]bool, len(tasks))
	for _, t := range tasks {
		if filter.matches(t, self, now) {
			keep[t.ID] = true
			matched++
		}
	}
	return withAncestors(tasks, keep), matched
}

// facetOptions lists the selectable values of a facet. Release keys come from
// the ledger so the sheet only offers milestones that exist.
func facetOptions(which facet, tasks []task.Task) []facetOption {
	switch which {
	case facetStatus:
		return []facetOption{
			{key: string(task.StatusUnassigned), label: "open"},
			{key: string(task.StatusInProgress), label: "active"},
			{key: string(task.StatusAwaitingReview), label: "review"},
			{key: string(task.StatusBlocked), label: "blocked"},
			{key: string(task.StatusDone), label: "done"},
			{key: string(task.StatusCancelled), label: "cancelled"},
		}
	case facetOwner:
		return []facetOption{
			{key: ownerUnclaimed, label: "unclaimed"},
			{key: ownerClaimed, label: "claimed"},
			{key: ownerMine, label: "mine"},
			{key: ownerStale, label: "stale claim"},
		}
	case facetRelease:
		seen := make(map[core.ReleaseNumber]bool)
		numbers := make([]core.ReleaseNumber, 0, len(tasks))
		for _, t := range tasks {
			if t.ReleaseNumber == nil || seen[*t.ReleaseNumber] {
				continue
			}
			seen[*t.ReleaseNumber] = true
			numbers = append(numbers, *t.ReleaseNumber)
		}
		slices.Sort(numbers)
		options := make([]facetOption, 0, len(numbers)+1)
		for _, number := range numbers {
			options = append(options, facetOption{key: number.String(), label: number.String()})
		}
		return append(options, facetOption{key: releaseUnassigned, label: "unreleased"})
	case facetCriteria:
		return []facetOption{
			{key: criteriaUnmet, label: "has unmet"},
			{key: criteriaMet, label: "all met"},
			{key: criteriaPartial, label: "partial"},
		}
	default:
		return nil
	}
}

// facetValue writes the chosen values in word order for the card row and the
// strip. It reports whether the facet is constrained.
func (m *Model) facetValue(which facet) (string, bool) {
	options := facetOptions(which, m.tasks)
	labels := make([]string, 0, len(options))
	for _, option := range options {
		if m.filter.has(which, option.key) {
			labels = append(labels, option.label)
		}
	}
	if len(labels) == 0 {
		return "all", false
	}
	return strings.Join(labels, ", "), true
}

// filterSummary names the active facets for the strip.
func (m *Model) filterSummary() string {
	parts := make([]string, 0, facetCount)
	for which := facet(0); which < facetCount; which++ {
		value, active := m.facetValue(which)
		if !active {
			continue
		}
		parts = append(parts, strings.ToLower(facetNames[which])+" "+value)
	}
	return strings.Join(parts, " \u00b7 ")
}

// optionCount reports how many records a value would keep under the other
// facets and the live query.
func (m *Model) optionCount(which facet, key string) int {
	base := filter(m.tasks, m.query)
	count := 0
	for _, t := range base {
		if !matchesFacetValue(which, key, t, m.self, m.nowTime()) {
			continue
		}
		if !m.filter.matchesExcept(t, m.self, m.nowTime(), which) {
			continue
		}
		count++
	}
	return count
}

// matchesFacetValue tests one value of one facet against a task.
func matchesFacetValue(which facet, key string, t task.Task, self string, now time.Time) bool {
	single := filterSet{}
	single.toggle(which, key)
	return single.matchesFacet(which, t, self, now)
}

// OpenFilter gives the tree card to the filter, keeping the rows behind it
// current.
func (m *Model) OpenFilter() {
	m.editing = false
	m.filtering = true
	m.facetOpen = false
	m.facetCursor = 0
	m.facetMode = facetStatus
}

// CloseFilter leaves the filter card and returns the tiles. The applied
// filters stay live.
func (m *Model) CloseFilter() {
	m.filtering = false
	m.facetOpen = false
}

// FilterOpen reports whether the filter card owns the tree card.
func (m *Model) FilterOpen() bool {
	return m.filtering
}

// FilterSheet reports whether a facet sheet is open inside the filter card.
func (m *Model) FilterSheet() bool {
	return m.filtering && m.facetOpen
}

// FilterActive reports whether any facet constrains the tree.
func (m *Model) FilterActive() bool {
	return m.filter.active()
}

// ClearFilters drops every facet and rebuilds the rows.
func (m *Model) ClearFilters() {
	m.filter = filterSet{}
	m.facetCursor = 0
	m.rebuild()
}

// SetSelf records the shell's claim identity so the owner facet can match
// "mine".
func (m *Model) SetSelf(label string) {
	m.self = label
	m.rebuild()
}

// filterKey drives the filter card. Keys never reach navigation while the card
// is open.
func (m *Model) filterKey(msg tea.KeyPressMsg) {
	switch {
	case key.Matches(msg, m.keys.Up):
		m.moveFacetCursor(-1)
	case key.Matches(msg, m.keys.Down):
		m.moveFacetCursor(1)
	case key.Matches(msg, m.keys.Fold):
		if m.facetOpen {
			m.facetOpen = false
			return
		}
		m.facetMode = facet(max(0, int(m.facetMode)-1))
	case key.Matches(msg, m.keys.Unfold):
		m.openFacet()
	case key.Matches(msg, m.keys.Toggle):
		if m.facetOpen {
			m.toggleFacetOption()
			return
		}
		m.openFacet()
	case msg.Code == tea.KeySpace || msg.Text == " ":
		if m.facetOpen {
			m.toggleFacetOption()
		}
	case key.Matches(msg, m.keys.Filter):
		m.CloseFilter()
	case msg.Code == tea.KeyEscape:
		if m.facetOpen {
			m.facetOpen = false
			return
		}
		m.CloseFilter()
	case msg.Text == "x" || msg.Text == "X":
		if m.facetOpen {
			m.filter.clearFacet(m.facetMode)
		} else {
			m.filter = filterSet{}
		}
		m.facetCursor = 0
		m.rebuild()
	}
}

// openFacet enters the selected facet when it has options.
func (m *Model) openFacet() {
	if len(facetOptions(m.facetMode, m.tasks)) == 0 {
		return
	}
	m.facetOpen = true
	m.facetCursor = 0
}

// moveFacetCursor moves within the facet list or the open sheet.
func (m *Model) moveFacetCursor(delta int) {
	if !m.facetOpen {
		m.facetMode = facet(clamp(int(m.facetMode)+delta, 0, int(facetCount)-1))
		return
	}
	options := facetOptions(m.facetMode, m.tasks)
	m.facetCursor = clamp(m.facetCursor+delta, 0, max(0, len(options)-1))
}

// toggleFacetOption flips the option under the cursor and rebuilds live.
func (m *Model) toggleFacetOption() {
	options := facetOptions(m.facetMode, m.tasks)
	if m.facetCursor < 0 || m.facetCursor >= len(options) {
		return
	}
	m.filter.toggle(m.facetMode, options[m.facetCursor].key)
	m.rebuild()
}
