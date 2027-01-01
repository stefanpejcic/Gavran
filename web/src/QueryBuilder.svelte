<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import type { Diagram } from './lib/diagram';
  import { errorMessage } from './lib/errors';
  import { i18n } from './lib/locale.svelte';
  import { buildQuery, emptyColumn, emptySpec, loadSpec, NO_VALUE, OPERATORS, saveSpec, type QbeSpec } from './lib/qbe';
  import { loadDraft, saveDraft } from './lib/query';
  import { router } from './lib/router.svelte';
  import { session } from './lib/session.svelte';
  import VisualQuery from './VisualQuery.svelte';

  let { db }: { db: string } = $props();

  const t = $derived(i18n.t);
  const server = $derived(session.info?.server ?? '');
  let diagram = $state<Diagram | null>(null);
  let failed = $state<unknown>(null);
  // svelte-ignore state_referenced_locally
  let spec = $state<QbeSpec>(loadSpec(session.info?.server ?? '', db));

  const sql = $derived(diagram ? buildQuery(spec, diagram.foreignKeys) : '');
  const SORTS = ['ASC', 'DESC'] as const;

  onMount(async () => {
    try {
      diagram = await api<Diagram>('GET', `/api/databases/${encodeURIComponent(db)}/diagram`);
    } catch (e) {
      failed = e;
    }
  });

  $effect(() => saveSpec(server, db, $state.snapshot(spec)));

  function pick(i: number, value: string) {
    const [table, column] = value ? (JSON.parse(value) as [string, string]) : ['', ''];
    spec.columns[i].table = table;
    spec.columns[i].column = column;
  }

  // the query goes on top of the editor's text for this database, so nothing typed there is lost
  function run() {
    const draft = loadDraft(db);
    saveDraft(db, draft.trim() ? `${sql};\n\n${draft}` : `${sql};`);
    router.go({ sql: true, db });
  }
</script>

<section class="qbe" data-testid="qbe">
  {#if failed}
    <p class="error" role="alert">{errorMessage(t, failed)}</p>
  {:else if diagram}
    <div class="options">
      <label class="form-check"><input type="checkbox" bind:checked={spec.visual} data-testid="qbe-visual-toggle" /> {t('qbe.visual')}</label>
    </div>
    {#if spec.visual}
      <VisualQuery {diagram} bind:spec />
    {/if}
    <div class="grid">
      {#each spec.columns as c, i (i)}
        <fieldset class="col" data-testid="qbe-column-{i}">
          <legend class="n">{t('qbe.column_n', { n: i + 1 })}</legend>
          <label class="form-field">
            <span>{t('qbe.column')}</span>
            <select class="input" value={c.table ? JSON.stringify([c.table, c.column]) : ''} onchange={(e) => pick(i, e.currentTarget.value)} data-testid="qbe-field-{i}">
              <option value="">–</option>
              {#each diagram.tables as tb (tb.name)}
                <optgroup label={tb.name}>
                  {#each tb.columns as col (col.name)}
                    <option value={JSON.stringify([tb.name, col.name])}>{tb.name}.{col.name}</option>
                  {/each}
                </optgroup>
              {/each}
            </select>
          </label>
          <label class="form-field">
            <span>{t('qbe.alias')}</span>
            <input class="input" bind:value={c.alias} data-testid="qbe-alias-{i}" />
          </label>
          <label class="form-check"><input type="checkbox" bind:checked={c.show} data-testid="qbe-show-{i}" /> {t('qbe.show')}</label>
          <label class="form-field">
            <span>{t('qbe.sort')}</span>
            <select class="input" bind:value={c.sort} data-testid="qbe-sort-{i}">
              <option value="">–</option>
              {#each SORTS as s (s)}
                <option value={s}>{t(`qbe.sort_${s.toLowerCase()}`)}</option>
              {/each}
            </select>
          </label>
          <label class="form-field">
            <span>{t('qbe.criteria')}</span>
            <select class="input" bind:value={c.op} data-testid="qbe-op-{i}">
              <option value="">–</option>
              {#each OPERATORS as op (op)}
                <option value={op}>{op}</option>
              {/each}
            </select>
          </label>
          <input
            class="input"
            bind:value={c.value}
            disabled={!c.op || NO_VALUE.includes(c.op)}
            aria-label={t('qbe.value')}
            placeholder={c.op === 'IN' || c.op === 'NOT IN' ? t('qbe.list_hint') : ''}
            data-testid="qbe-value-{i}"
          />
          <button class="btn" type="button" onclick={() => spec.columns.splice(i, 1)} disabled={spec.columns.length === 1} data-testid="qbe-remove-{i}">{t('qbe.remove')}</button>
        </fieldset>
      {/each}
    </div>

    <div class="options">
      <button class="btn" type="button" onclick={() => spec.columns.push(emptyColumn())} data-testid="qbe-add">{t('qbe.add')}</button>
      <span>{t('qbe.match')}</span>
      <label class="form-check"><input type="radio" bind:group={spec.match} value="AND" /> {t('qbe.match_all')}</label>
      <label class="form-check"><input type="radio" bind:group={spec.match} value="OR" data-testid="qbe-match-any" /> {t('qbe.match_any')}</label>
      <label class="form-check"><input type="checkbox" bind:checked={spec.distinct} data-testid="qbe-distinct" /> {t('qbe.distinct')}</label>
      <label class="form-check">
        {t('qbe.limit')}
        <input class="input limit" inputmode="numeric" bind:value={spec.limit} data-testid="qbe-limit" />
      </label>
    </div>

    <div class="form-field">
      <span>{t('qbe.sql')}</span>
      <pre class="sql" data-testid="qbe-sql">{sql || t('qbe.pick_a_column')}</pre>
    </div>
    <div class="options">
      <button class="btn btn-primary" type="button" onclick={run} disabled={!sql} data-testid="qbe-run">{t('qbe.run')}</button>
      <button class="btn" type="button" onclick={() => (spec = emptySpec())} data-testid="qbe-reset">{t('qbe.reset')}</button>
    </div>
    <p class="muted">{t('qbe.joins_hint')}</p>
  {/if}
</section>

<style>
  .qbe {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .grid {
    display: flex;
    gap: var(--space-2);
    padding-block-end: var(--space-1);
    overflow-x: auto;
  }
  .col {
    display: flex;
    flex: none;
    flex-direction: column;
    gap: var(--space-2);
    inline-size: 13rem;
    margin: 0;
    padding: var(--space-3) var(--space-4) var(--space-4);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .n {
    /* floated so it sits in the card, not on its border */
    float: inline-start;
    padding: 0;
    font-weight: 600;
  }
  .options {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-3);
    align-items: center;
  }
  .limit {
    inline-size: 5rem;
  }
  .sql {
    margin: 0;
    padding: var(--space-2) var(--space-3);
    overflow-x: auto;
    font-family: var(--font-mono);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .muted {
    margin: 0;
    color: var(--color-text-muted);
  }
  .error {
    color: var(--color-danger);
  }
</style>
