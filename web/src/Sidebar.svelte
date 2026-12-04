<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { router } from './lib/router.svelte';
  import { type Route, href } from './lib/route';
  import { applySidebar, clampSidebar, loadSidebar, saveSidebar, SIDEBAR_LIMITS } from './lib/resize';
  import Resizer from './Resizer.svelte';

  const t = $derived(i18n.t);
  const route = $derived(router.route);
  let filter = $state('');

  const needle = $derived(filter.trim().toLowerCase());
  const databases = $derived((nav.databases ?? []).filter((d) => d.name.toLowerCase().includes(needle)));
  const tables = $derived(
    route.db ? (nav.tablesOf(route.db) ?? []).filter((x) => x.name.toLowerCase().includes(needle)) : [],
  );

  // the filter applies to what is shown, so start fresh when switching levels
  let lastDb: string | undefined;
  $effect(() => {
    if (route.db !== lastDb) {
      lastDb = route.db;
      filter = '';
    }
  });

  let el = $state<HTMLElement>();
  let width = $state<number | null>(loadSidebar());
  $effect(() => applySidebar(width));

  function resize(px: number, done: boolean) {
    width = clampSidebar(px);
    if (done) saveSidebar(width);
  }

  // a double click on the border goes back to the default width
  function resetWidth() {
    width = null;
    saveSidebar(null);
  }

  function open(e: MouseEvent, r: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    router.go(r);
  }
</script>

<nav class="sidebar" aria-label={t('nav.label')} bind:this={el}>
  <Resizer
    label={t('nav.resize')}
    testid="resize-sidebar"
    min={SIDEBAR_LIMITS[0]}
    max={SIDEBAR_LIMITS[1]}
    start={() => width ?? el?.getBoundingClientRect().width ?? 256}
    onresize={resize}
    onreset={resetWidth}
  />
  <div class="top">
    <a
      class="sql-link"
      class:active={route.sql}
      href={href({ sql: true, db: route.db })}
      onclick={(e) => open(e, { sql: true, db: route.db })}
      data-testid="nav-sql"
    >
      <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M5 5L2 8l3 3M11 5l3 3-3 3M9.5 3l-3 10" /></svg>
      {t('sql.open_editor')}
    </a>
    <a class="sql-link" class:active={!!route.server} href={href({ server: 'overview' })} onclick={(e) => open(e, { server: 'overview' })} data-testid="nav-server">
      <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M2.5 3h11v4h-11zM2.5 9h11v4h-11zM5 5h.01M5 11h.01" /></svg>
      {t('server.title')}
    </a>
    <input
      class="input"
      type="search"
      bind:value={filter}
      placeholder={route.db ? t('nav.filter_tables') : t('nav.filter_databases')}
      aria-label={route.db ? t('nav.filter_tables') : t('nav.filter_databases')}
      data-testid="nav-filter"
    />
  </div>
  <ul data-testid={route.db ? 'nav-tables' : 'nav-databases'}>
    {#if route.db}
      {#each tables as tb (`${tb.schema ?? ''}.${tb.name}`)}
        {@const here = route.table === tb.name && (route.schema ?? 'public') === (tb.schema ?? 'public')}
        <li>
          <a
            href={href({ db: route.db, table: tb.name, schema: tb.schema })}
            class:active={here}
            aria-current={here ? 'page' : undefined}
            onclick={(e) => open(e, { db: route.db, table: tb.name, schema: tb.schema })}
            title={tb.name}
          >
            <svg class="icon" viewBox="0 0 16 16" aria-hidden="true">
              {#if tb.view}
                <path d="M1.5 8s2.5-4.5 6.5-4.5S14.5 8 14.5 8s-2.5 4.5-6.5 4.5S1.5 8 1.5 8z" /><circle cx="8" cy="8" r="2" />
              {:else}
                <rect x="2" y="3" width="12" height="10" rx="1" /><path d="M2 6.5h12M6 6.5V13" />
              {/if}
            </svg>
            <!-- a PostgreSQL table outside public shows its schema in front -->
            <span>{#if tb.schema && tb.schema !== 'public'}<span class="nsp">{tb.schema}.</span>{/if}{tb.name}</span>
          </a>
        </li>
      {/each}
    {:else}
      {#each databases as d (d.name)}
        <li>
          <a href={href({ db: d.name })} onclick={(e) => open(e, { db: d.name })} title={d.name}>
            <svg class="icon" viewBox="0 0 16 16" aria-hidden="true">
              <ellipse cx="8" cy="3.5" rx="5.5" ry="2" /><path d="M2.5 3.5v9c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2v-9M2.5 8c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2" />
            </svg>
            <span>{d.name}</span>
          </a>
        </li>
      {/each}
    {/if}
  </ul>
  <!-- at the bottom, so opening a database does not move the links above -->
  {#if route.db}
    <div class="bottom">
      <a class="back" href={href({ server: 'databases' })} onclick={(e) => open(e, { server: 'databases' })} data-testid="nav-back">
        <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M10 3L5 8l5 5" /></svg>
        {t('nav.all_databases')}
      </a>
    </div>
  {/if}
</nav>

<style>
  .nsp {
    color: var(--color-text-muted);
  }
  .sql-link {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    padding: 0.35rem 0.5rem;
    color: var(--color-text);
    text-decoration: none;
    border-radius: var(--radius);
  }
  .sql-link:hover {
    background: var(--color-hover);
  }
  .sql-link.active {
    color: var(--color-accent);
    background: color-mix(in srgb, var(--color-accent) 10%, transparent);
  }
  .sidebar {
    position: relative;
    display: flex;
    flex-direction: column;
    min-block-size: 0;
    border-inline-end: 1px solid var(--color-border);
    background: var(--color-surface-raised);
  }
  .top {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-3);
    border-block-end: 1px solid var(--color-border);
  }
  .bottom {
    flex: none;
    padding: var(--space-2);
    border-block-start: 1px solid var(--color-border);
  }
  .back {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    padding: 0.35rem 0.5rem;
    color: var(--color-text);
    text-decoration: none;
    border-radius: var(--radius);
  }
  .back:hover {
    background: var(--color-hover);
  }
  ul {
    flex: 1;
    margin: 0;
    padding: var(--space-2);
    overflow-y: auto;
    list-style: none;
  }
  li a {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    padding-block: 0.3rem;
    padding-inline: var(--space-2);
    color: var(--color-text);
    text-decoration: none;
    border-radius: var(--radius);
  }
  li a span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  li a .icon {
    flex: none;
    color: var(--color-text-muted);
  }
  li a:hover {
    background: var(--color-hover);
  }
  li a.active {
    color: var(--color-accent);
    background: color-mix(in srgb, var(--color-accent) 12%, transparent);
  }
</style>
