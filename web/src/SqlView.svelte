<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api, ApiError } from './lib/api';
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { router } from './lib/router.svelte';
  import { notice } from './lib/notice.svelte';
  import { dialog } from './lib/dialog.svelte';
  import { errorMessage } from './lib/errors';
  import { createEditor, type Editor } from './lib/editor';
  import { canExplain, statementAt } from './lib/statements';
  import ViewForm from './ViewForm.svelte';
  import QueryLibrary from './QueryLibrary.svelte';
  import Modal from './Modal.svelte';
  import { addHistory, saveQuery } from './lib/history';
  import { loadDraft, newQueryID, saveDraft, type QueryResponse } from './lib/query';
  import CellValue from './CellValue.svelte';
  import ChartPanel from './ChartPanel.svelte';
  import GisPanel from './GisPanel.svelte';
  import { spatialColumns } from './lib/wkt';
  import { defaultSpec } from './lib/chart';
  import { SvelteSet } from 'svelte/reactivity';

  let { db = '' }: { db?: string } = $props();

  const t = $derived(i18n.t);
  let host = $state<HTMLDivElement>();
  let editor: Editor | null = null;
  let running = $state<string | null>(null);
  let response = $state<QueryResponse | null>(null);
  // results showing a chart, by position
  const charts = new SvelteSet<number>();
  // results showing a map of their geometry, by position
  const maps = new SvelteSet<number>();
  let failure = $state<unknown>(null);
  let started = 0;
  let elapsed = $state(0);
  let timer: ReturnType<typeof setInterval> | undefined;
  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  // the SELECT a new view starts from, set while the view form is open
  let viewFrom = $state<string | null>(null);
  let library = $state<'history' | 'saved' | null>(null);
  let libraryRefresh = $state(0);
  let saving = $state<{ name: string } | null>(null);

  onMount(() => {
    const database = db;
    editor = createEditor(host!, {
      doc: loadDraft(database),
      mariadb: nav.server?.server.flavor === 'mariadb',
      placeholder: t('sql.placeholder'),
      label: t('sql.editor_label'),
      onRun: () => run('all'),
      onRunCurrent: () => run('current'),
      onChange: (text) => {
        clearTimeout(saveTimer);
        saveTimer = setTimeout(() => saveDraft(database, text), 400);
      },
    });
    editor.view.focus();
    void loadSchema(database);
  });

  onDestroy(() => {
    clearInterval(timer);
    clearTimeout(saveTimer);
    if (editor) saveDraft(db, editor.view.state.doc.toString());
    editor?.destroy();
  });

  async function loadSchema(database: string) {
    if (!database) return;
    try {
      const cols = await api<Record<string, string[]>>('GET', `/api/databases/${encodeURIComponent(database)}/columns`);
      editor?.setSchema(cols);
    } catch {
      // autocomplete is a help; the editor works without it
    }
  }

  function pick(mode: 'all' | 'current' | 'explain'): string {
    const state = editor!.view.state;
    const sel = state.selection.main;
    const doc = state.doc.toString();
    if (mode === 'all') return sel.empty ? doc : state.sliceDoc(sel.from, sel.to);
    if (!sel.empty) return state.sliceDoc(sel.from, sel.to);
    const r = statementAt(doc, sel.head);
    return r ? doc.slice(r.from, r.to) : '';
  }

  async function run(mode: 'all' | 'current' | 'explain', confirmed = false, text?: string) {
    if (!editor || running) return;
    let sql = text ?? pick(mode);
    if (!sql.trim()) return;
    if (mode === 'explain' && !text) {
      if (!canExplain(sql)) {
        failure = new ApiError('query.not_explainable', 400);
        return;
      }
      sql = 'EXPLAIN ' + sql;
    }
    const id = newQueryID();
    running = id;
    failure = null;
    started = performance.now();
    elapsed = 0;
    timer = setInterval(() => (elapsed = Math.round((performance.now() - started) / 100) / 10), 100);
    try {
      response = await api<QueryResponse>('POST', '/api/query', { sql, database: db, id, confirmed });
      charts.clear();
      maps.clear();
      addHistory({ sql, db, at: Date.now(), ok: !response.results.some((r) => r.error) });
      libraryRefresh++;
    } catch (e) {
      if (e instanceof ApiError && e.code === 'query.confirm') {
        stop();
        const statements = (e.data?.statements as string[]) ?? [];
        const ok = await dialog.confirm({
          title: t('sql.confirm_title'),
          text: t('sql.confirm_text'),
          sql: statements.join(';\n'),
          confirm: t('sql.run_anyway'),
          danger: true,
        });
        if (ok) await run(mode, true, sql);
        return;
      }
      failure = e;
      response = null;
      addHistory({ sql, db, at: Date.now(), ok: false });
      libraryRefresh++;
    } finally {
      if (running === id) stop();
    }
    // a statement may have created or dropped something the sidebar shows
    void nav.loadDatabases();
    if (db) void nav.loadTables(db);
  }

  // a query from another database opens the editor there, with the query as its text
  function pickQuery(sql: string, from: string) {
    library = null;
    if (from !== db) {
      if (editor) saveDraft(db, editor.view.state.doc.toString());
      saveDraft(from, sql);
      router.go(from ? { sql: true, db: from } : { sql: true });
      return;
    }
    editor?.setDoc(sql);
    editor?.view.focus();
  }

  function saveCurrent() {
    const sql = editor?.view.state.doc.toString().trim() ?? '';
    if (!sql || !saving?.name.trim()) return;
    saveQuery({ name: saving.name.trim(), sql, db });
    saving = null;
    libraryRefresh++;
    notice.show({ kind: 'success', text: t('history.saved') });
  }

  function stop() {
    running = null;
    clearInterval(timer);
  }

  async function cancel() {
    if (!running) return;
    try {
      await api('POST', '/api/query/cancel', { id: running });
    } catch (e) {
      failure = e;
    }
  }

  function changeDB(e: Event) {
    const next = (e.currentTarget as HTMLSelectElement).value;
    if (editor) saveDraft(db, editor.view.state.doc.toString());
    router.go(next ? { sql: true, db: next } : { sql: true });
  }
