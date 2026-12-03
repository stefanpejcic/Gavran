<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { router } from './lib/router.svelte';
  import { routePath, type Route } from './lib/route';
  import { SERVER_TABS, activeDbTab, activeServerTab, dbTabs } from './lib/tabs';

  let { route }: { route: Route } = $props();

  const t = $derived(i18n.t);
  // inside a database the tabs are the database's, elsewhere the server's
  const inDb = $derived(route.db !== undefined);
  const tabs = $derived(inDb ? dbTabs(route.db!) : SERVER_TABS);
  const active = $derived(inDb ? activeDbTab(route) : activeServerTab(route));
  const prefix = $derived(inDb ? 'db' : 'top');

  function go(e: MouseEvent, to: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    router.go(to);
  }
</script>

<nav class="tabs" aria-label={inDb ? t('crumbs.database') : t('server.title')} data-testid="top-tabs">
  {#each tabs as x (x.id)}
    <a href={routePath(x.route)} aria-current={x.id === active ? 'page' : undefined} onclick={(e) => go(e, x.route)} data-testid="{prefix}-tab-{x.id}">{t(`tabs.${x.id}`)}</a>
  {/each}
</nav>

<style>
  .tabs {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    margin-block-end: var(--space-3);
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
