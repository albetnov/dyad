import { Title } from '@solidjs/meta';
import { For } from 'solid-js';
import { sampleProjects } from '../data/ledger';

export default function Glance() {
  return (
    <main class="page secondary-page">
      <Title>Glance · Dyad</Title>
      <section class="page-heading">
        <div><h1>Glance</h1><p>Project activity across the registered ledger.</p></div>
        <span class="sample-label">Illustrative records</span>
      </section>
      <section class="data-list" aria-label="Registered projects">
        <For each={sampleProjects}>
          {(project) => (
            <article class="data-row">
              <div>
                <h2>{project.name}</h2>
                <p>{project.active} active · {project.held} held · {project.open} open</p>
              </div>
              <span class="mono-label">{project.updated}</span>
            </article>
          )}
        </For>
      </section>
    </main>
  );
}
