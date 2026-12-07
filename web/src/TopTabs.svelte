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
    gap: var(--space-1);
    /* the tabs sit close under the header, inside the page's top padding */
    margin-block: calc(var(--space-2) - var(--space-4)) var(--space-3);
    border-block-end: 1px solid var(--color-border);
  }
  a {
    padding: var(--space-1) var(--space-3);
    color: var(--color-text-muted);
    text-decoration: none;
    border-block-end: 2px solid transparent;
    white-space: nowrap;
  }
  a:hover {
    color: var(--color-text);
  }
  a[aria-current='page'] {
    color: var(--color-text);
    border-block-end-color: var(--color-accent);
  }
</style>
