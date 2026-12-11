package main

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// backendIface is the shared interactive backend the GUI drives. It is
// app.Backend in production and a fake in tests.
type backendIface interface {
	Load(context.Context) (app.Data, error)
	InitWorkspace(context.Context) error
	Search(context.Context, string) (index.SearchResult, error)
	Act(context.Context, app.Action, string) error
	BootstrapCoordinator(context.Context) error
	RecoverCoordinator(context.Context) error
}

const (
	viewInbox = iota
	viewReady
	viewFlight
	viewBlocked
	viewAll
	viewDecisions
	viewQuestions
	viewReleases
	viewDiagnostics
	viewSearch
)

// pendingOp is a guarded operation awaiting confirmation in the banner.
type pendingOp struct {
	kind   string // "task", "bootstrap", "recover"
	action app.Action
	taskID string
	title  string
	body   string
}

// model is the GUI's whole state: shared signals every pane reads, plus
// the backend factory used when the opened workspace path changes.
type model struct {
	factory func(path string) backendIface
	backend backendIface
	session string
	uiCtx   *ui.Context
	now     func() time.Time

	path *ui.Signal[string]
	// pickDir shows the native directory picker (production: mygo.Dialog;
	// tests: a fake). It blocks, so browse runs it on a goroutine.
	pickDir      func(current string) (string, bool)
	data         *ui.Signal[app.Data]
	loading      *ui.Signal[bool]
	loadErr      *ui.Signal[string]
	message      *ui.Signal[string]
	busy         *ui.Signal[bool]
	tab          *ui.Signal[int]
	showAllQ     *ui.Signal[bool]
	selected     *ui.Signal[string]
	detailKey    *ui.Signal[string]
	pending      *ui.Signal[pendingOp]
	searchQuery  *ui.Signal[string]
	searchSubmit *ui.Signal[string]
	searchResult *ui.Signal[index.SearchResult]
	searchErr    *ui.Signal[string]
	itemsMemo    *ui.Memo[[]rowItem]
	resultsMemo  *ui.Memo[[]rowItem]
	mdOptions    markdown.Options
}

func newModel(factory func(path string) backendIface, start, session string) *model {
	m := &model{
		factory: factory,
		session: session,
		now:     time.Now,
		path:    ui.NewSignal(start),

		loading:      ui.NewSignal(false),
		loadErr:      ui.NewSignal(""),
		message:      ui.NewSignal(""),
		busy:         ui.NewSignal(false),
		tab:          ui.NewSignal(viewInbox),
		showAllQ:     ui.NewSignal(false),
		selected:     ui.NewSignal(""),
		detailKey:    ui.NewSignal(""),
		pending:      ui.NewSignal(pendingOp{}),
		searchQuery:  ui.NewSignal(""),
		searchSubmit: ui.NewSignal(""),
		searchErr:    ui.NewSignal(""),
	}
	m.pickDir = func(current string) (string, bool) {
		abs, err := filepath.Abs(current)
		if err != nil {
			abs = current
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:       "Open Dyad workspace",
			DefaultPath: abs,
			ButtonLabel: "Open workspace",
			Directory:   true,
		})
		if err != nil || len(paths) == 0 {
			return "", false
		}
		return paths[0], true
	}
	m.backend = factory(start)
	m.data = ui.NewSignalFunc(app.Data{}, func(a, b app.Data) bool { return reflect.DeepEqual(a, b) })
	m.searchResult = ui.NewSignalFunc(index.SearchResult{}, func(a, b index.SearchResult) bool { return reflect.DeepEqual(a, b) })
	m.itemsMemo = ui.NewMemoFunc(func() []rowItem {
		return m.itemsForView(m.data.Get(), m.tab.Get(), m.showAllQ.Get())
	}, sameRowKeys)
	m.resultsMemo = ui.NewMemoFunc(func() []rowItem {
		return searchRows(m.searchResult.Get())
	}, sameRowKeys)
	return m
}

func sameRowKeys(a, b []rowItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Key != b[i].Key || a[i].Stamp != b[i].Stamp || a[i].Why != b[i].Why || a[i].Primary != b[i].Primary {
			return false
		}
	}
	return true
}

