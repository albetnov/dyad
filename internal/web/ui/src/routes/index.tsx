import { Title } from '@solidjs/meta';
import { useLocation, useNavigate } from '@solidjs/router';
import { For, Show, createEffect, createMemo, createSignal } from 'solid-js';
import { addTask, changeStatus, claimTask, deleteTask, projects, tasks, unclaimTask, updateTask, type Project, type TaskRecord, type TaskStatus } from '../data/api';

type QueueFilter = 'all' | 'in_progress' | 'awaiting_review' | 'blocked' | 'unassigned';
const filters: { label: string; value: QueueFilter }[] = [
  { label: 'All open', value: 'all' }, { label: 'In progress', value: 'in_progress' },
  { label: 'Awaiting review', value: 'awaiting_review' }, { label: 'Blocked', value: 'blocked' }, { label: 'Unassigned', value: 'unassigned' },
];
const labels: Record<TaskStatus, string> = { in_progress: 'In progress', awaiting_review: 'Awaiting review', blocked: 'Blocked', unassigned: 'Unassigned', done: 'Done', cancelled: 'Cancelled' };
const nextStatus: Partial<Record<TaskStatus, TaskStatus[]>> = {
  unassigned: ['cancelled'], in_progress: ['awaiting_review', 'blocked', 'done', 'cancelled'],
  awaiting_review: ['in_progress', 'blocked', 'done', 'cancelled'], blocked: ['in_progress', 'cancelled'],
};
type QueueRow = { task: TaskRecord; depth: number; hasChildren: boolean; collapsed: boolean };
const taskKey = (task: TaskRecord) => `${task.projectId}:${task.id}`;
const parentKey = (task: TaskRecord) => task.parentId ? `${task.projectId}:${task.parentId}` : '';
function newestFirst(a: TaskRecord, b: TaskRecord) {
  const byCreatedAt = Date.parse(b.createdAt) - Date.parse(a.createdAt);
  if (Number.isFinite(byCreatedAt) && byCreatedAt !== 0) return byCreatedAt;
  const byProject = a.projectId.localeCompare(b.projectId);
  if (byProject !== 0) return byProject;
  const aNumber = Number(a.id.match(/\d+$/)?.[0] ?? 0);
  const bNumber = Number(b.id.match(/\d+$/)?.[0] ?? 0);
  return aNumber - bNumber;
}
function isDescendantOf(task: TaskRecord, ancestorKey: string, byKey: Map<string, TaskRecord>) {
  let parent = parentKey(task);
  const seen = new Set<string>();
  while (parent && !seen.has(parent)) {
    if (parent === ancestorKey) return true;
    seen.add(parent);
    const parentTask = byKey.get(parent);
    parent = parentTask ? parentKey(parentTask) : '';
  }
  return false;
}

