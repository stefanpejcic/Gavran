<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { router } from './lib/router.svelte';
  import { routePath, type Route } from './lib/route';
  import { session } from './lib/session.svelte';

  let { route }: { route: Route } = $props();

  const t = $derived(i18n.t);
  const server = $derived(session.info?.server ?? '');

  function go(e: MouseEvent, to: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    router.go(to);
  }
</script>

<nav class="crumbs" aria-label={t('crumbs.label')} data-testid="breadcrumb">
  <span>{t('crumbs.server')}: <a href="/" onclick={(e) => go(e, {})}>{server}</a></span>
  {#if route.db !== undefined}
    <span aria-hidden="true">»</span>
    <span>{t('crumbs.database')}: <a href={routePath({ db: route.db })} onclick={(e) => go(e, { db: route.db })}>{route.db}</a></span>
  {/if}
  {#if route.db !== undefined && route.table !== undefined}
    <span aria-hidden="true">»</span>
    <span>{t('crumbs.table')}: <a href={routePath({ db: route.db, table: route.table })} onclick={(e) => go(e, { db: route.db, table: route.table })}>{route.table}</a></span>
  {/if}
</nav>

<style>
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    margin-block-end: var(--space-2);
    font-size: 0.85rem;
    color: var(--color-text-muted);
    overflow-wrap: anywhere;
  }
  a {
    color: var(--color-link);
  }
</style>
