import { Title } from '@solidjs/meta';
import { For, Show, createMemo, createSignal } from 'solid-js';
import { sampleTasks, type TaskRecord, type TaskStatus } from '../data/ledger';

type QueueFilter = 'all' | TaskStatus;
type PreviewState = 'ready' | 'loading' | 'empty' | 'error';

const filters: { label: string; value: QueueFilter }[] = [
  { label: 'All open', value: 'all' },
  { label: 'In progress', value: 'in_progress' },
  { label: 'Awaiting review', value: 'awaiting_review' },
  { label: 'Blocked', value: 'blocked' },
  { label: 'Unassigned', value: 'unassigned' },
];

const initialPreviewState = (): PreviewState => {
  if (typeof window === 'undefined') return 'ready';
  const value = new URLSearchParams(window.location.search).get('preview');
  return value === 'loading' || value === 'empty' || value === 'error' ? value : 'ready';
};

const statusLabel: Record<TaskStatus, string> = {
  in_progress: 'In progress',
  awaiting_review: 'Awaiting review',
  blocked: 'Blocked',
  unassigned: 'Unassigned',
};

const statusClass: Record<TaskStatus, string> = {
  in_progress: 'in-progress',
  awaiting_review: 'awaiting-review',
  blocked: 'blocked',
  unassigned: 'unassigned',
};

