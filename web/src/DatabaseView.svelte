<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { notice } from './lib/notice.svelte';
  import { dialog } from './lib/dialog.svelte';
  import { router } from './lib/router.svelte';
  import { type Route, href } from './lib/route';
  import { errorMessage } from './lib/errors';
  import { formatBytes, formatCount } from './lib/format';
  import { dropDatabaseSQL } from './lib/sql';
  import CreateTableForm from './CreateTableForm.svelte';
  import ViewForm from './ViewForm.svelte';
  import RoutineList from './RoutineList.svelte';
  import SearchForm from './SearchForm.svelte';
  import CopyDatabaseForm from './CopyDatabaseForm.svelte';
  import TriggerList from './TriggerList.svelte';
  import EventList from './EventList.svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { tablePath } from './lib/table';
  import ExportForm from './ExportForm.svelte';
  import ImportForm from './ImportForm.svelte';
  import PrivilegeHolders from './PrivilegeHolders.svelte';

  let { db, tab = 'structure' }: { db: string; tab?: string } = $props();

  const t = $derived(i18n.t);
  const tables = $derived(nav.tablesOf(db));
  let creating = $state(false);
  let creatingView = $state(false);
  let copying = $state<'copy' | 'rename' | null>(null);
  const selected = new SvelteSet<string>();
  const baseTables = $derived((tables ?? []).filter((x) => !x.view).map((x) => x.name));
  let maintenance = $state<{ sql: string; results: { table: string; op: string; type: string; message: string }[] } | null>(null);
  let maintaining = $state(false);

  function toggleAll(on: boolean) {
    selected.clear();
    if (on) for (const n of baseTables) selected.add(n);
  }

  async function maintain(op: string) {
    maintaining = true;
    try {
      maintenance = await api('POST', `/api/databases/${encodeURIComponent(db)}/maintenance`, { op, tables: [...selected] });
    } catch (err) {
      notice.show({ kind: 'error', text: errorMessage(t, err) });
    } finally {
      maintaining = false;
    }
  }

  // the links each table row carries, as on phpMyAdmin's structure page
  const ROW_LINKS = ['browse', 'structure', 'search', 'insert'];

  function follow(e: MouseEvent, to: Route) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    router.go(to);
  }

  async function emptyTable(name: string, schema?: string) {
    try {
      const ran = await applyDDL(`${tablePath(db, name, schema)}/truncate`, {}, { title: t('structure.truncate_title', { name }), confirm: t('table.empty'), danger: true }, t('structure.truncated'));
      if (ran !== null) void nav.loadTables(db);
    } catch (err) {
      notice.show({ kind: 'error', text: errorMessage(t, err) });
    }
  }

  async function dropTable(name: string, view: boolean, schema?: string) {
    try {
      const ran = await applyDDL(
        `${tablePath(db, name, schema)}/drop`,
        {},
        { title: t(view ? 'structure.drop_view_title' : 'structure.drop_table_title', { name }), confirm: t('structure.drop'), danger: true },
        t('structure.dropped', { name }),
      );
      if (ran !== null) {
        selected.delete(name);
        void nav.loadTables(db);
      }
    } catch (err) {
      notice.show({ kind: 'error', text: errorMessage(t, err) });
    }
  }

  const totalSize = $derived((tables ?? []).reduce((n, x) => n + x.dataSize + x.indexSize, 0));

  async function drop() {
    const sql = dropDatabaseSQL(db, nav.postgres ? { major: parseInt(nav.server?.server.version ?? '0', 10) } : undefined);
    const ok = await dialog.confirm({
      title: t('db.drop_title', { name: db }),
      text: t('db.drop_text'),
      sql,
      confirm: t('db.drop'),
      danger: true,
    });
    if (!ok) return;
    try {
      const ran = await nav.dropDatabase(db);
      notice.show({ kind: 'success', text: t('db.dropped', { name: db }), sql: ran });
      router.go({ server: 'databases' });
    } catch (err) {
      notice.show({ kind: 'error', text: errorMessage(t, err) });
    }
  }
</script>

