<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { notice } from './lib/notice.svelte';
  import { formatBytes, formatCount } from './lib/format';
  import { formatOf, runImport, type ImportFailure, type ImportProgress } from './lib/dump';
  import { tableId } from './lib/schemas';
  import { splitRef } from './lib/ddl';
  import Modal from './Modal.svelte';

  let {
    db,
    table = '',
    schema,
    onclose,
    ondone,
  }: { db: string; table?: string; schema?: string; onclose: () => void; ondone: () => void } = $props();

  const t = $derived(i18n.t);
  let file = $state<File | null>(null);
  // svelte-ignore state_referenced_locally
  let target = $state(table);
  let progress = $state<ImportProgress | null>(null);
  let failure = $state<ImportFailure | null>(null);
  let error = $state<unknown>(null);
  let running = $state(false);
  let controller: AbortController | null = null;
  const format = $derived(file ? formatOf(file.name) : 'sql');
  const tables = $derived((nav.tablesOf(db) ?? []).filter((x) => !x.view));

  async function start() {
    if (!file) return;
    if (format !== 'sql' && !target) {
      error = new Error(t('dump.pick_table'));
      return;
    }
    error = null;
    failure = null;
    progress = { statements: 0, bytes: 0 };
    running = true;
    controller = new AbortController();
    try {
      // a PostgreSQL table picked from the list names its schema
      const ref = nav.postgres && !table ? splitRef(target) : { schema, table: target };
      const last = await runImport(
        db,
        file,
        format,
        ref.table,
        (e) => {
          if (e.progress) progress = e.progress;
          if (e.done) progress = e.done;
        },
        controller.signal,
        ref.schema,
      );
      if (last.error) {
        failure = last.error;
      } else if (last.done) {
        notice.show({ kind: 'success', text: t('dump.imported', { count: last.done.statements }) });
        ondone();
      }
    } catch (e) {
      error = e;
    } finally {
      running = false;
      // whatever ran before a failure stays, so the sidebar may have changed either way
      void nav.loadTables(db);
    }
  }

  function close() {
    controller?.abort();
    onclose();
  }
</script>

<Modal title={t('dump.import_title', { name: table || db })} submit={t('dump.import')} onsubmit={start} onclose={close} {error} testid="import-form">
  <label class="form-field">
    <span>{t('dump.file')}</span>
    <input
      class="input"
      type="file"
      accept=".sql,.csv,.json,.xlsx,.gz"
      required
      disabled={running}
      onchange={(e) => (file = e.currentTarget.files?.[0] ?? null)}
      data-testid="import-file"
    />
  </label>
  {#if file}
    <p class="muted">{t('dump.detected', { format: format.toUpperCase(), size: formatBytes(file.size, i18n.locale) })}</p>
  {/if}
  {#if format !== 'sql' && !table}
    <label class="form-field">
      <span>{t('dump.into_table')}</span>
      <select class="input" bind:value={target} required data-testid="import-table">
        <option value=""></option>
        {#each tables as tb (tableId(tb))}<option value={tableId(tb)}>{tableId(tb)}</option>{/each}
      </select>
    </label>
  {/if}
  {#if format !== 'sql'}
    <p class="muted hint">{t(`dump.${format}_hint`)}</p>
  {/if}
  {#if progress && file}
    <div class="progress" role="status" data-testid="import-progress">
      <progress max={file.size} value={Math.min(progress.bytes, file.size)}></progress>
      <span>{t('dump.progress', { count: formatCount(progress.statements, i18n.locale), size: formatBytes(progress.bytes, i18n.locale) })}</span>
    </div>
  {/if}
  {#if failure}
    <div class="failure" role="alert" data-testid="import-failure">
      <p>{t('dump.failed_at', { statement: failure.statement, line: failure.line })}</p>
      <p class="msg">{failure.number ? `#${failure.number} ` : ''}{failure.sqlstate ? `${failure.sqlstate} ` : ''}{failure.message}</p>
      {#if failure.sql}<pre class="sql">{failure.sql}</pre>{/if}
      <p class="muted">{t('dump.failed_note')}</p>
    </div>
  {/if}
</Modal>

<style>
  .hint {
    font-size: 0.85rem;
  }
  .progress {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .progress progress {
    inline-size: 100%;
    accent-color: var(--color-accent);
  }
  .failure .msg {
    color: var(--color-danger);
  }
  .failure p {
    margin-block: 0 var(--space-1);
  }
</style>
