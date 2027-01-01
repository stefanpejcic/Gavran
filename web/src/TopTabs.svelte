<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { router } from './lib/router.svelte';
  import { type Route, href } from './lib/route';
  import { session } from './lib/session.svelte';
  import { activeDbTab, activeServerTab, activeTableTab, dbTabs, serverTabs, tableTabs } from './lib/tabs';
  import { nav } from './lib/nav.svelte';

  let { route }: { route: Route } = $props();

  const t = $derived(i18n.t);
  // the tabs belong to the deepest level open: a table, a database or the server
  const level = $derived(route.table !== undefined && !route.sql ? 'table' : route.db !== undefined ? 'db' : 'top');
  const pg = $derived(nav.postgres);
  const tabs = $derived(
    level === 'table' ? tableTabs(route.db!, route.table!, pg, route.schema) : level === 'db' ? dbTabs(route.db!, pg) : serverTabs(pg, !!session.info?.embedded),
  );
  const active = $derived(level === 'table' ? activeTableTab(route) : level === 'db' ? activeDbTab(route) : activeServerTab(route));
  const prefix = $derived(level);

  function go(e: MouseEvent, to: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    router.go(to);
  }
</script>

<nav class="tabs" aria-label={level === 'table' ? t('crumbs.table') : level === 'db' ? t('crumbs.database') : t('server.title')} data-testid="top-tabs">
  {#each tabs as x (x.id)}
    <a href={href(x.route)} aria-current={x.id === active ? 'page' : undefined} onclick={(e) => go(e, x.route)} data-testid="{prefix}-tab-{x.id}">{t(`tabs.${pg && x.pgLabel ? x.pgLabel : x.id}`)}</a>
  {/each}
</nav>

<style>
  .tabs {
    display: flex;
    flex-wrap: wrap;
    gap: 2px;
    /* the tabs sit close to the top edge of the panel, inside the page's padding */
    margin-block: calc(-1 * var(--space-2)) var(--space-3);
    margin-inline: -0.25rem;
  }
  a {
    padding: 0.45rem 0.85rem;
    font-weight: 500;
    color: var(--color-text-muted);
    text-decoration: none;
    white-space: nowrap;
    border-radius: var(--radius);
    transition: background-color 0.15s ease;
  }
  a:hover {
    color: var(--color-text);
    background: var(--color-hover);
  }
  a[aria-current='page'] {
    color: var(--color-primary-text);
    background: var(--color-primary);
  }
  /* one row to swipe through instead of half a screen of tabs */
  @media (max-width: 48rem) {
    .tabs {
      flex-wrap: nowrap;
      overflow-x: auto;
      scrollbar-width: none;
    }
  }
</style>
