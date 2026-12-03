import { Title } from '@solidjs/meta';
import { For, Show, createEffect, createMemo, createSignal } from 'solid-js';
import { attachments, decisions, projects, questions, releases, tasks, type Project, type TaskRecord } from '../data/api';

type SearchKind = 'Task' | 'Decision' | 'Question' | 'Release' | 'Attachment';
type SearchSort = 'relevance' | 'newest' | 'title';
type SearchRow = {
  id: string;
  projectId: string;
  project: string;
  title: string;
  kind: SearchKind;
  status: string;
  text: string;
  createdAt: string;
  task?: TaskRecord;
  parentTask?: TaskRecord;
};

const kinds: SearchKind[] = ['Task', 'Decision', 'Question', 'Release', 'Attachment'];
const taskHref = (task: TaskRecord) => `/?project=${encodeURIComponent(task.projectId)}&task=${encodeURIComponent(task.id)}`;
const normalize = (value: string) => value.trim().toLocaleLowerCase();
const statusLabel = (status: string) => status.replaceAll('_', ' ').replace(/\b\w/g, (letter) => letter.toLocaleUpperCase());

function compareText(a: string, b: string) {
  return a.localeCompare(b, undefined, { sensitivity: 'base', numeric: true });
}

function matchRank(row: SearchRow, term: string) {
  const id = normalize(row.id);
  const title = normalize(row.title);
  const project = normalize(row.project);
  const status = normalize(statusLabel(row.status));
  const text = normalize(row.text);
  if (id === term) return 0;
  if (id.startsWith(term)) return 1;
  if (id.includes(term)) return 2;
  if (title.startsWith(term)) return 3;
  if (title.includes(term)) return 4;
  if (project.includes(term)) return 5;
  if (status.includes(term)) return 6;
  if (text.includes(term)) return 7;
  return 8;
}

function stableOrder(a: SearchRow, b: SearchRow) {
  return compareText(a.title, b.title) || compareText(a.project, b.project) || compareText(a.id, b.id) || compareText(a.kind, b.kind);
}

