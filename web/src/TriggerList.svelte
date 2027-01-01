<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { errorMessage } from './lib/errors';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import type { TriggerInfo } from './lib/triggers';
  import TriggerForm from './TriggerForm.svelte';

  // with table set only that table's triggers are listed, and new ones go on it
  let { db, table = '', onchanged }: { db: string; table?: string; onchanged?: () => void } = $props();

  const t = $derived(i18n.t);
  let all = $state<TriggerInfo[] | null>(null);
  let failed = $state<unknown>(null);
  let form = $state<{ existing: TriggerInfo | null } | null>(null);
  const list = $derived(all ? all.filter((x) => !table || x.table === table) : null);
  const base = $derived(`/api/databases/${encodeURIComponent(db)}/triggers`);

  onMount(() => void load());

  async function load() {
    try {
      all = await api<TriggerInfo[]>('GET', base);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  async function drop(tr: TriggerInfo) {
    try {
      const ran = await applyDDL(
        `${base}/${encodeURIComponent(tr.name)}/drop`,
        {},
        { title: t('trigger.drop_title', { name: tr.name }), confirm: t('structure.drop'), danger: true },
        t('structure.dropped', { name: tr.name }),
      );
      if (ran !== null) {
        void load();
        onchanged?.();
      }
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }
</script>

<section class="objects" data-testid="triggers">
  <div class="section-head">
    <h2>{t('structure.triggers')}</h2>
    <button class="btn" type="button" onclick={() => (form = { existing: null })} data-testid="trigger-create">{t('trigger.create')}</button>
  </div>
  {#if failed}
    <p class="muted">{errorMessage(t, failed)}</p>
  {:else if list && list.length === 0}
    <p class="muted" data-testid="triggers-empty">{t('structure.none')}</p>
  {:else if list}
    {#each list as tr (tr.name)}
      <div class="item" data-testid="trigger-row">
        <div class="item-head">
          <strong>{tr.name}</strong>
          <span class="muted">{tr.timing} {tr.event}{table ? '' : ` · ${tr.table}`}</span>
          <span class="spacer"></span>
          <button class="btn" type="button" onclick={() => (form = { existing: tr })} data-testid="trigger-edit">{t('structure.edit')}</button>
          <button class="btn btn-danger-outline" type="button" onclick={() => drop(tr)} data-testid="trigger-drop">{t('structure.drop')}</button>
        </div>
        <pre class="sql">{tr.statement}</pre>
      </div>
    {/each}
  {/if}
</section>

{#if form}
  <TriggerForm
    {db}
    {table}
    existing={form.existing}
    others={all ?? []}
    onclose={() => (form = null)}
    onsaved={() => {
      form = null;
      void load();
      onchanged?.();
    }}
  />
{/if}

<style>
  .objects {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-block-start: var(--space-4);
  }
  .section-head,
  .item-head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .section-head {
    justify-content: space-between;
  }
  .spacer {
    flex: 1;
  }
  h2 {
    margin: 0;
    font-size: 1.1rem;
  }
  .item {
    padding: var(--space-2) var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .sql {
    margin: var(--space-2) 0 0;
    font-family: var(--font-mono);
    font-size: 0.85rem;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
