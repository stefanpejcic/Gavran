<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { api } from './lib/api';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { dialog } from './lib/dialog.svelte';
  import { router } from './lib/router.svelte';
  import { routePath } from './lib/route';
  import { errorMessage } from './lib/errors';
  import { formatCount } from './lib/format';
  import { quoteIdent } from './lib/sql';
  import {
    editText,
    filterText,
    hexPreview,
    isBinary,
    isTruncated,
    parseFilter,
    type Cell,
    type Filter,
  } from './lib/cells';
  import { fkTargets, tablePath, type Change, type Column, type Page, type Structure } from './lib/table';
  import RowForm from './RowForm.svelte';
  import ReplaceForm from './ReplaceForm.svelte';
  import { downloadSelection, type ExportFormat } from './lib/dump';
  import StructureView from './StructureView.svelte';
  import GisPanel from './GisPanel.svelte';
  import PrivilegeHolders from './PrivilegeHolders.svelte';
  import ExportForm from './ExportForm.svelte';
  import ImportForm from './ImportForm.svelte';

  let {
    db,
    table,
    tab = 'browse',
    initialFilters = [],
    initialSearch = '',
  }: { db: string; table: string; tab?: string; initialFilters?: Filter[]; initialSearch?: string } = $props();

  const t = $derived(i18n.t);
  const base = $derived(tablePath(db, table));
  const PAGE_SIZES = [25, 50, 100, 250, 500];

  let structure = $state<Structure | null>(null);
  let page = $state<Page | null>(null);
  let loadError = $state<unknown>(null);
  let loading = $state(false);
  let offset = $state(0);
  let limit = $state(50);
  let sort = $state<{ column: string; desc: boolean } | null>(null);
  // the typed filter text per column; parsed when applied
  // svelte-ignore state_referenced_locally
  let filterInputs = $state<Record<string, string>>(Object.fromEntries(initialFilters.map((f) => [f.column, filterText(f)])));
  let filters = $state<Filter[]>([]);
  // svelte-ignore state_referenced_locally
  let searchInput = $state(initialSearch);
  // svelte-ignore state_referenced_locally
  let search = $state(initialSearch);
  // svelte-ignore state_referenced_locally
  let showFilters = $state(initialFilters.length > 0);
  // the map draws the geometry of the rows on this page
  let showMap = $state(false);
  const hasSpatial = $derived(!!structure?.columns.some((c) => c.kind === 'spatial'));
  let selected = $state<Set<number>>(new Set());
  let editing = $state<{ row: number; col: number; value: string | null; multiline: boolean } | null>(null);
  let replacing = $state(false);
  let form = $state<{ mode: 'insert' | 'edit' | 'duplicate'; row?: number } | null>(null);

  const editable = $derived(!!structure && !structure.view && !!structure.key);
  const part = $derived(tab === 'structure' || tab === 'operations' || tab === 'triggers' ? tab : null);
  const backToBrowse = () => router.go({ db, table });

  // Search opens the browse grid with its column filters, Insert the new row form, as their own tabs
  $effect(() => {
    if (tab === 'search') showFilters = true;
  });
  $effect(() => {
    if (tab === 'insert' && editable && page !== null && !form) form = { mode: 'insert' };
  });
  const fks = $derived(structure ? fkTargets(structure, db) : new Map());

  async function loadStructure() {
    try {
      structure = await api<Structure>('GET', `${base}/structure`);
      applyFilters();
    } catch (e) {
      loadError = e;
    }
  }

  async function load() {
    if (!structure) return;
    loading = true;
    try {
      page = await api<Page>('POST', `${base}/rows/query`, { offset, limit, sort, filters, search });
      loadError = null;
      selected = new Set();
    } catch (e) {
      loadError = e;
    } finally {
      loading = false;
    }
  }

  function applyFilters() {
    const next: Filter[] = [];
    for (const [col, text] of Object.entries(filterInputs)) {
      const f = parseFilter(col, text);
      if (f) next.push(f);
    }
    filters = next;
    offset = 0;
    void load();
  }

  void loadStructure();

  function toggleSort(col: string) {
    if (!sort || sort.column !== col) sort = { column: col, desc: false };
    else if (!sort.desc) sort = { column: col, desc: true };
    else sort = null;
    offset = 0;
    void load();
  }

  function go(next: number) {
    offset = Math.max(0, next);
    void load();
  }

  function canEdit(c: Column): boolean {
    return editable && !c.generated && c.kind !== 'binary';
  }

  async function startEdit(row: number, col: number) {
    const c = structure!.columns[col];
    if (!canEdit(c) || !page) return;
    let cell = page.rows[row][col];
    // the grid shows a preview of long text, so load the full value first
    if (isTruncated(cell)) {
      try {
        const res = await fetch(valueURL(row, col), { credentials: 'same-origin' });
        if (!res.ok) throw new Error(String(res.status));
        cell = await res.text();
      } catch (e) {
        notice.show({ kind: 'error', text: errorMessage(t, e) });
        return;
      }
    }
    const value = editText(cell);
    editing = { row, col, value, multiline: (value ?? '').includes('\n') || ['text', 'json'].includes(c.kind) && (value ?? '').length > 60 };
  }

  async function saveEdit() {
    if (!editing || !page || !structure) return;
    const { row, col, value } = editing;
    const c = structure.columns[col];
    const old = editText(page.rows[row][col]);
    editing = null;
    if (value === old) return;
    await change('POST', `${base}/rows/update`, { key: page.keys[row], values: { [c.name]: value } });
  }

  async function change(method: string, path: string, body: unknown): Promise<boolean> {
    try {
      const res = await api<Change>(method, path, body);
      notice.show({ kind: 'success', text: t('rows.affected', { count: res.affected }), sql: res.sql });
      await load();
      return true;
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
      return false;
    }
  }

  function keyCondition(row: number): string {
    return structure!.key!.map((k, i) => `${quoteIdent(k)} = ${literal(page!.keys[row][i])}`).join(' AND ');
  }

  function literal(c: Cell): string {
    if (c === null) return 'NULL';
    if (isBinary(c)) return '0x' + c.hex.toUpperCase();
    const s = isTruncated(c) ? c.text : c;
    return "'" + s.replace(/[\\']/g, (m) => '\\' + m) + "'";
  }

  async function deleteRows(rows: number[]) {
    if (!page || !structure?.key || rows.length === 0) return;
    const from = `${quoteIdent(db)}.${quoteIdent(table)}`;
    const sql = rows.map((r) => `DELETE FROM ${from} WHERE ${keyCondition(r)} LIMIT 1`).join(';\n') + (rows.length > 1 ? ';' : '');
    const ok = await dialog.confirm({
      title: t('rows.delete_title', { count: rows.length }),
      sql,
      confirm: t('rows.delete'),
      danger: true,
    });
    if (!ok) return;
    await change('POST', `${base}/rows/delete`, { keys: rows.map((r) => page!.keys[r]) });
  }

  async function exportSelected(format: ExportFormat) {
    if (!page) return;
    const keys = [...selected].sort((a, b) => a - b).map((r) => page!.keys[r]);
    try {
      await downloadSelection(db, table, keys, format);
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }

  function valueURL(row: number, col: number): string {
    const c = structure!.columns[col];
    return `${base}/rows/value?column=${encodeURIComponent(c.name)}&key=${encodeURIComponent(JSON.stringify(page!.keys[row]))}`;
  }

  function toggleRow(i: number) {
    selected = selected.has(i) ? new Set([...selected].filter((x) => x !== i)) : new Set([...selected, i]);
  }

  function toggleAll() {
    selected = page && selected.size < page.rows.length ? new Set(page.rows.map((_, i) => i)) : new Set();
  }

  function fkLink(col: string, cell: Cell): string | null {
    const target = fks.get(col);
    if (!target || cell === null || typeof cell !== 'string') return null;
    return routePath({ db: target.db, table: target.table, filters: [{ column: target.column, op: 'eq', value: cell }] });
  }

  function openFK(e: MouseEvent, col: string, cell: string) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    const target = fks.get(col)!;
    router.go({ db: target.db, table: target.table, filters: [{ column: target.column, op: 'eq', value: cell }] });
  }

  async function saved() {
    form = null;
    await load();
  }

  function editKey(e: KeyboardEvent) {
    if (!editing) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      editing = null;
    } else if (e.key === 'Enter' && (!editing.multiline || e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      void saveEdit();
    }
  }

  const from = $derived(page && page.rows.length ? offset + 1 : 0);
  const to = $derived(page ? offset + page.rows.length : 0);
  const hasNext = $derived(!!page && page.rows.length === limit && (page.exact ? to < page.total : true));
</script>

<section class="view" data-testid="table-view">
  <div class="head">
    <h1>{table}</h1>
  </div>

  {#if loadError && !page}
    <p class="error" role="alert">{errorMessage(t, loadError)}</p>
  {/if}

  {#if tab === 'privileges'}
    <PrivilegeHolders {db} {table} />
  {:else if part && structure}
    <StructureView {db} {table} {structure} {part} onchanged={() => loadStructure()} />
  {:else if structure}
    {#if !editable}
      <p class="readonly" data-testid="readonly-notice">{structure.view ? t('rows.view_readonly') : t('rows.no_key')}</p>
    {/if}
    <div class="toolbar">
      {#if editable}
        <button class="btn btn-primary" type="button" onclick={() => (form = { mode: 'insert' })} data-testid="row-insert">{t('rows.insert')}</button>
        <button class="btn" type="button" onclick={() => (replacing = true)} data-testid="rows-replace">{t('replace.title')}</button>
        <button
          class="btn"
          type="button"
          disabled={selected.size === 0}
          onclick={() => deleteRows([...selected].sort((a, b) => a - b))}
          data-testid="rows-delete-selected"
        >
          {t('rows.delete_selected', { count: selected.size })}
        </button>
        {#if selected.size > 0}
          <button class="btn" type="button" onclick={() => exportSelected('csv')} data-testid="rows-export-csv">{t('rows.export_csv')}</button>
          <button class="btn" type="button" onclick={() => exportSelected('sql')} data-testid="rows-export-sql">{t('rows.export_sql')}</button>
          <select
            class="input more"
            aria-label={t('rows.export_as')}
            onchange={(e) => {
              const f = e.currentTarget.value as ExportFormat;
              e.currentTarget.value = '';
              if (f) void exportSelected(f);
            }}
            data-testid="rows-export-as"
          >
            <option value="">{t('rows.export_as')}</option>
            {#each ['json', 'md', 'xlsx'] as f (f)}<option value={f}>{t(`dump.format_${f}`)}</option>{/each}
          </select>
        {/if}
      {/if}
      <form
        class="search"
        role="search"
        onsubmit={(e) => {
          e.preventDefault();
          search = searchInput.trim();
          offset = 0;
          void load();
        }}
      >
        <input class="input" type="search" bind:value={searchInput} placeholder={t('rows.search')} aria-label={t('rows.search')} data-testid="rows-search" />
      </form>
      <button class="btn" type="button" aria-pressed={showFilters} onclick={() => (showFilters = !showFilters)} data-testid="rows-filter-toggle">
        {t('rows.filter')}{filters.length ? ` (${filters.length})` : ''}
      </button>
      <button class="btn" type="button" onclick={() => load()} disabled={loading} data-testid="rows-refresh">{t('rows.refresh')}</button>
      {#if hasSpatial}
        <button class="btn" type="button" aria-pressed={showMap} onclick={() => (showMap = !showMap)} data-testid="rows-gis-toggle">{t('gis.show')}</button>
      {/if}
      <div class="spacer"></div>
      {#if page}
        <span class="muted range" data-testid="rows-range">
          {page.exact
            ? t('rows.range', { from: formatCount(from, i18n.locale), to: formatCount(to, i18n.locale), total: formatCount(page.total, i18n.locale) })
            : t('rows.range_estimate', { from: formatCount(from, i18n.locale), to: formatCount(to, i18n.locale), total: formatCount(page.total, i18n.locale) })}
        </span>
      {/if}
      <select class="input size" bind:value={limit} onchange={() => go(0)} aria-label={t('rows.page_size')}>
        {#each PAGE_SIZES as n (n)}<option value={n}>{n}</option>{/each}
      </select>
      <button class="btn" type="button" disabled={offset === 0 || loading} onclick={() => go(offset - limit)} aria-label={t('rows.previous')} data-testid="rows-prev">
        <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M10 3L5 8l5 5" /></svg>
      </button>
      <button class="btn" type="button" disabled={!hasNext || loading} onclick={() => go(offset + limit)} aria-label={t('rows.next')} data-testid="rows-next">
        <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M6 3l5 5-5 5" /></svg>
      </button>
    </div>

    {#if showMap && page}
      <GisPanel columns={structure.columns} rows={page.rows} />
    {/if}
    <div class="grid-wrap" class:loading>
      <table class="grid" data-testid="rows-grid">
        <thead>
          <tr>
            {#if editable}
              <th class="check">
                <input
                  type="checkbox"
                  aria-label={t('rows.select_all')}
                  checked={!!page && page.rows.length > 0 && selected.size === page.rows.length}
                  onchange={toggleAll}
                />
              </th>
              <th class="actions"></th>
            {/if}
            {#each structure.columns as c (c.name)}
              <th title={c.type + (c.comment ? ' · ' + c.comment : '')}>
                <button type="button" class="sort" onclick={() => toggleSort(c.name)} data-testid="sort-{c.name}">
                  <span>{c.name}</span>
                  {#if structure.key?.includes(c.name)}<span class="badge">{t('rows.key_badge')}</span>{/if}
                  {#if sort?.column === c.name}
                    <svg class="icon" viewBox="0 0 16 16" aria-label={sort.desc ? t('rows.sorted_desc') : t('rows.sorted_asc')}>
                      <path d={sort.desc ? 'M4 6l4 4 4-4' : 'M4 10l4-4 4 4'} />
                    </svg>
                  {/if}
                </button>
              </th>
            {/each}
          </tr>
          {#if showFilters}
            <tr class="filters">
              {#if editable}<th></th><th></th>{/if}
              {#each structure.columns as c (c.name)}
                <th>
                  <input
                    class="input"
                    bind:value={filterInputs[c.name]}
                    placeholder={t('rows.filter_placeholder')}
                    aria-label={t('rows.filter_column', { column: c.name })}
                    title={t('rows.filter_help')}
                    onkeydown={(e) => e.key === 'Enter' && applyFilters()}
                    data-testid="filter-{c.name}"
                  />
                </th>
              {/each}
            </tr>
          {/if}
        </thead>
        <tbody>
          {#if page}
            {#each page.rows as row, ri (ri)}
              <tr class:selected={selected.has(ri)}>
                {#if editable}
                  <td class="check">
                    <input type="checkbox" aria-label={t('rows.select_row')} checked={selected.has(ri)} onchange={() => toggleRow(ri)} />
                  </td>
                  <td class="actions">
                    <button type="button" title={t('rows.edit')} aria-label={t('rows.edit')} onclick={() => (form = { mode: 'edit', row: ri })} data-testid="row-edit">
                      <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M11 2.5l2.5 2.5L6 12.5H3.5V10z" /></svg>
                    </button>
                    <button type="button" title={t('rows.duplicate')} aria-label={t('rows.duplicate')} onclick={() => (form = { mode: 'duplicate', row: ri })} data-testid="row-duplicate">
                      <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><rect x="5" y="5" width="8.5" height="8.5" rx="1" /><path d="M3 10.5V3a.5.5 0 0 1 .5-.5H11" /></svg>
                    </button>
                    <button type="button" title={t('rows.delete')} aria-label={t('rows.delete')} onclick={() => deleteRows([ri])} data-testid="row-delete">
                      <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.5 9h6l.5-9" /></svg>
                    </button>
                  </td>
                {/if}
                {#each row as cell, ci (ci)}
                  {@const c = structure.columns[ci]}
                  <td
                    class:num={c.kind === 'number'}
                    class:editable={canEdit(c)}
                    ondblclick={() => startEdit(ri, ci)}
                    data-col={c.name}
                  >
                    {#if editing && editing.row === ri && editing.col === ci}
                      <div class="editor">
                        {#if editing.multiline}
                          <!-- svelte-ignore a11y_autofocus -->
                          <textarea class="input" bind:value={editing.value} onkeydown={editKey} autofocus rows="4" data-testid="cell-editor"></textarea>
                        {:else}
                          <!-- svelte-ignore a11y_autofocus -->
                          <input class="input" bind:value={editing.value} onkeydown={editKey} autofocus data-testid="cell-editor" />
                        {/if}
                        <div class="editor-buttons">
                          {#if c.nullable}
                            <button type="button" class="btn" onclick={() => editing && ((editing.value = null), saveEdit())} data-testid="cell-null">{t('cell.null')}</button>
                          {/if}
                          <button type="button" class="btn" onclick={() => (editing = null)}>{t('dialog.cancel')}</button>
                          <button type="button" class="btn btn-primary" onclick={saveEdit} data-testid="cell-save">{t('rows.save')}</button>
                        </div>
                      </div>
                    {:else if cell === null}
                      <span class="null">{t('cell.null')}</span>
                    {:else if isBinary(cell)}
                      <span class="bin">{hexPreview(cell)}</span>
                      <a class="dl" href={valueURL(ri, ci)} download title={t('rows.download')}>{t('rows.bytes', { count: cell.size })}</a>
                    {:else if isTruncated(cell)}
                      <span class="text">{cell.text.slice(0, 200)}…</span>
                      <a class="dl" href={valueURL(ri, ci)} download title={t('rows.download')}>{t('rows.chars', { count: cell.length })}</a>
                    {:else if fkLink(c.name, cell)}
                      <a href={fkLink(c.name, cell)} onclick={(e) => openFK(e, c.name, cell)} title={t('rows.follow_fk')}>{cell}</a>
                    {:else}
                      <span class="text">{cell.length > 200 ? cell.slice(0, 200) + '…' : cell}</span>
                    {/if}
                  </td>
                {/each}
              </tr>
            {:else}
              <tr><td class="empty" colspan={structure.columns.length + (editable ? 2 : 0)}>{t('rows.none')}</td></tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
    {#if page}
      <details class="query">
        <summary>{t('rows.show_query')} <span class="muted">({t('rows.ms', { count: page.ms })})</span></summary>
        <pre class="sql" data-testid="rows-sql">{page.sql}</pre>
      </details>
    {/if}
  {/if}
</section>

{#if form && structure && page !== null}
  <RowForm
    {db}
    {table}
    {structure}
    mode={form.mode}
    row={form.row !== undefined ? page.rows[form.row] : undefined}
    rowKey={form.row !== undefined ? page.keys[form.row] : undefined}
    onclose={() => {
      form = null;
      if (tab === 'insert') backToBrowse();
    }}
    onsaved={() => {
      void saved();
      if (tab === 'insert') backToBrowse();
    }}
  />
{/if}

<!-- export and import are forms over the grid; closing them goes back to browsing -->
{#if tab === 'export'}
  <ExportForm {db} {table} onclose={backToBrowse} />
{:else if tab === 'import' && structure && editable}
  <ImportForm {db} {table} onclose={backToBrowse} ondone={() => (backToBrowse(), void load())} />
{/if}

{#if replacing && structure}
  <ReplaceForm
    {db}
    {table}
    columns={structure.columns}
    onclose={() => (replacing = false)}
    ondone={() => {
      replacing = false;
      void load();
    }}
  />
{/if}

<style>
  .view {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-block-size: 0;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3);
    align-items: center;
    justify-content: space-between;
  }
  h1 {
    margin: 0;
    font-size: 1.3rem;
    word-break: break-all;
  }
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: center;
  }
  .spacer {
    flex: 1;
  }
  .size {
    inline-size: auto;
  }
  .readonly,
  .error {
    margin: 0;
    padding: var(--space-2) var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-inline-start: 3px solid var(--color-text-muted);
    border-radius: var(--radius);
  }
  .error {
    border-inline-start-color: var(--color-danger);
  }
  .grid-wrap {
    overflow: auto;
    max-block-size: calc(100dvh - 15rem);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .grid-wrap.loading {
    opacity: 0.6;
  }
  .grid {
    border-collapse: collapse;
    min-inline-size: 100%;
    font-size: 0.9rem;
  }
  .grid th,
  .grid td {
    max-inline-size: 22rem;
    padding-block: 0.3rem;
    padding-inline: 0.6rem;
    overflow: hidden;
    text-align: start;
    text-overflow: ellipsis;
    white-space: nowrap;
    border-block-end: 1px solid var(--color-border);
    border-inline-end: 1px solid var(--color-border);
  }
  .grid thead th {
    position: sticky;
    inset-block-start: 0;
    z-index: 1;
    background: var(--color-surface);
  }
  .search .input {
    inline-size: 14rem;
  }
  .grid tr.filters th {
    inset-block-start: 2rem;
    padding: 0.25rem;
  }
  .grid tr.filters .input {
    min-inline-size: 6rem;
    padding: 0.2rem 0.4rem;
    font-size: 0.85rem;
  }
  .sort {
    display: inline-flex;
    gap: 0.3rem;
    align-items: center;
    padding: 0;
    font: inherit;
    font-weight: 600;
    color: var(--color-text);
    background: none;
    border: none;
    cursor: pointer;
  }
  .badge {
    padding-inline: 0.3rem;
    font-size: 0.7rem;
    font-weight: 600;
    color: var(--color-accent);
    background: color-mix(in srgb, var(--color-accent) 12%, transparent);
    border-radius: 0.25rem;
  }
  .grid td.num {
    text-align: end;
    font-variant-numeric: tabular-nums;
  }
  .grid td.editable {
    cursor: text;
  }
  .grid tbody tr:hover {
    background: var(--color-hover);
  }
  .grid tbody tr.selected {
    background: color-mix(in srgb, var(--color-accent) 10%, transparent);
  }
  .check {
    inline-size: 2rem;
    text-align: center;
  }
  .actions {
    inline-size: 5.5rem;
  }
  .actions button {
    padding: 0.15rem;
    color: var(--color-text-muted);
    background: none;
    border: none;
    border-radius: 0.25rem;
    cursor: pointer;
  }
  .actions button:hover {
    color: var(--color-text);
    background: var(--color-hover);
  }
  .null {
    font-style: italic;
    color: var(--color-text-muted);
  }
  .bin {
    font-family: var(--font-mono);
    font-size: 0.85rem;
  }
  .dl {
    margin-inline-start: 0.4rem;
    font-size: 0.8rem;
  }
  .empty {
    padding: var(--space-4);
    text-align: center;
    color: var(--color-text-muted);
  }
  .editor {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    min-inline-size: 16rem;
    white-space: normal;
  }
  .editor-buttons {
    display: flex;
    gap: 0.3rem;
    justify-content: flex-end;
  }
  .editor-buttons .btn {
    padding: 0.15rem 0.5rem;
    font-size: 0.8rem;
  }
  .query summary {
    cursor: pointer;
    color: var(--color-text-muted);
  }
  .query .sql {
    margin-block-start: var(--space-2);
  }
</style>
