import { Title } from '@solidjs/meta';
import { For, Show, createMemo, createSignal } from 'solid-js';
import { sampleTasks } from '../data/ledger';

export default function Find() {
  const [query, setQuery] = createSignal('');
  const matches = createMemo(() => {
    const term = query().trim().toLowerCase();
    if (!term) return [];
    return sampleTasks.filter((task) =>
      [task.id, task.title, task.project, task.summary]
        .join(' ')
        .toLowerCase()
        .includes(term),
    );
  });

  return (
    <main class="page secondary-page">
      <Title>Find · Dyad</Title>
      <section class="page-heading">
        <div><h1>Find</h1><p>Search records across the registered projects.</p></div>
        <span class="sample-label">Illustrative records</span>
      </section>
      <label>
        <span class="visually-hidden">Search tasks</span>
        <input
          class="search-field"
          type="search"
          placeholder="Search task IDs, titles, or projects"
          value={query()}
          onInput={(event) => setQuery(event.currentTarget.value)}
        />
      </label>
      <section class="data-list" aria-label="Search results" aria-live="polite">
        <Show when={query().trim().length > 0} fallback={<p class="empty-message">Enter a term to search the sample ledger.</p>}>
          <Show when={matches().length > 0} fallback={<p class="empty-message">No sample records match that search.</p>}>
            <For each={matches()}>
              {(task) => (
                <article class="data-row">
                  <div>
                    <span class="mono-label">{task.id} · {task.project}</span>
                    <h2>{task.title}</h2>
                  </div>
                  <span class="status-tag">{task.status.replace('_', ' ')}</span>
                </article>
              )}
            </For>
          </Show>
        </Show>
      </section>
    </main>
  );
}
