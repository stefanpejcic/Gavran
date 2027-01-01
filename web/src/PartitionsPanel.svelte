<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { errorMessage } from './lib/errors';
  import { formatBytes, formatCount } from './lib/format';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { BY_COLUMNS, CHANGING_OPS, partitionTemplate, REPORTING_OPS, type PartitionInfo } from './lib/partition';
  import { loadDraft, saveDraft } from './lib/query';
  import { router } from './lib/router.svelte';
  import { tablePath } from './lib/table';

  let { db, table, columns, editable }: { db: string; table: string; columns: string[]; editable: boolean } = $props();

  const t = $derived(i18n.t);
  const base = $derived(tablePath(db, table));
  let info = $state<PartitionInfo | null>(null);
  let failed = $state<unknown>(null);
  let report = $state<{ sql: string; results: { table: string; op: string; type: string; message: string }[] } | null>(null);
  let busy = $state(false);
  const picked = new SvelteSet<string>();

  let method = $state('KEY');
  const chosen = new SvelteSet<string>();
  let count = $state('4');
  // HASH partitions by one column; KEY with none uses the primary key
  const ready = $derived(method.endsWith('HASH') ? chosen.size === 1 : true);

  onMount(() => void load());

  async function load() {
    try {
      info = await api<PartitionInfo>('GET', `${base}/partitions`);
      failed = null;
      for (const n of [...picked]) if (!info.partitions.some((p) => p.name === n)) picked.delete(n);
    } catch (e) {
      failed = e;
    }
  }

  async function act(fn: () => Promise<void>) {
    busy = true;
    try {
      await fn();
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    } finally {
      busy = false;
    }
  }

  function partitionBy() {
    void act(async () => {
      const cols = columns.filter((c) => chosen.has(c));
      const ran = await applyDDL(`${base}/partition`, { method, columns: cols, count: Number(count) }, { title: t('partitions.partition_title', { name: table }), confirm: t('partitions.partition') }, t('partitions.done'));
      if (ran !== null) await load();
    });
  }

  function remove() {
    void act(async () => {
      const ran = await applyDDL(`${base}/unpartition`, {}, { title: t('partitions.remove_title', { name: table }), confirm: t('partitions.remove') }, t('partitions.done'));
      if (ran !== null) await load();
    });
  }

  function run(op: string) {
    const names = [...picked];
    void act(async () => {
      if (REPORTING_OPS.includes(op)) {
        report = await api('POST', `${base}/partitions/${op}`, { names });
        return;
      }
      const ran = await applyDDL(
        `${base}/partitions/${op}`,
        { names },
        { title: t('partitions.op_title', { count: names.length }), confirm: t(`partitions.op_${op}`), danger: op !== 'rebuild' },
        t('partitions.done'),
      );
      if (ran !== null) await load();
    });
  }

  // the example goes on top of the editor's text for this database, so nothing typed there is lost
  function template(kind: 'RANGE' | 'LIST') {
    const sql = partitionTemplate(db, table, kind, columns[0] ?? 'id');
    const draft = loadDraft(db);
    saveDraft(db, draft.trim() ? `${sql}\n\n${draft}` : sql);
    router.go({ sql: true, db });
  }
</script>