// reload re-reads the workspace off the main thread and posts the result
// back. Handlers and callbacks call it; it never blocks the UI.
func (m *model) reload() {
	ctx := m.uiCtx
	backend := m.backend
	m.loading.Set(true)
	go func() {
		data, err := backend.Load(context.Background())
		post(ctx, func() {
			m.loading.Set(false)
			if err != nil {
				m.loadErr.Set(err.Error())
				m.data.Set(app.Data{})
				return
			}
			m.loadErr.Set("")
			m.data.Set(data)
			m.selectFirst()
		})
	}()
}

// startSessionHeartbeat renews this session's leases every minute for
// the lifetime of the view. It is best-effort and silent: leases whose
// files moved on are skipped by the backend, never rebound.
func (m *model) startSessionHeartbeat() {
	stop := make(chan struct{})
	ui.OnCleanup(func() { close(stop) })
	backend := m.backend
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if hb, ok := backend.(interface{ HeartbeatSessionLeases(context.Context) error }); ok {
					_ = hb.HeartbeatSessionLeases(context.Background())
				}
			}
		}
	}()
}

func post(ctx *ui.Context, fn func()) {
	if ctx != nil {
		ctx.Post(fn)
		return
	}
	fn()
}

func (m *model) openPath(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = "."
	}
	m.path.Set(path)
	m.backend = m.factory(path)
	m.detailKey.Set("")
	m.pending.Set(pendingOp{})
	m.searchSubmit.Set("")
	m.searchResult.Set(index.SearchResult{})
	m.selected.Set("")
	m.reload()
}

// browse opens the native directory picker off the main thread; the
// chosen path reloads the workspace like openPath does, and cancelling
// the picker leaves everything untouched.
func (m *model) browse() {
	ctx := m.uiCtx
	pick := m.pickDir
	current := m.path.Peek()
	m.busy.Set(true)
	go func() {
		path, ok := pick(current)
		post(ctx, func() {
			m.busy.Set(false)
			if ok {
				m.openPath(path)
			}
		})
	}()
}

// runTaskAction applies a guarded action off the main thread, then reloads.
func (m *model) runTaskAction(action app.Action, taskID string) {
	ctx := m.uiCtx
	backend := m.backend
	m.busy.Set(true)
	go func() {
		err := backend.Act(context.Background(), action, taskID)
		post(ctx, func() {
			m.busy.Set(false)
			if err != nil {
				m.message.Set("Error: " + err.Error())
				return
			}
			m.message.Set(app.ActionLabel(action) + " done")
			m.reload()
		})
	}()
}

func (m *model) runCoordinator(kind string) {
	ctx := m.uiCtx
	backend := m.backend
	m.busy.Set(true)
	go func() {
		var err error
		if kind == "bootstrap" {
			err = backend.BootstrapCoordinator(context.Background())
		} else {
			err = backend.RecoverCoordinator(context.Background())
		}
		post(ctx, func() {
			m.busy.Set(false)
			if err != nil {
				m.message.Set("Error: " + err.Error())
				return
			}
			if kind == "bootstrap" {
				m.message.Set("Coordinator initialized")
			} else {
				m.message.Set("Coordinator recovered")
			}
			m.reload()
		})
	}()
}

func (m *model) initWorkspace() {
	ctx := m.uiCtx
	backend := m.backend
	m.busy.Set(true)
	go func() {
		err := backend.InitWorkspace(context.Background())
		post(ctx, func() {
			m.busy.Set(false)
			if err != nil {
				m.message.Set("Error: " + err.Error())
				return
			}
			m.message.Set("Workspace initialized")
			m.reload()
		})
	}()
}

func (m *model) submitSearch() {
	query := strings.TrimSpace(m.searchQuery.Peek())
	m.searchSubmit.Set(query)
	if query == "" {
		m.searchResult.Set(index.SearchResult{})
		m.searchErr.Set("")
		return
	}
	ctx := m.uiCtx
	backend := m.backend
	m.busy.Set(true)
	go func() {
		result, err := backend.Search(context.Background(), query)
		post(ctx, func() {
			m.busy.Set(false)
			if err != nil {
				m.searchErr.Set(err.Error())
				m.searchResult.Set(index.SearchResult{})
				return
			}
			m.searchErr.Set("")
			m.searchResult.Set(result)
		})
	}()
}

