import { Title } from '@solidjs/meta';
import { For } from 'solid-js';
import { sampleReleases } from '../data/ledger';

export default function Releases() {
  return (
    <main class="page secondary-page">
      <Title>Releases · Dyad</Title>
      <section class="page-heading">
        <div><h1>Releases</h1><p>Milestones and their current work sets.</p></div>
        <span class="sample-label">Illustrative records</span>
      </section>
      <section class="data-list" aria-label="Release milestones">
        <For each={sampleReleases}>
          {(release) => (
            <article class="data-row">
              <div>
                <span class="mono-label">{release.id} · {release.project} · {release.version}</span>
                <h2>{release.summary}</h2>
              </div>
              <span class="status-tag">{release.status}</span>
            </article>
          )}
        </For>
      </section>
    </main>
  );
}
