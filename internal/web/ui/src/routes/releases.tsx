import { Title } from '@solidjs/meta';
import { For, Show, createEffect, createMemo, createSignal } from 'solid-js';
import { createRelease, cutRelease, projects, releases, type Project, type ReleaseRecord } from '../data/api';

export default function Releases() {
  const [projectList, setProjectList] = createSignal<Project[]>([]);
  const [projectID, setProjectID] = createSignal('');
  const [rows, setRows] = createSignal<ReleaseRecord[]>([]);
  const [searchQuery, setSearchQuery] = createSignal('');
  const [adding, setAdding] = createSignal(false);
  const [name, setName] = createSignal('');
  const [version, setVersion] = createSignal('');
  const [error, setError] = createSignal('');
  const [busy, setBusy] = createSignal(false);
  const refresh = async () => { const list = await projects(); setProjectList(list); if (!projectID() && list[0]) setProjectID(list[0].id); };
  createEffect(() => undefined, () => { void refresh().catch((cause) => setError(String(cause))); });
  createEffect(() => projectList().find((item) => item.id === projectID()), (project) => { if (!project) return; void releases(project).then(setRows).catch((cause) => setError(cause instanceof Error ? cause.message : 'Could not load releases.')); });
  const project = () => projectList().find((item) => item.id === projectID());
  const visibleRows = createMemo(() => { const query = searchQuery().trim().toLowerCase(); return rows().filter((row) => !query || `${row.id} ${row.name} ${row.versionTag} ${row.status}`.toLowerCase().includes(query)); });
  const save = async (event: SubmitEvent) => { event.preventDefault(); const p=project(); if(!p) return; setBusy(true); try { await createRelease(p,name(),version()); setName(''); setVersion(''); setAdding(false); setRows(await releases(p)); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not create release.'); } finally { setBusy(false); } };
  const cut = async (row: ReleaseRecord, force: boolean) => { setBusy(true); setError(''); try { await cutRelease(row,force); const p=project(); if(p) setRows(await releases(p)); } catch(cause) { setError(cause instanceof Error ? cause.message : 'Could not cut release.'); } finally { setBusy(false); } };
  return <main class="page secondary-page"><Title>Releases · Dyad</Title>
    <section class="page-heading"><div><h1>Releases</h1><p>Plan a work set and cut it through Dyad’s question guard.</p></div><label class="project-filter"><span>Project</span><select value={projectID()} onChange={(e) => setProjectID(e.currentTarget.value)}><For each={projectList()}>{(p) => <option value={p.id}>{p.name}</option>}</For></select></label></section>
    <Show when={error()}><div class="queue-state error-state" role="alert"><p>{error()}</p><button class="text-action" onClick={() => setError('')}>Dismiss</button></div></Show>
    <div class="release-toolbar"><button class="primary-action" onClick={() => setAdding(!adding())}>＋ Declare milestone</button></div>
    <Show when={adding()}><form class="task-compose" onSubmit={save}><label>Name<input required value={name()} onInput={(e) => setName(e.currentTarget.value)} placeholder="Spring cleanup" /></label><label>Version tag<input value={version()} onInput={(e) => setVersion(e.currentTarget.value)} placeholder="v1.2.0" /></label><button class="primary-action" disabled={busy()}>Declare planned release</button></form></Show>
    <label class="page-search"><span class="visually-hidden">Search milestones by ID, name, version, or status</span><input class="search-field" type="search" placeholder="Search milestones" value={searchQuery()} onInput={(e) => setSearchQuery(e.currentTarget.value)} /></label>
    <section class="data-list" aria-label="Release milestones"><For each={visibleRows()}>{(row) => <article class="data-row"><div><span class="mono-label">{row.id} · {row.projectId}</span><h2>{row.name}</h2><p>{row.versionTag || 'No version tag'}</p></div><div class="release-actions"><span class={`status-tag ${row.status}`}>{row.status}</span><Show when={row.status === 'planned'}><button class="record-action" disabled={busy()} onClick={() => void cut(row,false)}>Cut release</button><button class="text-action" disabled={busy()} onClick={() => { if (window.confirm('Force this cut even if critical questions are open? Dyad will record the override.')) void cut(row,true); }}>Force cut…</button></Show></div></article>}</For><Show when={visibleRows().length === 0}><p class="empty-message">{searchQuery().trim() ? `No milestones match “${searchQuery().trim()}”.` : 'No milestones declared for this project yet.'}</p></Show></section>
  </main>;
}