// requestTaskAction either runs the action now (claim, heartbeat, release)
// or arms the confirmation banner (the terminals and recoveries).
func (m *model) requestTaskAction(action app.Action, taskID string) {
	if app.NeedsConfirmation(action) {
		title, body := confirmText(action)
		m.pending.Set(pendingOp{kind: "task", action: action, taskID: taskID, title: title, body: body})
		return
	}
	m.runTaskAction(action, taskID)
}

func confirmText(action app.Action) (string, string) {
	switch action {
	case app.ActionComplete:
		return "Complete task?", "Mark this task done only if every criterion and dependency is satisfied. Validation and the live lease are checked again before the write."
	case app.ActionBlock:
		return "Block task?", "Move this task to blocked through the coordinator. The current digest and lease are checked before the write."
	case app.ActionCancel:
		return "Cancel task?", "Move this task to cancelled. This is a guarded terminal transition."
	case app.ActionReopen:
		return "Reopen task?", "Return this terminal task to the unassigned queue using its current reviewed digest?"
	case app.ActionAcceptRevision:
		return "Accept current revision?", "The task file changed outside Dyad. Confirm you reviewed the current file; your lease binds to its exact digest without rewriting the source."
	case app.ActionRecoverTask:
		return "Recover stale claim?", "Confirm the former owner has stopped. The stale lease is released and the task returns to unassigned."
	case app.ActionReview:
		return "Send to review?", "Move this task to awaiting_review through the coordinator?"
	default:
		return app.ActionLabel(action) + "?", ""
	}
}

func (m *model) confirmPending() {
	p := m.pending.Peek()
	m.pending.Set(pendingOp{})
	switch p.kind {
	case "task":
		m.runTaskAction(p.action, p.taskID)
	case "bootstrap":
		m.runCoordinator("bootstrap")
	case "recover":
		m.runCoordinator("recover")
	}
}

func (m *model) selectFirst() {
	items := m.itemsMemo.Peek()
	sel := m.selected.Peek()
	for _, item := range items {
		if item.Key == sel {
			return
		}
	}
	if len(items) > 0 {
		m.selected.Set(items[0].Key)
	} else {
		m.selected.Set("")
	}
}

func (m *model) moveSelection(delta int) {
	if m.detailKey.Peek() != "" {
		return
	}
	items := m.currentItems()
	if len(items) == 0 {
		return
	}
	idx := 0
	for i, item := range items {
		if item.Key == m.selected.Peek() {
			idx = i
			break
		}
	}
	idx += delta
	if idx < 0 {
		idx = 0
	}
	if idx > len(items)-1 {
		idx = len(items) - 1
	}
	m.selected.Set(items[idx].Key)
}

func (m *model) currentItems() []rowItem {
	if m.tab.Peek() == viewSearch {
		return m.resultsMemo.Peek()
	}
	return m.itemsMemo.Peek()
}

func (m *model) openKey(key string) {
	if key == "" {
		return
	}
	m.selected.Set(key)
	// Diagnostics and plain rows have no case file to open.
	for _, prefix := range []string{"task:", "decision:", "question:", "release:"} {
		if strings.HasPrefix(key, prefix) {
			m.detailKey.Set(key)
			return
		}
	}
	if strings.HasPrefix(key, "artifact:") {
		m.message.Set("Artifacts live at their workspace path; open the owning task to see the reference.")
	}
}

func (m *model) openSelected() {
	if m.detailKey.Peek() != "" {
		return
	}
	m.openKey(m.selected.Peek())
}

// --- Derivation: rows, stamps, counts -------------------------------------

const (
	toneNeutral = iota
	toneAmber
	toneTeal
	toneCoral
)

