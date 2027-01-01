<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { router } from './lib/router.svelte';
  import { type Route, href } from './lib/route';
  import { session } from './lib/session.svelte';

  let { route }: { route: Route } = $props();

  const t = $derived(i18n.t);

  function go(e: MouseEvent, to: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    router.go(to);
  }
</script>

<nav class="crumbs" aria-label={t('crumbs.label')} data-testid="breadcrumb">
  <span>{t('crumbs.server')}: <a href={href({})} onclick={(e) => go(e, {})}>{session.info?.server ?? ''}</a></span>
  {#if route.db !== undefined}
    <span class="sep" aria-hidden="true">»</span>
    <span>{t('crumbs.database')}: <a href={href({ db: route.db })} onclick={(e) => go(e, { db: route.db })}>{route.db}</a></span>
  {/if}
  {#if route.db !== undefined && route.table !== undefined}
    <span class="sep" aria-hidden="true">»</span>
    <span>{t('crumbs.table')}: <a href={href({ db: route.db, table: route.table })} onclick={(e) => go(e, { db: route.db, table: route.table })}>{route.table}</a></span>
  {/if}
</nav>

<style>
  .crumbs {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-inline-size: 0;
    overflow: hidden;
    color: var(--color-text-muted);
    white-space: nowrap;
  }
  span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sep {
    flex: none;
  }
  a {
    font-weight: 500;
    color: var(--color-text);
    text-decoration: none;
  }
  a:hover {
    text-decoration: underline;
    text-underline-offset: 4px;
  }
</style>