export default function Find() {
  const [query, setQuery] = createSignal('');
  const [rows, setRows] = createSignal<SearchRow[]>([]);
  const [projectList, setProjectList] = createSignal<Project[]>([]);
  const [kindFilter, setKindFilter] = createSignal<SearchKind | 'all'>('all');
  const [projectFilter, setProjectFilter] = createSignal('all');
  const [statusFilter, setStatusFilter] = createSignal('all');
  const [sort, setSort] = createSignal<SearchSort>('relevance');
  const [loading, setLoading] = createSignal(true);
  const [error, setError] = createSignal('');

  createEffect(() => undefined, () => {
    void projects().then(async (items) => {
      setProjectList(items);
      const grouped = await Promise.all(items.map(async (project) => {
        const [taskRows, decisionRows, questionRows, releaseRows, attachmentRows] = await Promise.all([
          tasks(project), decisions(project), questions(project), releases(project), attachments(project),
        ]);
        const taskByID = new Map(taskRows.map((row) => [row.id, row]));
        return [
          ...taskRows.map((row) => ({ id: row.id, projectId: project.id, project: project.name, title: row.title, kind: 'Task' as const, status: row.status, text: row.description, createdAt: row.createdAt, task: row, parentTask: row.parentId ? taskByID.get(row.parentId) : undefined })),
          ...decisionRows.map((row) => ({ id: row.id, projectId: project.id, project: project.name, title: row.title, kind: 'Decision' as const, status: row.status, text: `${row.context} ${row.decision} ${row.consequences}`, createdAt: row.createdAt })),
          ...questionRows.map((row) => ({ id: row.id, projectId: project.id, project: project.name, title: row.question, kind: 'Question' as const, status: row.status, text: row.context, createdAt: row.createdAt })),
          ...releaseRows.map((row) => ({ id: row.id, projectId: project.id, project: project.name, title: row.name, kind: 'Release' as const, status: row.status, text: row.versionTag, createdAt: row.createdAt })),
          ...attachmentRows.map((row) => ({ id: row.id, projectId: project.id, project: project.name, title: row.filename, kind: 'Attachment' as const, status: row.superseded ? 'superseded' : 'current', text: row.caption, createdAt: row.createdAt })),
        ];
      }));
      setRows(grouped.flat());
    }).catch((cause) => setError(cause instanceof Error ? cause.message : 'Could not search the ledger.'))
      .finally(() => setLoading(false));
  });

  const queryMatches = createMemo(() => {
    const term = normalize(query());
    return term ? rows().filter((row) => `${row.id} ${row.project} ${row.title} ${statusLabel(row.status)} ${row.text}`.toLocaleLowerCase().includes(term)) : rows();
  });
  const statusOptions = createMemo(() => {
    const options = new Set(queryMatches()
      .filter((row) => (kindFilter() === 'all' || row.kind === kindFilter()) && (projectFilter() === 'all' || row.projectId === projectFilter()))
      .map((row) => row.status));
    if (statusFilter() !== 'all') options.add(statusFilter());
    return [...options].sort((a, b) => compareText(statusLabel(a), statusLabel(b)));
  });
  const matches = createMemo(() => {
    const term = normalize(query());
    const result = queryMatches().filter((row) =>
      (kindFilter() === 'all' || row.kind === kindFilter()) &&
      (projectFilter() === 'all' || row.projectId === projectFilter()) &&
      (statusFilter() === 'all' || row.status === statusFilter()),
    );
    if (sort() === 'newest') {
      return result.sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt) || stableOrder(a, b));
    }
    if (sort() === 'title') return result.sort(stableOrder);
    return result.sort((a, b) => matchRank(a, term) - matchRank(b, term) || stableOrder(a, b));
  });
  const hasCriteria = createMemo(() => normalize(query()) !== '' || kindFilter() !== 'all' || projectFilter() !== 'all' || statusFilter() !== 'all');
  const hasFilters = createMemo(() => kindFilter() !== 'all' || projectFilter() !== 'all' || statusFilter() !== 'all');
  const clearFilters = () => { setKindFilter('all'); setProjectFilter('all'); setStatusFilter('all'); };

  return <main class="page secondary-page"><Title>Find · Dyad</Title>
    <section class="page-heading"><div><h1>Find</h1><p>Search tasks, decisions, questions, releases, and attachments.</p></div></section>
    <label class="find-query"><span class="visually-hidden">Search ledger</span><input class="search-field" type="search" placeholder="Search IDs, titles, context, or status" value={query()} onInput={(event) => setQuery(event.currentTarget.value)} /></label>
    <div class="find-controls" role="group" aria-label="Filter and sort results">
      <label class="find-control"><span>Type</span><select aria-label="Filter by record type" value={kindFilter()} onChange={(event) => setKindFilter(event.currentTarget.value as SearchKind | 'all')}><option value="all">All types</option><For each={kinds}>{(kind) => <option value={kind}>{kind}s</option>}</For></select></label>
      <label class="find-control"><span>Project</span><select aria-label="Filter by project" value={projectFilter()} onChange={(event) => setProjectFilter(event.currentTarget.value)}><option value="all">All projects</option><For each={projectList()}>{(project) => <option value={project.id}>{project.name}</option>}</For></select></label>
      <label class="find-control"><span>Status</span><select aria-label="Filter by status" value={statusFilter()} onChange={(event) => setStatusFilter(event.currentTarget.value)}><option value="all">All statuses</option><For each={statusOptions()}>{(status) => <option value={status}>{statusLabel(status)}</option>}</For></select></label>
      <label class="find-control find-sort"><span>Sort</span><select aria-label="Sort results" value={sort()} onChange={(event) => setSort(event.currentTarget.value as SearchSort)}><option value="relevance">Best match</option><option value="newest">Newest</option><option value="title">Title A–Z</option></select></label>
    </div>
    <Show when={error()}><p class="form-error" role="alert">{error()}</p></Show>
    <Show when={!loading() && !error() && hasCriteria()}><div class="find-summary" aria-live="polite"><span>{matches().length} {matches().length === 1 ? 'result' : 'results'}</span><Show when={hasFilters()}><button class="text-action" type="button" onClick={clearFilters}>Clear filters</button></Show></div></Show>
    <Show when={!error()}><section class="data-list search-results" aria-label="Search results" aria-busy={loading() ? 'true' : 'false'}>
      <Show when={loading()} fallback={<Show when={hasCriteria()} fallback={<p class="empty-message">Type to search {rows().length} records, or choose a filter to browse.</p>}>
        <Show when={matches().length} fallback={<p class="empty-message">No results match your search and filters. Adjust them or clear filters to broaden the results.</p>}>
          <For each={matches()}>{(row) => <article class="data-row"><div class="search-result-main"><span class="mono-label">{row.id} · {row.project} · {row.kind}</span><h2>{row.title}</h2><p>{row.text}</p></div><div class="search-result-actions"><span class="status-tag">{statusLabel(row.status)}</span><Show when={row.task}><a class="record-action search-result-action" href={taskHref(row.task!)}>Open task</a></Show><Show when={row.parentTask}><a class="record-action search-result-action" href={taskHref(row.parentTask!)}>Open parent {row.parentTask!.id}</a></Show></div></article>}</For>
        </Show>
      </Show>}><p class="empty-message" role="status">Loading records…</p></Show>
    </section></Show>
  </main>;
}
