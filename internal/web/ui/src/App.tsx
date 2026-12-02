import { useLocation } from '@solidjs/router';
import { For, Loading, Show, createEffect, createSignal } from 'solid-js';
import { Router } from './router';
import { checkSession, projects, signIn } from './data/api';
import './App.css';

const destinations = [
  { label: 'Work', href: '/' },
  { label: 'Glance', href: '/glance' },
  { label: 'Find', href: '/find' },
  { label: 'Records', href: '/records' },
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
  const savedTheme = typeof localStorage === 'undefined' ? null : localStorage.getItem('dyad-theme');
  const [theme, setTheme] = createSignal<'system' | 'light' | 'dark'>(savedTheme === 'light' || savedTheme === 'dark' ? savedTheme : 'system');
  createEffect(() => theme(), (selectedTheme) => {
    document.documentElement.dataset.theme = selectedTheme;
    if (selectedTheme === 'system') localStorage.removeItem('dyad-theme');
    else localStorage.setItem('dyad-theme', selectedTheme);
  });
  const cycleTheme = () => setTheme((current) => current === 'system' ? 'dark' : current === 'dark' ? 'light' : 'system');
  const themeControl = () => <button class="theme-control" type="button" onClick={cycleTheme} aria-label={`Theme: ${theme()}. Activate to change theme.`}>Theme · {theme()}</button>;
  const [authenticated, setAuthenticated] = createSignal(false);
  const [checking, setChecking] = createSignal(true);
  const [code, setCode] = createSignal(typeof window === 'undefined' ? '' : new URLSearchParams(window.location.search).get('access_code') ?? '');
  const [loginError, setLoginError] = createSignal('');
  const [submitting, setSubmitting] = createSignal(false);
  createEffect(() => undefined, () => { void checkSession().then(() => setAuthenticated(true)).catch(() => {}).finally(() => setChecking(false)); });
  const login = async (event: SubmitEvent) => {
    event.preventDefault(); setSubmitting(true); setLoginError('');
    try { await signIn(code()); await projects(); setAuthenticated(true); }
    catch { setLoginError('That code did not open this Dyad session. Check the terminal and try again.'); }
    finally { setSubmitting(false); }
  };
  return (
    <Router>
      {(props) => (
        <Show when={!checking()} fallback={<main class="access-screen" role="status">Opening your ledger…</main>}>
        <Show when={authenticated()} fallback={
          <main class="access-screen">
            <form class="access-card" onSubmit={login}>
              <h1>Open Dyad</h1>
              <p>Enter the one-run access code printed in the terminal that started this server.</p>
              <label for="access-code">Access code</label>
              <input id="access-code" type="password" autocomplete="current-password" required value={code()} onInput={(event) => setCode(event.currentTarget.value)} />
              <Show when={loginError()}><p class="form-error" role="alert">{loginError()}</p></Show>
              <button class="primary-action" type="submit" disabled={submitting()}>{submitting() ? 'Opening…' : 'Open ledger'}</button>
            </form>
          </main>
        }>
        <div class="application-shell">
          <aside class="desktop-rail">
            <a class="wordmark" href="/" aria-label="Dyad home">DYAD<span aria-hidden="true">.</span></a>
            <p class="rail-caption">Work ledger</p>
            <PrimaryNavigation />
            <div class="rail-footer"><span class="connection-dot" aria-hidden="true" /><span>Live ledger · this device</span></div>
          </aside>
          <div class="application-column">
            <header class="mobile-topbar">
              <a class="wordmark" href="/" aria-label="Dyad home">DYAD<span aria-hidden="true">.</span></a>
              <div class="topbar-tools">{themeControl()}<span class="sample-indicator"><span class="connection-dot" aria-hidden="true" />Live ledger</span></div>
            </header>
            <header class="desktop-topbar">
              <div class="breadcrumbs"><span>Dyad</span><span aria-hidden="true">/</span><span>All projects</span></div>
              <div class="topbar-tools">{themeControl()}<span class="sample-indicator"><span class="connection-dot" aria-hidden="true" />All projects</span></div>
            </header>
            <div class="route-outlet">
              <Loading fallback={<div class="route-loading" role="status">Opening the ledger…</div>}>
                {props.children}
              </Loading>
            </div>
          </div>
          <div class="mobile-navigation-wrap"><PrimaryNavigation compact /></div>
        </div>
        </Show>
        </Show>
      )}
    </Router>
  );
}
