import { useLocation } from '@solidjs/router';
import { For, Loading } from 'solid-js';
import { Router } from './router';
import './App.css';

const destinations = [
  { label: 'Work', href: '/' },
  { label: 'Glance', href: '/glance' },
  { label: 'Find', href: '/find' },
  { label: 'Releases', href: '/releases' },
];

function PrimaryNavigation(props: { compact?: boolean }) {
  const location = useLocation();
  return (
    <nav aria-label="Primary navigation" class={['primary-navigation', { compact: props.compact === true }]}>
      <For each={destinations}>
        {(item) => (
          <a href={item.href} aria-current={location.pathname === item.href ? 'page' : undefined} class={['navigation-link', { active: location.pathname === item.href }]}>
            {item.label}
          </a>
        )}
      </For>
    </nav>
  );
}

export default function App() {
  return (
    <Router>
      {(props) => (
        <div class="application-shell">
          <aside class="desktop-rail">
            <a class="wordmark" href="/" aria-label="Dyad home">DYAD<span aria-hidden="true">.</span></a>
            <p class="rail-caption">Work ledger</p>
            <PrimaryNavigation />
            <div class="rail-footer"><span class="connection-dot" aria-hidden="true" /><span>Sample ledger</span></div>
          </aside>
          <div class="application-column">
            <header class="mobile-topbar">
              <a class="wordmark" href="/" aria-label="Dyad home">DYAD<span aria-hidden="true">.</span></a>
              <span class="sample-indicator"><span class="connection-dot" aria-hidden="true" />Sample data</span>
            </header>
            <header class="desktop-topbar">
              <div class="breadcrumbs"><span>Dyad</span><span aria-hidden="true">/</span><span>All projects</span></div>
              <span class="sample-indicator"><span class="connection-dot" aria-hidden="true" />Illustrative data</span>
            </header>
            <div class="route-outlet">
              <Loading fallback={<div class="route-loading" role="status">Opening the ledger…</div>}>
                {props.children}
              </Loading>
            </div>
          </div>
          <div class="mobile-navigation-wrap"><PrimaryNavigation compact /></div>
        </div>
      )}
    </Router>
  );
}