</script>

<section class="view" data-testid="sql-view">
  <div class="head">
    <h1 class="page-title">{t('sql.title')}</h1>
    <select class="input db" value={db} onchange={changeDB} aria-label={t('sql.database')} data-testid="sql-database">
      <option value="">{t('sql.no_database')}</option>
      {#each nav.databases ?? [] as d (d.name)}<option value={d.name}>{d.name}</option>{/each}
    </select>
  </div>

  <div class="editor" bind:this={host}></div>

  <div class="toolbar">
    <button class="btn btn-primary" type="button" onclick={() => run('all')} disabled={!!running} title={t('sql.shortcut_run')} data-testid="sql-run">
      {t('sql.run')}
    </button>
    <button class="btn" type="button" onclick={() => run('current')} disabled={!!running} title={t('sql.shortcut_current')} data-testid="sql-run-current">
      {t('sql.run_current')}
    </button>
    <button class="btn" type="button" onclick={() => run('explain')} disabled={!!running} data-testid="sql-explain">{t('sql.explain')}</button>
    {#if db}
      <button class="btn" type="button" onclick={() => (viewFrom = pick('current'))} data-testid="sql-create-view">{t('view.create')}</button>
    {/if}
    {#if running}
      <button class="btn btn-danger" type="button" onclick={cancel} data-testid="sql-cancel">{t('sql.cancel')}</button>
      <span class="muted" role="status">{t('sql.running', { seconds: elapsed.toFixed(1) })}</span>
    {/if}
    <span class="spacer"></span>
    <button class="btn" type="button" aria-pressed={library === 'history'} onclick={() => (library = library === 'history' ? null : 'history')} data-testid="sql-history"
      >{t('history.history')}</button
    >
    <button class="btn" type="button" aria-pressed={library === 'saved'} onclick={() => (library = library === 'saved' ? null : 'saved')} data-testid="sql-saved"
      >{t('history.saved_queries')}</button
    >
    <button class="btn" type="button" onclick={() => (saving = { name: '' })} data-testid="sql-save">{t('history.save')}</button>
  </div>
  <p class="muted hint">{t('sql.hint')}</p>

  {#if library}
    <QueryLibrary tab={library} refresh={libraryRefresh} onpick={pickQuery} />
  {/if}

  {#if failure}
    <p class="error" role="alert" data-testid="sql-error">{errorMessage(t, failure)}</p>
  {/if}

  {#if response}
    <div class="results" data-testid="sql-results">
      {#each response.results as r, i (i)}
        <article class="result" class:failed={!!r.error} data-testid="sql-result">
          <header>
            <code class="stmt" title={r.sql}>{r.sql.length > 160 ? r.sql.slice(0, 160) + '…' : r.sql}</code>
            <span class="meta">
              {#if r.error}
                <span class="bad">{t('sql.failed')}</span>
              {:else if r.columns}
                {t('sql.rows', { count: r.rows?.length ?? 0 })}{r.truncated ? ' ' + t('sql.truncated') : ''}
              {:else}
                {t('rows.affected', { count: r.affected ?? 0 })}
                {#if r.insertId}· {t('sql.insert_id', { id: r.insertId })}{/if}
              {/if}
              {#if r.warnings}· {t('sql.warnings', { count: r.warnings })}{/if}
              · {t('rows.ms', { count: r.ms })}
            </span>
            {#if r.columns && r.rows && defaultSpec(r.columns, r.rows)}
              <button class="btn btn-small" type="button" aria-pressed={charts.has(i)} onclick={() => (charts.has(i) ? charts.delete(i) : charts.add(i))} data-testid="sql-chart-toggle">{t('chart.show')}</button>
            {/if}
            {#if r.columns && r.rows && spatialColumns(r.columns, r.rows).length}
              <button class="btn btn-small" type="button" aria-pressed={maps.has(i)} onclick={() => (maps.has(i) ? maps.delete(i) : maps.add(i))} data-testid="sql-gis-toggle">{t('gis.show')}</button>
            {/if}
          </header>
          {#if r.error}
            <p class="error-text" data-testid="sql-result-error">
              {r.error.number ? `#${r.error.number} ` : r.error.sqlstate ? `${r.error.sqlstate} ` : ''}{r.error.message}
              {#if response.results.length > 1 && r.line > 1}<span class="muted">· {t('sql.line', { line: r.line })}</span>{/if}
            </p>
          {:else if r.columns}
            {#if maps.has(i) && r.rows}
              <GisPanel columns={r.columns} rows={r.rows} />
            {/if}
            {#if charts.has(i) && r.rows}
              {@const spec = defaultSpec(r.columns, r.rows)}
              {#if spec}<ChartPanel columns={r.columns} rows={r.rows} {spec} />{/if}
            {/if}
            <div class="grid-wrap">
              <table class="grid">
                <thead><tr>{#each r.columns as c, ci (ci)}<th title={c.type}>{c.name}</th>{/each}</tr></thead>
                <tbody>
                  {#each r.rows ?? [] as row, ri (ri)}
                    <tr>{#each row as cell, ci (ci)}<td><CellValue {cell} /></td>{/each}</tr>
                  {:else}
                    <tr><td class="empty" colspan={r.columns.length}>{t('rows.none')}</td></tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </article>
      {/each}
      {#if response.stopped}
        <p class="muted" data-testid="sql-stopped">{t('sql.stopped')}</p>
      {/if}
    </div>
  {/if}
</section>

{#if saving}
  <Modal title={t('history.save_title')} submit={t('history.save')} onsubmit={saveCurrent} onclose={() => (saving = null)} testid="save-query">
    <label class="form-field">
      <span>{t('structure.name')}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" bind:value={saving.name} required maxlength="200" autofocus data-testid="save-query-name" />
    </label>
  </Modal>
{/if}

{#if viewFrom !== null}
  <ViewForm
    {db}
    definition={viewFrom}
    onclose={() => (viewFrom = null)}
    onsaved={(name, schema) => {
      viewFrom = null;
      void nav.loadTables(db);
      router.go(schema ? { db, table: name, schema } : { db, table: name });
    }}
  />
{/if}

<style>
  .view {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .head {
    display: flex;
    gap: var(--space-3);
    align-items: center;
    justify-content: space-between;
  }
  .db {
    inline-size: auto;
    min-inline-size: 12rem;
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
  .hint {
    margin: 0;
    font-size: 0.85rem;
  }
  .error {
    margin: 0;
    padding: var(--space-2) var(--space-3);
    color: var(--color-danger);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-inline-start: 3px solid var(--color-danger);
    border-radius: var(--radius);
  }
  .results {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .result {
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .result.failed {
    border-inline-start: 3px solid var(--color-danger);
  }
  .result header {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: baseline;
    justify-content: space-between;
    padding: var(--space-2) var(--space-3);
    border-block-end: 1px solid var(--color-border);
  }
  .stmt {
    overflow: hidden;
    font-family: var(--font-mono);
    font-size: 0.85rem;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-inline-size: 70%;
  }
  .meta {
    font-size: 0.85rem;
    color: var(--color-text-muted);
  }
  .bad,
  .error-text {
    color: var(--color-danger);
  }
  .error-text {
    margin: 0;
    padding: var(--space-2) var(--space-3);
  }
  .grid-wrap {
    overflow: auto;
    max-block-size: 28rem;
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
  .grid th {
    position: sticky;
    inset-block-start: 0;
    background: var(--color-surface);
  }
  .empty {
    text-align: center;
    color: var(--color-text-muted);
  }
</style>