// rowItem is one stream row: a record, its state stamp, the evidence for
// that stamp, and the one next action that resolves it.
type rowItem struct {
	Key     string
	Kind    string
	ID      string
	Title   string
	Stamp   string
	Tone    int
	Why     string
	Task    *app.Task
	Doc     *document.Document
	Primary app.Action
	// PrimaryLabel names the row's resolving control. With Primary set it
	// runs that guarded action; with Primary empty it is an honest
	// navigation label (Read, Unblock…) that opens the record instead.
	PrimaryLabel string
}

func (m *model) syncTime() time.Time { return m.now() }

func stampForTask(t app.Task, now time.Time, coordErr bool) rowItem {
	item := rowItem{Key: "task:" + t.Document.ID, Kind: "task", ID: t.Document.ID, Title: docTitle(t.Document), Task: &t}
	reason := ""
	if len(t.Reasons) > 0 {
		reason = t.Reasons[0]
	}
	switch {
	case t.Lease != nil && t.ClaimStale:
		item.Stamp, item.Tone = "STALE", toneCoral
		item.Why = "Lease expired · self-reported owner · recover only after confirming they stopped"
	case t.RevisionChanged && t.Lease != nil:
		item.Stamp, item.Tone = "REVIEW", toneAmber
		item.Why = "File changed since the claim — review the current revision before acting"
	case t.Status == "blocked":
		item.Stamp, item.Tone = "HELD", toneCoral
		item.Why = firstNonEmpty(reason, "Blocked")
		item.PrimaryLabel = "Unblock…"
	case t.Lease != nil:
		item.Stamp, item.Tone = "ACTIVE", toneTeal
		item.Why = "Claimed · self-reported · lease expires " + relTime(t.Lease.ExpiresAt, now)
	case t.Ready:
		item.Stamp, item.Tone = "READY", toneAmber
		item.Why = firstNonEmpty(reason, "Dependencies met · unassigned")
	case t.Status == "awaiting_review":
		item.Stamp, item.Tone = "IN REVIEW", toneAmber
		item.Why = "Awaiting review · claimable"
	case t.Status == "done":
		item.Stamp, item.Tone = "DONE", toneNeutral
		item.Why = "Completed"
	case t.Status == "cancelled":
		item.Stamp, item.Tone = "CANCELLED", toneNeutral
		item.Why = "Cancelled"
	default:
		item.Stamp, item.Tone = "UNASSIGNED", toneNeutral
		item.Why = firstNonEmpty(reason, words(t.Status))
	}
	if coordErr {
		item.Why += " · coordinator unavailable"
	} else if item.PrimaryLabel == "" {
		if actions := app.AvailableActions(t); len(actions) > 0 {
			item.Primary = actions[0]
			item.PrimaryLabel = app.ActionLabel(actions[0])
		}
	}
	return item
}

func (m *model) inboxItems(data app.Data) []rowItem {
	now := m.syncTime()
	coordErr := data.CoordinatorErr != nil
	tasks := app.Tasks(data, nil)
	items := make([]rowItem, 0)
	seen := make(map[string]bool)
	add := func(item rowItem) {
		if !seen[item.Key] {
			seen[item.Key] = true
			items = append(items, item)
		}
	}
	stamped := make([]rowItem, 0, len(tasks))
	for _, task := range tasks {
		stamped = append(stamped, stampForTask(task, now, coordErr))
	}
	for _, item := range stamped {
		if item.Stamp == "STALE" {
			add(item)
		}
	}
	for _, item := range stamped {
		if item.Stamp == "HELD" {
			add(item)
		}
	}
	for _, q := range visibleQuestions(data, false) {
		if fieldString(q.Fields, "priority", "") == "critical" {
			add(questionRow(q))
		}
	}
	for _, item := range stamped {
		if item.Stamp == "REVIEW" {
			add(item)
		}
	}
	for _, item := range stamped {
		if item.Stamp == "READY" {
			add(item)
		}
	}
	for _, item := range stamped {
		if item.Stamp == "ACTIVE" {
			add(item)
		}
	}
	for _, item := range stamped {
		if item.Stamp == "IN REVIEW" && item.Primary == app.ActionClaim {
			add(item)
		}
	}
	for _, q := range visibleQuestions(data, false) {
		add(questionRow(q))
	}
	return items
}