export default function Home() {
  const location = useLocation();
  const navigate = useNavigate();
  const [projectList, setProjectList] = createSignal<Project[]>([]);
  const [records, setRecords] = createSignal<TaskRecord[]>([]);
  const [filter, setFilter] = createSignal<QueueFilter>('all');
  const [searchQuery, setSearchQuery] = createSignal('');
  const [projectID, setProjectID] = createSignal('all');
  const [selectedID, setSelectedID] = createSignal('');
  const [externalSelectionKey, setExternalSelectionKey] = createSignal('');
  const [collapsedGroups, setCollapsedGroups] = createSignal<Record<string, boolean>>({});
  const [mobileDetailOpen, setMobileDetailOpen] = createSignal(false);
  const [loading, setLoading] = createSignal(true);
  const [error, setError] = createSignal('');
  const [busy, setBusy] = createSignal(false);
  const [adding, setAdding] = createSignal(false);
  const [editing, setEditing] = createSignal(false);
  const [title, setTitle] = createSignal('');
  const [description, setDescription] = createSignal('');
  const [criteriaText, setCriteriaText] = createSignal('');
  const [scopesText, setScopesText] = createSignal('');
  const [newTitle, setNewTitle] = createSignal('');
  const [newDescription, setNewDescription] = createSignal('');

  const refresh = async () => {
    setError(''); setLoading(true);
    try {
      const allProjects = await projects(); setProjectList(allProjects);
      const allTasks = (await Promise.all(allProjects.map(tasks))).flat();
      setRecords(allTasks.sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt)));
      if (!selectedID() && allTasks[0]) setSelectedID(`${allTasks[0].projectId}:${allTasks[0].id}`);
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not load the ledger.'); }
    finally { setLoading(false); }
  };
  createEffect(() => undefined, () => { void refresh(); });
  const visibleTasks = createMemo(() => {
    const query = searchQuery().trim().toLowerCase();
    return records().filter((task) => {
      const matchesProject = projectID() === 'all' || task.projectId === projectID();
      const matchesStatus = filter() === 'all' ? task.status !== 'done' && task.status !== 'cancelled' : task.status === filter();
      const searchable = [task.id, task.title, task.project, task.description, task.summary, labels[task.status], task.claimedBy, ...task.pathScopes, ...task.criteria.map((item) => item.text)].join(' ').toLowerCase();
      return matchesProject && matchesStatus && (!query || searchable.includes(query));
    });
  });
  const queueRows = createMemo<QueueRow[]>(() => {
    const matchingTasks = visibleTasks();
    if (!matchingTasks.length) return [];

    const inProject = records().filter((task) => projectID() === 'all' || task.projectId === projectID());
    const byKey = new Map(inProject.map((task) => [taskKey(task), task]));
    const included = new Set<string>();
    for (const task of matchingTasks) {
      let current: TaskRecord | undefined = task;
      for (let depth = 0; current && depth <= inProject.length; depth += 1) {
        included.add(taskKey(current));
        current = byKey.get(parentKey(current));
      }
    }

    const children = new Map<string, TaskRecord[]>();
    const roots: TaskRecord[] = [];
    for (const task of inProject) {
      if (!included.has(taskKey(task))) continue;
      const parent = parentKey(task);
      if (parent && included.has(parent)) children.set(parent, [...(children.get(parent) ?? []), task]);
      else roots.push(task);
    }
    roots.sort(newestFirst);
    for (const siblings of children.values()) siblings.sort(newestFirst);

    const filtered = filter() !== 'all' || searchQuery().trim() !== '';
    const collapsed = collapsedGroups();
    const rows: QueueRow[] = [];
    const walk = (task: TaskRecord, depth: number) => {
      const key = taskKey(task);
      const descendants = children.get(key) ?? [];
      const isCollapsed = !filtered && descendants.length > 0 && (collapsed[key] ?? task.status === 'done');
      rows.push({ task, depth, hasChildren: descendants.length > 0, collapsed: isCollapsed });
      if (!isCollapsed) for (const child of descendants) walk(child, depth + 1);
    };
    for (const root of roots) walk(root, 0);
    return rows;
  });
  const selectedTask = createMemo(() => records().find((task) => `${task.projectId}:${task.id}` === selectedID()));
  createEffect(() => ({
    search: location.search,
    records: records(),
    loading: loading(),
    rows: queueRows(),
    selected: selectedID(),
    externalSelection: externalSelectionKey(),
    collapsed: collapsedGroups(),
  }), ({ search, records: currentRecords, loading: isLoading, rows, selected, externalSelection, collapsed }) => {
    const params = new URLSearchParams(search);
    const targetProject = params.get('project');
    const targetID = params.get('task');
    if (targetProject && targetID) {
      const target = currentRecords.find((task) => task.projectId === targetProject && task.id === targetID);
      if (target) {
        const key = taskKey(target);
        setExternalSelectionKey(key);
        setProjectID('all');
        setSelectedID(key);
        setMobileDetailOpen(true);

        const byKey = new Map(currentRecords.map((task) => [taskKey(task), task]));
        let current = target;
        let expanded = collapsed;
        const seen = new Set<string>();
        let changed = false;
        while (parentKey(current)) {
          const ancestorKey = parentKey(current);
          if (seen.has(ancestorKey)) break;
          seen.add(ancestorKey);
          if (expanded[ancestorKey] !== false) { expanded = { ...expanded, [ancestorKey]: false }; changed = true; }
          const parent = byKey.get(ancestorKey);
          if (!parent) break;
          current = parent;
        }
        if (changed) setCollapsedGroups(expanded);
        navigate('/', { replace: true });
        return;
      }
      if (!isLoading) { navigate('/', { replace: true }); return; }
    }

    if (selected && selected === externalSelection && currentRecords.some((task) => taskKey(task) === selected)) return;
    if (rows.length && !rows.some((row) => taskKey(row.task) === selected)) setSelectedID(taskKey(rows[0].task));
  });
  const toggleGroup = (row: QueueRow) => {
    const key = taskKey(row.task);
    const nextCollapsed = !row.collapsed;
    if (nextCollapsed) {
      const byKey = new Map(records().map((task) => [taskKey(task), task]));
      const selected = byKey.get(selectedID());
      if (selected && isDescendantOf(selected, key, byKey)) { setExternalSelectionKey(''); setSelectedID(key); }
    }
    setCollapsedGroups((current) => ({ ...current, [key]: nextCollapsed }));
  };
  const clearFilters = () => { setFilter('all'); setProjectID('all'); };
  const saveNew = async (event: SubmitEvent) => {
    event.preventDefault(); const project = projectList().find((item) => item.id === projectID()) ?? projectList()[0];
    if (!project || !newTitle().trim()) return;
    setBusy(true); try { await addTask(project, newTitle(), newDescription()); setNewTitle(''); setNewDescription(''); setAdding(false); await refresh(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not create task.'); } finally { setBusy(false); }
  };
  const saveEdit = async (event: SubmitEvent) => {
    event.preventDefault(); const task = selectedTask(); if (!task) return;
    const criteria = criteriaText().split('\n').map((line) => line.trim()).filter(Boolean).map((line) => {
      const marked = /^\[x\]\s*/i.test(line); const text = line.replace(/^\[[ x]\]\s*/i, '').trim();
      return { text, satisfied:marked || task.criteria.find((item) => item.text === text)?.done === true };
    }).filter((item) => item.text);
    const scopes = scopesText().split('\n').map((scope) => scope.trim()).filter(Boolean);
    setBusy(true); try { await updateTask(task, title(), description(), criteria, scopes); setEditing(false); await refresh(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not update task.'); } finally { setBusy(false); }
  };
  const setStatus = async (status: TaskStatus) => {
    const task = selectedTask(); if (!task) return;
    setBusy(true); try { await changeStatus(task, status); await refresh(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not change task status.'); } finally { setBusy(false); }
  };
  const claim = async () => { const task=selectedTask(); if(!task) return; const label=window.prompt('Claim label (self-reported):'); if(!label?.trim()) return; setBusy(true); try { await claimTask(task,label); await refresh(); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not claim task.'); } finally { setBusy(false); } };
  const unclaim = async () => { const task=selectedTask(); if(!task) return; setBusy(true); try { await unclaimTask(task); await refresh(); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not unclaim task.'); } finally { setBusy(false); } };
  const remove = async () => { const task=selectedTask(); if(!task || !window.confirm(`Delete ${task.id} “${task.title}”?`)) return; setBusy(true); try { await deleteTask(task); setSelectedID(''); setMobileDetailOpen(false); await refresh(); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not delete task.'); } finally { setBusy(false); } };

  return <main class="page">
    <Title>Work · Dyad</Title>
    <section class="page-heading">
      <div><h1>Work</h1><p>Make the next useful move across your registered projects.</p></div>
      <button class="primary-action new-task-button" type="button" onClick={() => { setAdding(!adding()); if (!adding() && projectID() === 'all' && projectList()[0]) setProjectID(projectList()[0].id); }}>＋ New task</button>
    </section>
    <label class="page-search"><span class="visually-hidden">Search tasks by ID, title, project, or details</span><input class="search-field" type="search" placeholder="Search tasks" value={searchQuery()} onInput={(event) => setSearchQuery(event.currentTarget.value)} /></label>

    <Show when={adding()}>
      <form class="task-compose" onSubmit={saveNew}>
        <div class="compose-heading"><h2>New task</h2><button type="button" class="text-action" onClick={() => setAdding(false)}>Cancel</button></div>
        <label>Project<select required value={projectID() === 'all' ? projectList()[0]?.id : projectID()} onChange={(event) => setProjectID(event.currentTarget.value)}><For each={projectList()}>{(item) => <option value={item.id}>{item.name}</option>}</For></select></label>
        <label>Title<input required value={newTitle()} onInput={(event) => setNewTitle(event.currentTarget.value)} placeholder="What needs doing?" /></label>
        <label>Description<textarea value={newDescription()} onInput={(event) => setNewDescription(event.currentTarget.value)} rows={3} placeholder="Context for the next person or agent" /></label>
        <button class="primary-action" type="submit" disabled={busy() || projectList().length === 0}>Create unassigned task</button>
      </form>
    </Show>

    <section class="task-toolbar" aria-label="Task filters">
      <div class="filter-list" role="group" aria-label="Filter by status"><For each={filters}>{(item) => <button type="button" class="filter-button" aria-pressed={filter() === item.value ? 'true' : 'false'} onClick={() => setFilter(item.value)}>{item.label}</button>}</For></div>
      <label class="mobile-status-filter"><span>Status</span><select aria-label="Filter tasks by status" value={filter()} onChange={(event) => setFilter(event.currentTarget.value as QueueFilter)}><For each={filters}>{(item) => <option value={item.value}>{item.label}</option>}</For></select></label>
      <label class="project-filter"><span>Project</span><select aria-label="Filter tasks by project" value={projectID()} onChange={(event) => setProjectID(event.currentTarget.value)}><option value="all">All projects</option><For each={projectList()}>{(item) => <option value={item.id}>{item.name}</option>}</For></select></label>
    </section>
    <Show when={error()}><div class="queue-state error-state" role="alert"><h3>Ledger request failed</h3><p>{error()}</p><button class="text-action" type="button" onClick={() => void refresh()}>Try again</button></div></Show>
    <Show when={projectList().length === 0 && !loading() && !error()}><div class="queue-state"><h3>No registered projects</h3><p>Register a repository with <code>dyad register</code> in a terminal, then refresh this page.</p></div></Show>

    <div class={['work-grid', { 'has-open-record': mobileDetailOpen() }]}>
      <section class="queue-pane" aria-labelledby="queue-heading">
        <header class="pane-heading"><h2 id="queue-heading">Active queue</h2><span class="record-count" aria-live="polite">{loading() ? 'Loading…' : `${visibleTasks().length} tasks`}</span></header>
        <Show when={loading()}><div class="skeleton-list" role="status" aria-label="Loading tasks"><For each={[1, 2, 3]}>{() => <div class="skeleton-row"><span class="skeleton-line short"/><span class="skeleton-line long"/><span class="skeleton-line medium"/></div>}</For></div></Show>
        <Show when={!loading() && !error() && visibleTasks().length === 0}><div class="queue-state"><h3>{searchQuery().trim() ? 'No matching tasks' : 'Queue clear'}</h3><p>{searchQuery().trim() ? `No tasks match “${searchQuery().trim()}”. Try another term or clear your search.` : 'There are no tasks in this view. Try another filter or add a task.'}</p><button class="text-action" type="button" onClick={() => searchQuery().trim() ? setSearchQuery('') : clearFilters()}>{searchQuery().trim() ? 'Clear search' : 'Show all open tasks'}</button></div></Show>
        <Show when={!loading() && visibleTasks().length > 0}><div class="queue-list" role="list" aria-label="Open tasks"><For each={queueRows()}>{(row) => <div role="listitem" class={['queue-item', { selected: selectedID() === taskKey(row.task) }]} style={{ 'padding-left': `${14 + Math.min(row.depth, 6) * 18}px` }}>
          <Show when={row.hasChildren && filter() === 'all'} fallback={<span class="queue-tree-space" aria-hidden="true"/>}><button type="button" class="queue-tree-toggle" aria-expanded={row.collapsed ? 'false' : 'true'} aria-label={`${row.collapsed ? 'Expand' : 'Collapse'} ${row.task.title}`} onClick={() => toggleGroup(row)}><svg viewBox="0 0 16 16" aria-hidden="true"><path d={row.collapsed ? 'm6 3 5 5-5 5' : 'm3 6 5 5 5-5'}/></svg></button></Show>
          <button type="button" class="queue-item-main" aria-pressed={selectedID() === taskKey(row.task) ? 'true' : 'false'} onClick={() => { setExternalSelectionKey(''); setSelectedID(taskKey(row.task)); setMobileDetailOpen(true); setEditing(false); }}>
            <span class="queue-item-top"><span class="record-id">{row.task.id}</span><span class={`status-tag ${row.task.status.replace('_', '-')}`}>{labels[row.task.status]}</span></span>
            <span class="queue-item-title">{row.task.title}</span><span class="queue-item-meta"><span>{row.task.project}</span><span>{row.task.updated}</span></span>
          </button>
        </div>}</For></div></Show>
      </section>
      <aside class={['record-pane', { 'is-open': mobileDetailOpen() }]} aria-label="Selected task details">
        <Show when={selectedTask()} fallback={<div class="empty-detail"><h2>Select a task</h2><p>Choose a row to review its summary and execution context.</p></div>}>
          {(task) => <article class="record-content">
            <button class="mobile-back" type="button" onClick={() => { setExternalSelectionKey(''); setMobileDetailOpen(false); }}>← Back to queue</button>
            <div class="record-topline"><span class="record-id">{task().id}</span><span class={`status-tag ${task().status.replace('_', '-')}`}>{labels[task().status]}</span><span class="project-name">{task().project}</span></div>
            <Show when={!editing()} fallback={<form class="edit-task-form" onSubmit={saveEdit}><label>Title<input required value={title()} onInput={(event) => setTitle(event.currentTarget.value)} /></label><label>Description<textarea rows={5} value={description()} onInput={(event) => setDescription(event.currentTarget.value)} /></label><label>Acceptance criteria <small>One per line; use [x] to mark one met.</small><textarea rows={5} value={criteriaText()} onInput={(event) => setCriteriaText(event.currentTarget.value)} /></label><label>Path scopes <small>One glob per line.</small><textarea rows={3} value={scopesText()} onInput={(event) => setScopesText(event.currentTarget.value)} /></label><div class="inline-actions"><button class="primary-action" disabled={busy()}>Save task</button><button class="text-action" type="button" onClick={() => setEditing(false)}>Cancel</button></div></form>}>
              <h2>{task().title}</h2><p class="record-summary">{task().summary}</p>
              <div class="detail-meta"><span>Claim label: <strong>{task().claimedBy}</strong></span><span>Self-reported</span><span>{task().updated}</span></div>
              <div class="record-actions"><button class="record-action" type="button" disabled={busy()} onClick={() => { setTitle(task().title); setDescription(task().description); setCriteriaText(task().criteria.map((item) => item.text).join('\n')); setScopesText(task().pathScopes.join('\n')); setEditing(true); }}>Edit task</button><Show when={task().claimedBy === 'Unclaimed'}><button class="record-action" type="button" disabled={busy()} onClick={() => void claim()}>Claim</button></Show><Show when={task().claimedBy !== 'Unclaimed'}><button class="record-action" type="button" disabled={busy()} onClick={() => void unclaim()}>Unclaim</button></Show><Show when={(nextStatus[task().status] ?? []).length > 0}><label class="status-change">Move to<select aria-label="Change task status" disabled={busy()} value="" onChange={(event) => { if (event.currentTarget.value) void setStatus(event.currentTarget.value as TaskStatus); }}><option value="">Choose status</option><For each={nextStatus[task().status]}>{(status) => <option value={status}>{labels[status]}</option>}</For></select></label></Show><button class="text-action destructive-action" type="button" disabled={busy()} onClick={() => void remove()}>Delete</button></div>
            </Show>
            <section class="detail-section"><h3>Acceptance criteria <span>{task().criteria.filter((item) => item.done).length}/{task().criteria.length}</span></h3><Show when={task().criteria.length} fallback={<p class="empty-message">No criteria recorded.</p>}><ul class="criteria-list"><For each={task().criteria}>{(criterion) => <li class="criteria-row"><span class={['criterion-state', { open: !criterion.done }]}>{criterion.done ? 'Met' : 'Open'}</span><span>{criterion.text}</span></li>}</For></ul></Show></section>
            <section class="detail-section"><h3>Relevant decisions</h3><ul class="linked-list"><For each={task().decisions}>{(row) => <li class="linked-record"><div><span>{row.id}</span><p>{row.title}</p></div><span class="linked-status">{row.status}</span></li>}</For><Show when={!task().decisions.length}><li class="criteria-row">No decisions linked.</li></Show></ul></section>
            <section class="detail-section"><h3>Related questions</h3><ul class="linked-list"><For each={task().questions}>{(row) => <li class="linked-record"><div><span>{row.id}</span><p>{row.title}</p></div><span class="linked-status">{row.status}</span></li>}</For><Show when={!task().questions.length}><li class="criteria-row">No related questions.</li></Show></ul></section>
          </article>}
        </Show>
      </aside>
    </div>
  </main>;
}
