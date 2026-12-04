<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { exportURL, TABLE_FORMATS, type ExportFormat, type ExportOptions } from './lib/dump';
  import { tableId } from './lib/schemas';
  import { splitRef } from './lib/ddl';
  import Modal from './Modal.svelte';

  let { db, table = '', onclose, schema }: { db: string; table?: string; onclose: () => void; schema?: string } = $props();

  const t = $derived(i18n.t);
  const all = $derived(nav.tablesOf(db) ?? []);
  // every table starts ticked; keeping the unticked ones lets tables that load late arrive ticked too
  let unticked = $state<string[]>([]);
  const selected = $derived(table ? [table] : all.map(tableId).filter((n) => !unticked.includes(n)));
  const everything = $derived(!table && unticked.length === 0);
  let format = $state<ExportFormat>('sql');
  let structure = $state(true);
  let data = $state(true);
  let drop = $state(true);
  let routines = $state(true);
  let gzip = $state(false);
  let error = $state<unknown>(null);

  // CSV holds one table's rows; views can be exported as CSV too
  const csvOK = $derived(selected.length === 1);

  function toggle(name: string, on: boolean) {
    unticked = on ? unticked.filter((n) => n !== name) : [...unticked, name];
  }

  function start() {
    // no table list means the whole database, routines and events included
    const o: ExportOptions = { format: csvOK ? format : 'sql', tables: everything ? [] : selected, structure, data, drop, gzip, routines, schema };
    // one PostgreSQL table picked from the list goes by its schema and bare name, as the table page sends it
    if (nav.postgres && !table && o.format !== 'sql' && selected.length === 1) {
      const ref = splitRef(selected[0]);
      o.tables = [ref.table];
      o.schema = ref.schema;
    }
    // a plain link lets the browser stream the file to disk and show its own progress
    const a = document.createElement('a');
    a.href = exportURL(db, o);
    a.download = '';
    document.body.append(a);
    a.click();
    a.remove();
    onclose();
  }
</script>

<Modal title={t('dump.export_title', { name: table || db })} submit={t('dump.export')} onsubmit={start} {onclose} {error} disabled={!everything && selected.length === 0} testid="export-form">
  {#if !table}
    <div class="form-field">
      <span>{t('dump.tables')}</span>
      <div class="tables">
        <label class="form-check">
          <input type="checkbox" checked={everything} onchange={(e) => (unticked = e.currentTarget.checked ? [] : all.map(tableId))} data-testid="export-all" />
          {t('dump.all_tables')}
        </label>
        {#each all as tb (tableId(tb))}
          {@const id = tableId(tb)}
          <label class="form-check">
            <input type="checkbox" checked={selected.includes(id)} onchange={(e) => toggle(id, e.currentTarget.checked)} data-testid="export-table-{id}" />
            {id}
          </label>
        {/each}
      </div>
    </div>
  {/if}
  <div class="form-field">
    <span>{t('dump.format')}</span>
    <div class="form-row">
      <label class="form-check"><input type="radio" bind:group={format} value="sql" data-testid="export-sql" /> {t('dump.format_sql')}</label>
      {#each TABLE_FORMATS as f (f)}
        <label class="form-check" title={csvOK ? '' : t('dump.csv_one_table')}>
          <input type="radio" bind:group={format} value={f} disabled={!csvOK} data-testid="export-{f}" />
          {t(`dump.format_${f}`)}
        </label>
      {/each}
    </div>
  </div>
  {#if format === 'sql' || !csvOK}
    <div class="form-row">
      <label class="form-check"><input type="checkbox" bind:checked={structure} data-testid="export-structure" /> {t('dump.structure')}</label>
      <label class="form-check"><input type="checkbox" bind:checked={data} data-testid="export-data" /> {t('dump.data')}</label>
      <label class="form-check"><input type="checkbox" bind:checked={drop} disabled={!structure} /> {t('dump.drop')}</label>
      {#if everything}
        <label class="form-check"><input type="checkbox" bind:checked={routines} disabled={!structure} data-testid="export-routines" /> {t('dump.routines')}</label>
      {/if}
    </div>
  {/if}
  {#if format !== 'xlsx' || !csvOK}
    <label class="form-check"><input type="checkbox" bind:checked={gzip} data-testid="export-gzip" /> {t('dump.gzip')}</label>
  {/if}
</Modal>

<style>
  .tables {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr));
    gap: var(--space-1) var(--space-3);
    max-block-size: 14rem;
    overflow-y: auto;
    padding: var(--space-2);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .tables label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