<section class="view" data-testid="database-view">
  <div class="head">
    <div>
      <h1>{db}</h1>
      {#if tables}
        <p class="muted">{t('db.summary', { count: tables.length, size: formatBytes(totalSize, i18n.locale) })}</p>
      {/if}
    </div>
    {#if tab === 'structure'}
      <div class="head-actions">
        <button class="btn btn-primary" type="button" onclick={() => (creating = true)} data-testid="table-create">{t('structure.create_table')}</button>
        <button class="btn" type="button" onclick={() => (creatingView = true)} data-testid="view-create">{t('view.create')}</button>
      </div>
    {/if}
  </div>

  {#if tab === 'search'}
    <SearchForm {db} onclose={() => router.go({ db })} />
  {:else if tab === 'operations'}
    <div class="operations" data-testid="db-operations">
      {#if !nav.postgres}
        <section class="panel">
          <h2>{t('ops.rename')}</h2>
          <button class="btn" type="button" onclick={() => (copying = 'rename')} data-testid="db-rename">{t('structure.rename')}</button>
        </section>
        <section class="panel">
          <h2>{t('ops.copy')}</h2>
          <button class="btn" type="button" onclick={() => (copying = 'copy')} data-testid="db-copy">{t('structure.copy')}</button>
        </section>
      {/if}
      <section class="panel">
        <h2>{t('ops.remove')}</h2>
        <button class="btn btn-danger-outline" type="button" onclick={drop} data-testid="db-drop">{t('db.drop')}</button>
      </section>
    </div>
  {:else if tab === 'query'}
    {#await import('./QueryBuilder.svelte') then m}
      <m.default {db} />
    {/await}
  {:else if tab === 'privileges'}
    <PrivilegeHolders {db} />
  {:else if tab === 'routines'}
    <RoutineList {db} />
  {:else if tab === 'events'}
    <EventList {db} />
  {:else if tab === 'triggers'}
    <TriggerList {db} />
  {:else if tables}
    {#if tables.length === 0}
      <p class="muted" data-testid="db-empty">{t('db.no_tables')}</p>
    {:else}
      <div class="scroll">
        <table class="list" data-testid="tables-table">
          <thead>
            <tr>
              <th class="pick">
                {#if !nav.postgres}
                <input
                  type="checkbox"
                  aria-label={t('maintain.select_all')}
                  checked={baseTables.length > 0 && selected.size === baseTables.length}
                  onchange={(e) => toggleAll(e.currentTarget.checked)}
                  data-testid="maintain-all"
                />
                {/if}
              </th>
              <th>{t('table.name')}</th>
              <th>{t('table.type')}</th>
              <th class="num">{t('table.rows')}</th>
              <th class="num">{t('table.size')}</th>
              <th>{t('table.engine')}</th>
              <th>{t('table.collation')}</th>
              <th>{t('users.action')}</th>
            </tr>
          </thead>
          <tbody>
            {#each tables as tb (`${tb.schema ?? ''}.${tb.name}`)}
              <tr data-table={tb.schema && tb.schema !== 'public' ? `${tb.schema}.${tb.name}` : tb.name}>
                <td class="pick">
                  {#if !tb.view && !nav.postgres}
                    <input
                      type="checkbox"
                      aria-label={t('maintain.select', { name: tb.name })}
                      checked={selected.has(tb.name)}
                      onchange={(e) => (e.currentTarget.checked ? selected.add(tb.name) : selected.delete(tb.name))}
                      data-testid="maintain-pick"
                    />
                  {/if}
                </td>
                <td>
                  <a
                    href={href({ db, table: tb.name, schema: tb.schema })}
                    onclick={(e) => {
                      if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
                      e.preventDefault();
                      router.go({ db, table: tb.name, schema: tb.schema });
                    }}>{#if tb.schema && tb.schema !== 'public'}<span class="muted">{tb.schema}.</span>{/if}{tb.name}</a
                  >
                </td>
                <td>{tb.view ? t('table.type_view') : t('table.type_table')}</td>
                <!-- InnoDB and PostgreSQL both count rows by estimate -->
                <td class="num" title={tb.rows !== null && (tb.engine === 'InnoDB' || nav.postgres) ? t('table.rows_estimate') : undefined}>
                  {#if tb.rows !== null}{tb.engine === 'InnoDB' || nav.postgres ? '~' : ''}{formatCount(tb.rows, i18n.locale)}{/if}
                </td>
                <td class="num">{tb.view ? '' : formatBytes(tb.dataSize + tb.indexSize, i18n.locale)}</td>
                <td>{tb.engine}</td>
                <td>{tb.collation}</td>
                <td>
                  <div class="row-actions">
                  {#each ROW_LINKS as l (l)}
                    {#if l !== 'insert' || !tb.view}
                      {@const to = { db, table: tb.name, schema: tb.schema, tabletab: l === 'browse' ? undefined : l }}
                      <a href={href(to)} onclick={(e) => follow(e, to)} data-testid="table-action-{l}">{t(`tabs.${l}`)}</a>
                    {/if}
                  {/each}
                  {#if !tb.view}
                    <button class="link-btn danger" type="button" onclick={() => emptyTable(tb.name, tb.schema)} data-testid="table-action-empty">{t('table.empty')}</button>
                  {/if}
                  <button class="link-btn danger" type="button" onclick={() => dropTable(tb.name, tb.view, tb.schema)} data-testid="table-action-drop">{t('structure.drop')}</button>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if !nav.postgres}
      <div class="maintain" data-testid="maintain-bar">
        <span class="muted">{t('maintain.selected', { count: selected.size })}</span>
        {#each ['CHECK', 'ANALYZE', 'OPTIMIZE', 'REPAIR'] as op (op)}
          <button class="btn" type="button" disabled={!selected.size || maintaining} onclick={() => maintain(op)} data-testid="maintain-{op.toLowerCase()}"
            >{t(`maintain.${op.toLowerCase()}`)}</button
          >
        {/each}
      </div>
      {/if}
      {#if maintenance}
        <div class="report" data-testid="maintain-report">
          <code>{maintenance.sql}</code>
          <button class="btn" type="button" onclick={() => (maintenance = null)}>{t('maintain.close')}</button>
          <table class="list">
            <tbody>
              {#each maintenance.results as m, i (i)}
                <tr class:bad={/^error$/i.test(m.type)}>
                  <td>{m.table}</td>
                  <td>{m.op}</td>
                  <td>{m.type}</td>
                  <td>{m.message}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    {/if}
  {/if}
</section>

<!-- export and import are forms over the page, as before; closing them goes back to the structure -->
{#if tab === 'export'}
  <ExportForm {db} onclose={() => router.go({ db })} />
{:else if tab === 'import'}
  <ImportForm {db} onclose={() => router.go({ db })} ondone={() => router.go({ db })} />
{/if}

{#if copying}
  <CopyDatabaseForm
    {db}
    mode={copying}
    onclose={() => (copying = null)}
    ondone={(name) => {
      copying = null;
      void nav.loadDatabases();
      router.go({ db: name });
    }}
  />
{/if}

{#if creatingView}
  <ViewForm
    {db}
    onclose={() => (creatingView = false)}
    onsaved={(name, schema) => {
      creatingView = false;
      void nav.loadTables(db);
      router.go(schema ? { db, table: name, schema } : { db, table: name });
    }}
  />
{/if}

{#if creating}
  <CreateTableForm
    {db}
    onclose={() => (creating = false)}
    oncreated={(name, schema) => {
      creating = false;
      void nav.loadTables(db);
      router.go(schema ? { db, table: name, schema } : { db, table: name });
    }}
  />
{/if}

<style>
  .row-actions {
    display: flex;
    gap: var(--space-3);
    white-space: nowrap;
  }
  .row-actions a {
    color: var(--color-link);
    text-decoration: none;
  }
  .row-actions a:hover,
  .link-btn:hover {
    text-decoration: underline;
  }
  .link-btn {
    padding: 0;
    background: none;
    border: 0;
    font: inherit;
    cursor: pointer;
  }
  .link-btn.danger {
    color: var(--color-danger);
  }
  .operations {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
    gap: var(--space-3);
  }
  .panel {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-2);
    padding: var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .panel h2 {
    margin: 0;
    font-size: 1rem;
  }
  .maintain {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .report {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .report code {
    flex: 1;
    overflow-wrap: anywhere;
  }
  .report table {
    flex-basis: 100%;
  }
  .report .bad td {
    color: var(--color-danger);
  }
  .pick {
    inline-size: 2rem;
  }
  .head-actions {
    display: flex;
    gap: var(--space-2);
  }
  .view {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .head {
    display: flex;
    gap: var(--space-3);
    align-items: flex-start;
    justify-content: space-between;
  }
  h1 {
    margin: 0;
    font-size: 1.3rem;
    word-break: break-all;
  }
  .head p {
    margin-block: var(--space-1) 0;
  }
  .scroll {
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
</style>
