<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { router } from './lib/router.svelte';
  import { type Route, href } from './lib/route';

  let { menuOpen, ontoggle }: { menuOpen: boolean; ontoggle: () => void } = $props();
  const t = $derived(i18n.t);
  const route = $derived(router.route);

  function go(e: MouseEvent, to: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    if (menuOpen) ontoggle();
    router.go(to);
  }
</script>

<!-- phones only, what the thumb needs most -->
<nav class="dock on-dark" aria-label={t('nav.menu')} data-testid="dock">
  <a href={href({ server: 'databases' })} aria-current={route.server === 'databases' ? 'page' : undefined} onclick={(e) => go(e, { server: 'databases' })} data-testid="dock-databases">
    <svg class="icon" viewBox="0 0 16 16" aria-hidden="true">
      <ellipse cx="8" cy="3.5" rx="5.5" ry="2" /><path d="M2.5 3.5v9c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2v-9M2.5 8c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2" />
    </svg>
    {t('db.list_title')}
  </a>
  <a href={href({ sql: true, db: route.db })} aria-current={route.sql ? 'page' : undefined} onclick={(e) => go(e, { sql: true, db: route.db })} data-testid="dock-sql">
    <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M5 5L2 8l3 3M11 5l3 3-3 3M9.5 3l-3 10" /></svg>
    {t('tabs.sql')}
  </a>
  <a href={href({ server: 'overview' })} aria-current={route.server === 'overview' ? 'page' : undefined} onclick={(e) => go(e, { server: 'overview' })} data-testid="dock-server">
    <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M2.5 3h11v4h-11zM2.5 9h11v4h-11zM5 5h.01M5 11h.01" /></svg>
    {t('server.title')}
  </a>
  <button type="button" aria-expanded={menuOpen} onclick={ontoggle} data-testid="dock-menu">
    <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M2.5 4h11M2.5 8h11M2.5 12h7" /></svg>
    {t('nav.menu')}
  </button>
</nav>

<style>
  .dock {
    display: none;
  }
  @media (max-width: 48rem) {
    .dock {
      position: fixed;
      z-index: 30;
      inset: auto 12px calc(12px + env(safe-area-inset-bottom));
      display: flex;
      padding: 6px;
      background: rgb(20 20 20 / 0.94);
      border-radius: 20px;
      box-shadow:
        inset 0 0 0 1px rgb(255 255 255 / 0.09),
        0 16px 40px rgb(0 0 0 / 0.45);
    }
    a,
    button {
      flex: 1;
      display: grid;
      justify-items: center;
      gap: 3px;
      min-inline-size: 0;
      padding: 7px 0;
      overflow: hidden;
      font: 500 11px/16px var(--font-sans);
      color: #b3b3b3;
      text-decoration: none;
      background: none;
      border: none;
      border-radius: 14px;
      cursor: pointer;
    }
    [aria-current='page'],
    [aria-expanded='true'] {
      color: #fff;
      background: #2a2a2a;
    }
    .icon {
      inline-size: 21px;
      block-size: 21px;
      stroke-width: 1.3;
    }
    a:focus-visible,
    button:focus-visible {
      outline-offset: -2px;
    }
  }
</style>