export default function Home() {
  const [filter, setFilter] = createSignal<QueueFilter>('all');
  const [project, setProject] = createSignal('All projects');
  const [selectedTask, setSelectedTask] = createSignal<TaskRecord | undefined>(sampleTasks[0]);
  const [mobileDetailOpen, setMobileDetailOpen] = createSignal(false);
  const [state, setState] = createSignal<PreviewState>(initialPreviewState());

  const visibleTasks = createMemo(() =>
    sampleTasks.filter((task) => {
      const matchesProject = project() === 'All projects' || task.project === project();
      const matchesFilter = filter() === 'all' || task.status === filter();
      return matchesProject && matchesFilter;
    }),
  );

  const clearFilters = () => {
    setFilter('all');
    setProject('All projects');
  };

  return (
    <main class="page">
      <Title>Work · Dyad</Title>
      <section class="page-heading">
        <div>
          <h1>Work</h1>
          <p>Tasks across the projects registered on this machine.</p>
        </div>
        <span class="sample-label">Illustrative records</span>
      </section>

      <section class="task-toolbar" aria-label="Task filters">
        <div class="filter-list" role="group" aria-label="Filter by status">
          <For each={filters}>
            {(item) => (
              <button
                type="button"
                class="filter-button"
                aria-pressed={filter() === item.value ? 'true' : 'false'}
                onClick={() => setFilter(item.value)}
              >
                {item.label}
              </button>
            )}
          </For>
        </div>
        <label class="mobile-status-filter">
          <span>Status</span>
          <select
            aria-label="Filter tasks by status"
            value={filter()}
            onChange={(event) => setFilter(event.currentTarget.value as QueueFilter)}
          >
            <For each={filters}>{(item) => <option value={item.value}>{item.label}</option>}</For>
          </select>
        </label>
        <label class="project-filter">
          <span>Project</span>
          <select
            aria-label="Filter tasks by project"
            value={project()}
            onChange={(event) => setProject(event.currentTarget.value)}
          >
            <option>All projects</option>
            <option>Atlas API</option>
            <option>Dyad</option>
            <option>Northstar CLI</option>
          </select>
        </label>
      </section>

      <div class={['work-grid', { 'has-open-record': mobileDetailOpen() }]}>
        <section class="queue-pane" aria-labelledby="queue-heading">
          <header class="pane-heading">
            <h2 id="queue-heading">Active queue</h2>
            <span class="record-count" aria-live="polite">{visibleTasks().length} records</span>
          </header>

          <Show when={state() === 'loading'}>
            <div class="skeleton-list" aria-label="Loading tasks" role="status">
              <For each={[1, 2, 3, 4]}>
                {() => <div class="skeleton-row"><span class="skeleton-line short" /><span class="skeleton-line long" /><span class="skeleton-line medium" /></div>}
              </For>
            </div>
          </Show>

          <Show when={state() === 'error'}>
            <div class="queue-state" role="alert">
              <h3>Could not load this queue</h3>
              <p>This preview is not connected to a Dyad server yet. Return to sample records, or connect the API in the next step.</p>
              <button class="text-action" type="button" onClick={() => setState('ready')}>Show sample records</button>
            </div>
          </Show>

          <Show when={state() === 'empty' || (state() === 'ready' && visibleTasks().length === 0)}>
            <div class="queue-state">
              <h3>No tasks match these filters</h3>
              <p>Clear the project and status filters to see the full sample queue.</p>
              <button class="text-action" type="button" onClick={clearFilters}>Clear filters</button>
            </div>
          </Show>

          <Show when={state() === 'ready' && visibleTasks().length > 0}>
            <div class="queue-list" role="list" aria-label="Open tasks">
              <For each={visibleTasks()}>
                {(task) => (
                  <button
                    type="button"
                    role="listitem"
                    class={['queue-item', { selected: selectedTask()?.id === task.id }]}
                    aria-pressed={selectedTask()?.id === task.id ? 'true' : 'false'}
                    aria-label={`${task.id}: ${task.title}, ${statusLabel[task.status]}`}
                    onClick={() => {
                      setSelectedTask(task);
                      setMobileDetailOpen(true);
                    }}
                  >
                    <span class="queue-item-top">
                      <span class="record-id">{task.id}</span>
                      <span class={`status-tag ${statusClass[task.status]}`}>{statusLabel[task.status]}</span>
                    </span>
                    <span class="queue-item-title">{task.title}</span>
                    <span class="queue-item-meta"><span>{task.project}</span><span>{task.updated}</span></span>
                  </button>
                )}
              </For>
            </div>
          </Show>
        </section>

        <aside class={['record-pane', { 'is-open': mobileDetailOpen() }]} aria-label="Selected task details">
          <Show when={state() === 'loading'} fallback={
          <Show when={selectedTask()} fallback={
            <div class="empty-detail"><h2>Select a task</h2><p>Choose a row to review its summary and execution context.</p></div>
          }>
            {(task) => (
              <article class="record-content">
                <button class="mobile-back" type="button" onClick={() => setMobileDetailOpen(false)}>Back to work queue</button>
                <div class="record-topline">
                  <span class="record-id">{task().id}</span>
                  <span class={`status-tag ${statusClass[task().status]}`}>{statusLabel[task().status]}</span>
                  <span class="project-name">{task().project}</span>
                </div>
                <h2>{task().title}</h2>
                <p class="record-summary">{task().summary}</p>
                <div class="detail-meta">
                  <span>Claim label: <strong>{task().claimedBy}</strong></span>
                  <span>Self-reported</span>
                  <span>{task().updated}</span>
                </div>
                <div class="record-actions" aria-label="Task actions">
                  <button class="record-action" type="button" disabled aria-describedby="server-action-note">Edit task</button>
                  <button class="record-action" type="button" disabled aria-describedby="server-action-note">Change status</button>
                  <span id="server-action-note">Connect the local Dyad server to enable writes.</span>
                </div>

                <section class="detail-section">
                  <h3>Acceptance criteria</h3>
                  <ul class="criteria-list">
                    <For each={task().criteria}>
                      {(criterion) => <li class="criteria-row"><span class={['criterion-state', { open: !criterion.done }]}>{criterion.done ? 'Met' : 'Open'}</span><span>{criterion.text}</span></li>}
                    </For>
                  </ul>
                </section>

                <section class="detail-section">
                  <h3>Relevant decisions</h3>
                  <ul class="linked-list">
                    <For each={task().decisions}>
                      {(decision) => <li class="linked-record"><div><span>{decision.id}</span><p>{decision.title}</p></div><span class="linked-status">Accepted</span></li>}
                    </For>
                    <Show when={task().decisions.length === 0}><li class="criteria-row">No decisions linked.</li></Show>
                  </ul>
                </section>

                <section class="detail-section">
                  <h3>Open questions</h3>
                  <ul class="linked-list">
                    <For each={task().questions}>
                      {(question) => <li class="linked-record"><div><span>{question.id}</span><p>{question.title}</p></div><span class="linked-status">{question.priority}</span></li>}
                    </For>
                    <Show when={task().questions.length === 0}><li class="criteria-row">No open questions linked.</li></Show>
                  </ul>
                </section>

                <p class="scaffold-note">This is sample data. Changes will be saved to the ledger when the local server is connected.</p>
              </article>
            )}
          </Show>
          }>
            <div class="empty-detail" role="status"><h2>Loading task details</h2><p>Waiting for the ledger response.</p></div>
          </Show>
        </aside>
      </div>
    </main>
  );
}
