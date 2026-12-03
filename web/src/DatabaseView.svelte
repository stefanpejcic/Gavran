<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { notice } from './lib/notice.svelte';
  import { dialog } from './lib/dialog.svelte';
  import { router } from './lib/router.svelte';
  import { routePath } from './lib/route';
  import { errorMessage } from './lib/errors';
  import { formatBytes, formatCount } from './lib/format';
  import { dropDatabaseSQL } from './lib/sql';
  import CreateTableForm from './CreateTableForm.svelte';
  import ViewForm from './ViewForm.svelte';
  import RoutineList from './RoutineList.svelte';
  import TriggerList from './TriggerList.svelte';
  import EventList from './EventList.svelte';
  import ExportForm from './ExportForm.svelte';
  import ImportForm from './ImportForm.svelte';

  let { db }: { db: string } = $props();

  const t = $derived(i18n.t);
  const tables = $derived(nav.tablesOf(db));
  let creating = $state(false);
  let creatingView = $state(false);
  let transfer = $state<'export' | 'import' | null>(null);
  const totalSize = $derived((tables ?? []).reduce((n, x) => n + x.dataSize + x.indexSize, 0));

  async function drop() {
    const sql = dropDatabaseSQL(db);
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
      router.go({});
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
    <div class="head-actions">
      <button class="btn btn-primary" type="button" onclick={() => (creating = true)} data-testid="table-create">{t('structure.create_table')}</button>
      <button class="btn" type="button" onclick={() => (creatingView = true)} data-testid="view-create">{t('view.create')}</button>
      <button class="btn" type="button" onclick={() => (transfer = 'export')} data-testid="db-export">{t('dump.export')}</button>
      <button class="btn" type="button" onclick={() => (transfer = 'import')} data-testid="db-import">{t('dump.import')}</button>
      <button class="btn" type="button" onclick={drop} data-testid="db-drop">{t('db.drop')}</button>
    </div>
  </div>

  {#if tables}
    {#if tables.length === 0}
      <p class="muted" data-testid="db-empty">{t('db.no_tables')}</p>
    {:else}
      <div class="scroll">
        <table class="list" data-testid="tables-table">
          <thead>
            <tr>
              <th>{t('table.name')}</th>
              <th>{t('table.type')}</th>
              <th class="num">{t('table.rows')}</th>
              <th class="num">{t('table.size')}</th>
              <th>{t('table.engine')}</th>
              <th>{t('table.collation')}</th>
            </tr>
          </thead>
          <tbody>
            {#each tables as tb (tb.name)}
              <tr>
                <td>
                  <a
                    href={routePath({ db, table: tb.name })}
                    onclick={(e) => {
                      if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
                      e.preventDefault();
                      router.go({ db, table: tb.name });
                    }}>{tb.name}</a
                  >
                </td>
                <td>{tb.view ? t('table.type_view') : t('table.type_table')}</td>
                <td class="num" title={tb.rows !== null && tb.engine === 'InnoDB' ? t('table.rows_estimate') : undefined}>
                  {#if tb.rows !== null}{tb.engine === 'InnoDB' ? '~' : ''}{formatCount(tb.rows, i18n.locale)}{/if}
                </td>
                <td class="num">{tb.view ? '' : formatBytes(tb.dataSize + tb.indexSize, i18n.locale)}</td>
                <td>{tb.engine}</td>
                <td>{tb.collation}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  {/if}
  <RoutineList {db} />
  <TriggerList {db} />
  <EventList {db} />
</section>

{#if transfer === 'export'}
  <ExportForm {db} onclose={() => (transfer = null)} />
{:else if transfer === 'import'}
  <ImportForm {db} onclose={() => (transfer = null)} ondone={() => (transfer = null)} />
{/if}

{#if creatingView}
  <ViewForm
    {db}
    onclose={() => (creatingView = false)}
    onsaved={(name) => {
      creatingView = false;
      void nav.loadTables(db);
      router.go({ db, table: name });
    }}
  />
{/if}

{#if creating}
  <CreateTableForm
    {db}
    onclose={() => (creating = false)}
    oncreated={(name) => {
      creating = false;
      void nav.loadTables(db);
      router.go({ db, table: name });
    }}
  />
{/if}

<style>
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