func (m *model) itemsForView(data app.Data, view int, showAllQ bool) []rowItem {
	switch view {
	case viewReady, viewFlight, viewBlocked, viewAll:
		now := m.syncTime()
		coordErr := data.CoordinatorErr != nil
		items := make([]rowItem, 0)
		for _, task := range app.Tasks(data, nil) {
			switch view {
			case viewReady:
				if !(task.Ready || task.Status == "awaiting_review" && task.Lease == nil) {
					continue
				}
			case viewFlight:
				if task.Lease == nil {
					continue
				}
			case viewBlocked:
				if !(task.Status == "blocked" || task.ClaimStale) {
					continue
				}
			}
			items = append(items, stampForTask(task, now, coordErr))
		}
		return items
	case viewDecisions:
		items := make([]rowItem, 0)
		for _, doc := range data.Snapshot.Documents {
			if doc.Kind != document.KindDecision {
				continue
			}
			status := fieldString(doc.Fields, "status", "proposed")
			items = append(items, rowItem{
				Key: "decision:" + doc.ID, Kind: "decision", ID: doc.ID, Doc: &doc,
				Title: docTitle(doc), Stamp: "DECISION", Tone: toneNeutral,
				Why: words(status),
			})
		}
		return items
	case viewQuestions:
		questions := visibleQuestions(data, showAllQ)
		items := make([]rowItem, 0, len(questions))
		for _, q := range questions {
			items = append(items, questionRow(q))
		}
		return items
	case viewReleases:
		return releaseRows(data)
	case viewDiagnostics:
		return diagnosticRows(data)
	default:
		return m.inboxItems(data)
	}
}

func questionRow(doc document.Document) rowItem {
	priority := fieldString(doc.Fields, "priority", "medium")
	status := fieldString(doc.Fields, "status", "")
	tone := toneAmber
	if priority == "critical" {
		tone = toneCoral
	}
	if status != "open" && status != "" {
		tone = toneNeutral
	}
	why := strings.ToUpper(priority) + " · " + firstNonEmpty(status, "open")
	if taskID := fieldString(doc.Fields, "task_id", ""); taskID != "" {
		why += " · task " + shortID(taskID)
	}
	if releaseID := fieldString(doc.Fields, "release_id", ""); releaseID != "" {
		why += " · release " + shortID(releaseID)
	}
	return rowItem{
		Key: "question:" + doc.ID, Kind: "question", ID: doc.ID, Doc: &doc,
		Title: fieldString(doc.Fields, "question", docTitle(doc)),
		Stamp: "QUESTION", Tone: tone, Why: why,
		PrimaryLabel: "Read",
	}
}

func releaseRows(data app.Data) []rowItem {
	tasks := app.Tasks(data, nil)
	byID := make(map[string]app.Task, len(tasks))
	for _, task := range tasks {
		byID[task.Document.ID] = task
	}
	items := make([]rowItem, 0)
	for _, doc := range data.Snapshot.Documents {
		if doc.Kind != document.KindRelease {
			continue
		}
		status := fieldString(doc.Fields, "status", "planned")
		item := rowItem{
			Key: "release:" + doc.ID, Kind: "release", ID: doc.ID, Doc: &doc,
			Title: docTitle(doc),
		}
		if status == "cut" {
			item.Stamp, item.Tone, item.Why = "CUT", toneTeal, "Release cut"
			if v := fieldString(doc.Fields, "version", ""); v != "" {
				item.Why = "Cut " + v
			}
			if tag := fieldString(doc.Fields, "tag", ""); tag != "" {
				item.Why += " · " + tag
			}
		} else {
			blockers := releaseBlockerCount(doc, byID, data)
			if blockers > 0 {
				item.Stamp, item.Tone = "BLOCKED", toneCoral
				item.Why = fmt.Sprintf("Blocked by %d open item(s) — inspect the case file", blockers)
			} else {
				item.Stamp, item.Tone, item.Why = "PLANNED", toneNeutral, "Planned release · no blockers"
			}
		}
		items = append(items, item)
	}
	// Planned before cut, newest first within each group.
	sort.SliceStable(items, func(i, j int) bool {
		rank := func(it rowItem) int {
			if it.Stamp == "CUT" {
				return 1
			}
			return 0
		}
		if rank(items[i]) != rank(items[j]) {
			return rank(items[i]) < rank(items[j])
		}
		aCreated := fieldString(items[i].Doc.Fields, "created_at", "")
		bCreated := fieldString(items[j].Doc.Fields, "created_at", "")
		if aCreated != bCreated {
			return aCreated > bCreated
		}
		return items[i].ID < items[j].ID
	})
	return items
}

