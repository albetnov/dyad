import { Title } from '@solidjs/meta';
import { For, Show, createEffect, createSignal } from 'solid-js';
import { projects, tasks, updateProject, type Project } from '../data/api';

export default function Glance() {
  const [rows, setRows] = createSignal<Project[]>([]);
  const [counts, setCounts] = createSignal<Record<string, { open: number; active: number; held: number }>>({});
  const [editing, setEditing] = createSignal('');
  const [description, setDescription] = createSignal('');
  const [error, setError] = createSignal('');
  const refresh = async () => { try { const list = await projects(); setRows(list); const data = await Promise.all(list.map(async (project) => [project.id, await tasks(project)] as const)); setCounts(Object.fromEntries(data.map(([id, items]) => [id, { open:items.filter((t) => !['done','cancelled'].includes(t.status)).length, active:items.filter((t) => t.status === 'in_progress').length, held:items.filter((t) => t.status === 'blocked').length }]))); } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not load projects.'); } };
  createEffect(() => undefined, () => { void refresh(); });
  const save = async (project: Project) => { try { await updateProject(project, description()); setEditing(''); await refresh(); } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not update project.'); } };
  return <main class="page secondary-page"><Title>Glance · Dyad</Title>
    <section class="page-heading"><div><h1>Glance</h1><p>Every registered project, including the quiet ones.</p></div></section>
    <Show when={error()}><p class="form-error" role="alert">{error()}</p></Show>
    <section class="data-list" aria-label="Registered projects"><For each={rows()}>{(project) => <article class="data-row project-row"><div><span class="mono-label">{project.id} · {project.rootPath}</span><h2>{project.name}</h2><p>{counts()[project.id]?.active ?? '—'} active · {counts()[project.id]?.held ?? '—'} blocked · {counts()[project.id]?.open ?? '—'} open</p>
      <Show when={editing() === project.id} fallback={<Show when={project.description}><p class="project-description">{project.description}</p></Show>}><form class="project-edit" onSubmit={(e) => { e.preventDefault(); void save(project); }}><label class="visually-hidden" for={`description-${project.id}`}>Project description</label><textarea id={`description-${project.id}`} rows={4} value={description()} onInput={(e) => setDescription(e.currentTarget.value)} placeholder="What is this project for?" /><div class="inline-actions"><button class="primary-action" type="submit">Save overview</button><button class="text-action" type="button" onClick={() => setEditing('')}>Cancel</button></div></form></Show>
    </div><button class="text-action" onClick={() => { setEditing(project.id); setDescription(project.description); }}>{editing() === project.id ? 'Editing…' : 'Edit overview'}</button></article>}</For><Show when={rows().length === 0}><p class="empty-message">No registered projects yet. Run <code>dyad register</code> in a repository.</p></Show></section>
  </main>;
}