<section class="partitions" data-testid="partitions">
  <div class="section-head">
    <h2>{t('partitions.title')}</h2>
  </div>
  {#if failed}
    <p class="error" role="alert">{errorMessage(t, failed)}</p>
  {:else if info && info.method === ''}
    <p class="muted">{t('partitions.none')}</p>
    {#if editable}
      <div class="by">
        <label class="form-field">
          <span>{t('partitions.method')}</span>
          <select class="input" bind:value={method} data-testid="partition-method">
            {#each BY_COLUMNS as m (m)}<option value={m}>{m}</option>{/each}
          </select>
        </label>
        <div class="form-field">
          <span>{t('partitions.columns')}</span>
          <div class="cols">
            {#each columns as c (c)}
              <label class="form-check">
                <input type="checkbox" checked={chosen.has(c)} onchange={(e) => (e.currentTarget.checked ? chosen.add(c) : chosen.delete(c))} data-testid="partition-column-{c}" />
                {c}
              </label>
            {/each}
          </div>
        </div>
        <label class="form-field">
          <span>{t('partitions.count')}</span>
          <input class="input count" type="number" min="1" max="8192" bind:value={count} data-testid="partition-count" />
        </label>
        <button class="btn btn-primary" type="button" disabled={busy || !ready} onclick={partitionBy} data-testid="partition-submit">{t('partitions.partition')}</button>
      </div>
      <p class="muted">
        {t('partitions.hint')}
        <button class="link-btn" type="button" onclick={() => template('RANGE')} data-testid="partition-range">{t('partitions.range')}</button>
        <button class="link-btn" type="button" onclick={() => template('LIST')} data-testid="partition-list">{t('partitions.list')}</button>
      </p>
    {/if}
  {:else if info}
    <p>
      {t('partitions.by')} <code>{info.method} ({info.expression})</code>
      {#if info.subMethod}· {t('partitions.sub_by')} <code>{info.subMethod} ({info.subExpression})</code>{/if}
    </p>
    <div class="wrap">
      <table class="list">
        <thead>
          <tr>
            <th class="pick"></th>
            <th>{t('structure.name')}</th>
            <th>{t('partitions.values')}</th>
            <th class="num">{t('table.rows')}</th>
            <th class="num">{t('partitions.data')}</th>
            <th class="num">{t('partitions.index')}</th>
            <th>{t('structure.comment')}</th>
          </tr>
        </thead>
        <tbody>
          {#each info.partitions as p (p.name)}
            <tr data-testid="partition-row">
              <td class="pick">
                <input
                  type="checkbox"
                  aria-label={p.name}
                  checked={picked.has(p.name)}
                  onchange={(e) => (e.currentTarget.checked ? picked.add(p.name) : picked.delete(p.name))}
                  data-testid="partition-pick-{p.name}"
                />
              </td>
              <td class="mono">{p.name}</td>
              <td class="mono">{p.description}</td>
              <td class="num">~{formatCount(p.rows, i18n.locale)}</td>
              <td class="num">{formatBytes(p.dataLength, i18n.locale)}</td>
              <td class="num">{formatBytes(p.indexLength, i18n.locale)}</td>
              <td>{p.comment}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="bar">
      <span>{t('maintain.selected', { count: picked.size })}</span>
      {#each [...REPORTING_OPS, ...(editable ? CHANGING_OPS : [])] as op (op)}
        <button class="btn" class:danger={op === 'truncate' || op === 'drop'} type="button" disabled={busy || picked.size === 0} onclick={() => run(op)} data-testid="partition-op-{op}">{t(`partitions.op_${op}`)}</button>
      {/each}
      {#if editable}
        <span class="spacer"></span>
        <button class="btn" type="button" disabled={busy} onclick={remove} data-testid="partition-remove">{t('partitions.remove')}</button>
      {/if}
    </div>
    {#if report}
      <div class="report" data-testid="partition-report">
        <code>{report.sql}</code>
        <button class="btn" type="button" onclick={() => (report = null)}>{t('maintain.close')}</button>
        <table class="list">
          <tbody>
            {#each report.results as m, i (i)}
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
</section>

<style>
  .partitions {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .section-head h2 {
    margin-block: var(--space-3) 0;
    font-size: 1.05rem;
  }
  p {
    margin: 0;
  }
  .muted {
    color: var(--color-text-muted);
  }
  .error {
    color: var(--color-danger);
  }
  .by,
  .bar {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-3);
    align-items: end;
  }
  .bar {
    align-items: center;
  }
  .cols {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-3);
  }
  .count {
    inline-size: 6rem;
  }
  .spacer {
    flex: 1;
  }
  .wrap {
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .pick {
    inline-size: 2rem;
  }
  .num {
    text-align: end;
  }
  .mono {
    font-family: var(--font-mono);
  }
  .danger {
    color: var(--color-danger);
  }
  .link-btn {
    padding: 0;
    margin-inline-start: var(--space-2);
    color: var(--color-link);
    background: none;
    border: 0;
    font: inherit;
    cursor: pointer;
  }
  .link-btn:hover {
    text-decoration: underline;
  }
  .report {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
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
</style>
