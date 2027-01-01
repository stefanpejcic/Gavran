<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { errorMessage } from './lib/errors';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { loadDraft, saveDraft } from './lib/query';
  import { router } from './lib/router.svelte';
  import { callTemplate, routinePath, type RoutineInfo } from './lib/routines';
  import RoutineForm from './RoutineForm.svelte';

  let { db }: { db: string } = $props();

  const t = $derived(i18n.t);
  let list = $state<RoutineInfo[] | null>(null);
  let failed = $state<unknown>(null);
  let form = $state<{ existing: { type: string; name: string } | null } | null>(null);

  onMount(() => void load());

  async function load() {
    try {
      list = await api<RoutineInfo[]>('GET', `/api/databases/${encodeURIComponent(db)}/routines`);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  async function drop(r: RoutineInfo) {
    try {
      const title = t(r.type === 'FUNCTION' ? 'routine.drop_function_title' : 'routine.drop_procedure_title', { name: r.name });
      const ran = await applyDDL(`${routinePath(db, r.type, r.name)}/drop`, {}, { title, confirm: t('structure.drop'), danger: true }, t('structure.dropped', { name: r.name }));
      if (ran !== null) void load();
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }

  // the call goes on top of the editor's text for this database, so nothing typed there is lost
  async function execute(r: RoutineInfo) {
    try {
      const info = await api<RoutineInfo>('GET', routinePath(db, r.type, r.name));
      const call = callTemplate(db, { type: info.type, name: info.name, params: info.params ?? [] });
      const draft = loadDraft(db);
      saveDraft(db, draft.trim() ? `${call}\n\n${draft}` : call);
      router.go({ sql: true, db });
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }
</script>

<section class="routines" data-testid="routines">
  <div class="section-head">
    <h2>{t('routine.title')}</h2>
    <button class="btn" type="button" onclick={() => (form = { existing: null })} data-testid="routine-create">{t('routine.create')}</button>
  </div>
  {#if failed}
    <p class="muted">{errorMessage(t, failed)}</p>
  {:else if list && list.length === 0}
    <p class="muted" data-testid="routines-empty">{t('routine.none')}</p>
  {:else if list}
    <div class="scroll">
      <table class="list" data-testid="routines-table">
        <thead>
          <tr>
            <th>{t('table.name')}</th>
            <th>{t('table.type')}</th>
            <th>{t('routine.returns')}</th>
            <th>{t('structure.comment')}</th>
            <th aria-label={t('routine.actions')}></th>
          </tr>
        </thead>
        <tbody>
          {#each list as r (r.type + r.name)}
            <tr data-testid="routine-row">
              <td>{r.name}</td>
              <td>{r.type === 'FUNCTION' ? t('routine.function') : t('routine.procedure')}</td>
              <td>{r.returns}</td>
              <td>{r.comment}</td>
              <td class="actions">
                <button class="btn" type="button" onclick={() => execute(r)} data-testid="routine-execute">{t('routine.execute')}</button>
                <button class="btn" type="button" onclick={() => (form = { existing: { type: r.type, name: r.name } })} data-testid="routine-edit"
                  >{t('structure.edit')}</button
                >
                <button class="btn btn-danger-outline" type="button" onclick={() => drop(r)} data-testid="routine-drop">{t('structure.drop')}</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

{#if form}
  <RoutineForm
    {db}
    existing={form.existing}
    onclose={() => (form = null)}
    onsaved={() => {
      form = null;
      void load();
    }}
  />
{/if}

<style>
  .routines {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-block-start: var(--space-4);
  }
  .section-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
  }
  h2 {
    margin: 0;
    font-size: 1.1rem;
  }
  .scroll {
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .actions {
    display: flex;
    gap: var(--space-1);
    justify-content: flex-end;
    white-space: nowrap;
  }
</style>
