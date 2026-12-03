<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { router } from './lib/router.svelte';
  import { routePath, type Route } from './lib/route';
  import { SERVER_TABS, activeServerTab } from './lib/tabs';

  let { route }: { route: Route } = $props();

  const t = $derived(i18n.t);
  const active = $derived(activeServerTab(route));

  function go(e: MouseEvent, to: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    router.go(to);
  }
</script>

<nav class="tabs" aria-label={t('server.title')} data-testid="top-tabs">
  {#each SERVER_TABS as x (x.id)}
    <a href={routePath(x.route)} aria-current={x.id === active ? 'page' : undefined} onclick={(e) => go(e, x.route)} data-testid="top-tab-{x.id}">{t(`tabs.${x.id}`)}</a>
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