func releaseBlockerCount(doc document.Document, byID map[string]app.Task, data app.Data) int {
	count := 0
	for _, taskID := range stringValues(doc.Fields["task_ids"]) {
		if task, ok := byID[taskID]; ok && task.Status != "done" && task.Status != "cancelled" {
			count++
		}
	}
	linked := make(map[string]bool)
	for _, qid := range stringValues(doc.Fields["question_ids"]) {
		linked[qid] = true
	}
	for _, q := range data.Snapshot.Documents {
		if q.Kind == document.KindQuestion && linked[q.ID] &&
			fieldString(q.Fields, "status", "") == "open" &&
			fieldString(q.Fields, "priority", "") == "critical" {
			count++
		}
	}
	return count
}

func diagnosticRows(data app.Data) []rowItem {
	diagnostics := append([]document.Diagnostic(nil), data.Snapshot.Report.Diagnostics...)
	if data.Index != nil {
		diagnostics = append(diagnostics, data.Index.IndexDiagnostics...)
	}
	items := make([]rowItem, 0, len(diagnostics))
	for i, d := range diagnostics {
		tone := toneAmber
		if d.Severity == document.SeverityError {
			tone = toneCoral
		}
		where := d.Path
		if d.Line > 0 {
			where = fmt.Sprintf("%s:%d", d.Path, d.Line)
		}
		items = append(items, rowItem{
			Key:   fmt.Sprintf("diagnostic:%d:%s", i, d.Code),
			Kind:  "diagnostic",
			Title: d.Message,
			Stamp: strings.ToUpper(string(d.Severity)), Tone: tone,
			Why: fmt.Sprintf("%s · %s · fix: %s", where, d.Code, d.Remediation),
		})
	}
	return items
}

func searchRows(result index.SearchResult) []rowItem {
	items := make([]rowItem, 0, len(result.Results))
	for _, hit := range result.Results {
		key := hit.Kind + ":" + hit.ID
		if hit.Kind == "document.KindTask" || hit.Kind == "" {
			key = "task:" + hit.ID
		}
		why := hit.Path
		if snippet := cleanSnippet(hit.Snippet); snippet != "" {
			why += " · " + snippet
		}
		items = append(items, rowItem{
			Key: key, Kind: hit.Kind, ID: hit.ID, Title: hit.Title,
			Stamp: strings.ToUpper(firstNonEmpty(hit.Kind, "record")), Tone: toneNeutral, Why: why,
		})
	}
	return items
}

// visibleQuestions returns open questions ordered critical first, then by
// priority, newest first — matching the TUI and `dyad question list`. With
// all=true, resolved questions follow the open ones.
func visibleQuestions(data app.Data, all bool) []document.Document {
	items := make([]document.Document, 0)
	for _, doc := range data.Snapshot.Documents {
		if doc.Kind != document.KindQuestion {
			continue
		}
		if !all && fieldString(doc.Fields, "status", "") != "open" {
			continue
		}
		items = append(items, doc)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		aOpen := fieldString(a.Fields, "status", "") == "open"
		bOpen := fieldString(b.Fields, "status", "") == "open"
		if aOpen != bOpen {
			return aOpen
		}
		if questionPriorityRank(a) != questionPriorityRank(b) {
			return questionPriorityRank(a) < questionPriorityRank(b)
		}
		aCreated := fieldString(a.Fields, "created_at", "")
		bCreated := fieldString(b.Fields, "created_at", "")
		if aCreated != bCreated {
			return aCreated > bCreated
		}
		return a.ID < b.ID
	})
	return items
}

