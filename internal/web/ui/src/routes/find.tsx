import { Title } from '@solidjs/meta';
import { For, Show, createEffect, createMemo, createSignal } from 'solid-js';
import { attachments, decisions, projects, questions, releases, tasks, type TaskRecord } from '../data/api';

type SearchRow = { id: string; project: string; title: string; kind: string; status: string; text: string; task?: TaskRecord; parentTask?: TaskRecord };
const taskHref = (task: TaskRecord) => `/?project=${encodeURIComponent(task.projectId)}&task=${encodeURIComponent(task.id)}`;
export default function Find() {
  const [query, setQuery] = createSignal('');
  const [rows, setRows] = createSignal<SearchRow[]>([]);
  const [error, setError] = createSignal('');
  createEffect(() => undefined, () => { void projects().then(async (items) => {
    const grouped = await Promise.all(items.map(async (project) => {
      const [taskRows, decisionRows, questionRows, releaseRows, attachmentRows] = await Promise.all([tasks(project), decisions(project), questions(project), releases(project), attachments(project)]);
      const taskByID = new Map(taskRows.map((row) => [row.id, row]));
      return [
        ...taskRows.map((row) => ({ id:row.id, project:project.name, title:row.title, kind:'Task', status:row.status, text:row.description, task:row, parentTask:row.parentId ? taskByID.get(row.parentId) : undefined })),
        ...decisionRows.map((row) => ({ id:row.id, project:project.name, title:row.title, kind:'Decision', status:row.status, text:`${row.context} ${row.decision} ${row.consequences}` })),
        ...questionRows.map((row) => ({ id:row.id, project:project.name, title:row.question, kind:'Question', status:row.status, text:row.context })),
        ...releaseRows.map((row) => ({ id:row.id, project:project.name, title:row.name, kind:'Release', status:row.status, text:row.versionTag })),
        ...attachmentRows.map((row) => ({ id:row.id, project:project.name, title:row.filename, kind:'Attachment', status:row.superseded ? 'superseded' : 'current', text:row.caption })),
      ];
    })); setRows(grouped.flat());
  }).catch((cause) => setError(cause instanceof Error ? cause.message : 'Could not search the ledger.')); });
  const matches = createMemo(() => { const term=query().trim().toLowerCase(); return term ? rows().filter((row) => `${row.id} ${row.project} ${row.title} ${row.status} ${row.text}`.toLowerCase().includes(term)) : []; });
  return <main class="page secondary-page"><Title>Find · Dyad</Title>
    <section class="page-heading"><div><h1>Find</h1><p>Search task, decision, question, and release records.</p></div></section>
    <label><span class="visually-hidden">Search ledger</span><input class="search-field" type="search" placeholder="Search IDs, titles, context, or status" value={query()} onInput={(event) => setQuery(event.currentTarget.value)} /></label>
    <Show when={error()}><p class="form-error" role="alert">{error()}</p></Show>
    <section class="data-list search-results" aria-label="Search results" aria-live="polite"><Show when={query().trim()} fallback={<p class="empty-message">Type to search {rows().length} records across registered projects.</p>}><Show when={matches().length} fallback={<p class="empty-message">No records match that search.</p>}><For each={matches()}>{(row) => <article class="data-row"><div class="search-result-main"><span class="mono-label">{row.id} · {row.project} · {row.kind}</span><h2>{row.title}</h2><p>{row.text}</p></div><div class="search-result-actions"><span class="status-tag">{row.status.replace('_',' ')}</span><Show when={row.task}><a class="record-action search-result-action" href={taskHref(row.task!)}>Open task</a></Show><Show when={row.parentTask}><a class="record-action search-result-action" href={taskHref(row.parentTask!)}>Open parent {row.parentTask!.id}</a></Show></div></article>}</For></Show></Show></section>
  </main>;
}