func questionPriorityRank(doc document.Document) int {
	switch fieldString(doc.Fields, "priority", "medium") {
	case "critical":
		return 0
	case "high":
		return 1
	case "low":
		return 3
	default:
		return 2
	}
}

type viewCounts struct {
	Inbox, Ready, Flight, Blocked, Tasks, Decisions, Questions, Releases, Diagnostics int
}

func deriveCounts(data app.Data, m *model) viewCounts {
	tasks := app.Tasks(data, nil)
	counts := viewCounts{Tasks: len(tasks)}
	for _, task := range tasks {
		if task.Ready || (task.Status == "awaiting_review" && task.Lease == nil) {
			counts.Ready++
		}
		if task.Lease != nil {
			counts.Flight++
		}
		if task.Status == "blocked" || task.ClaimStale {
			counts.Blocked++
		}
	}
	for _, doc := range data.Snapshot.Documents {
		switch doc.Kind {
		case document.KindDecision:
			counts.Decisions++
		case document.KindQuestion:
			if fieldString(doc.Fields, "status", "") == "open" {
				counts.Questions++
			}
		case document.KindRelease:
			counts.Releases++
		}
	}
	counts.Diagnostics = len(diagnosticRows(data))
	counts.Inbox = len(m.inboxItems(data))
	return counts
}

func diagnosticsOf(data app.Data) []document.Diagnostic {
	items := append([]document.Diagnostic(nil), data.Snapshot.Report.Diagnostics...)
	if data.Index != nil {
		items = append(items, data.Index.IndexDiagnostics...)
	}
	return items
}

func (m *model) findDoc(kind, id string) (document.Document, bool) {
	data := m.data.Peek()
	for _, doc := range data.Snapshot.Documents {
		if doc.ID == id && string(doc.Kind) == kind {
			return doc, true
		}
	}
	return document.Document{}, false
}

func (m *model) findTask(id string) (app.Task, bool) {
	for _, task := range app.Tasks(m.data.Peek(), nil) {
		if task.Document.ID == id {
			return task, true
		}
	}
	return app.Task{}, false
}

// factLines renders scalar frontmatter fields as "key  value" lines.
func factLines(doc document.Document, skip map[string]bool) []string {
	keys := make([]string, 0, len(doc.Fields))
	for key := range doc.Fields {
		if skip[key] {
			continue
		}
		switch doc.Fields[key].(type) {
		case string, bool, int, int64, float64:
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, fmt.Sprintf("%s  %v", key, doc.Fields[key]))
	}
	return lines
}

func docTitle(doc document.Document) string {
	if title := fieldString(doc.Fields, "title", ""); title != "" {
		return title
	}
	if v := fieldString(doc.Fields, "version", ""); v != "" && doc.Kind == document.KindRelease {
		return "Release " + v
	}
	return doc.ID
}

func fieldString(fields map[string]any, key, fallback string) string {
	if value, ok := fields[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

func stringValues(value any) []string {
	switch list := value.(type) {
	case []string:
		return list
	case []any:
		values := make([]string, 0, len(list))
		for _, item := range list {
			if s, ok := item.(string); ok {
				values = append(values, s)
			}
		}
		return values
	default:
		return nil
	}
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func words(status string) string {
	return strings.ReplaceAll(strings.ToUpper(status), "_", " ")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func relTime(t time.Time, now time.Time) string {
	if t.IsZero() {
		return "no deadline recorded"
	}
	d := t.Sub(now)
	if d < 0 {
		return durationWords(-d) + " ago"
	}
	return "in " + durationWords(d)
}

func durationWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	}
}

// cleanSnippet strips index highlight markers and drops snippets that are
// serialized document JSON rather than prose.
func cleanSnippet(snippet string) string {
	var b strings.Builder
	for i := 0; i < len(snippet); i++ {
		if snippet[i] == '<' {
			if j := strings.IndexByte(snippet[i:], '>'); j >= 0 {
				i += j
				continue
			}
		}
		b.WriteByte(snippet[i])
	}
	text := strings.Join(strings.Fields(b.String()), " ")
	if strings.Contains(text, `{"`) {
		return ""
	}
	if len(text) > 110 {
		text = text[:110] + "…"
	}
	return text
}
