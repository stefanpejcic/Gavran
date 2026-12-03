<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { applyDDL } from './lib/ddl';
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import type { TriggerInfo } from './lib/triggers';
  import Modal from './Modal.svelte';
  import SqlField from './SqlField.svelte';

  // with existing set the form edits that trigger, otherwise it makes a new one on table
  let {
    db,
    table = '',
    existing = null,
    others,
    onclose,
    onsaved,
  }: { db: string; table?: string; existing?: TriggerInfo | null; others: TriggerInfo[]; onclose: () => void; onsaved: () => void } = $props();

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let name = $state(existing?.name ?? '');
  // svelte-ignore state_referenced_locally
  let target = $state(existing?.table ?? table);
  // svelte-ignore state_referenced_locally
  let timing = $state(existing?.timing ?? 'BEFORE');
  // svelte-ignore state_referenced_locally
  let event = $state(existing?.event ?? 'INSERT');
  // svelte-ignore state_referenced_locally
  let body = $state(existing?.statement ?? 'BEGIN\n  \nEND');
  let order = $state('');
  let orderTrigger = $state('');
  let error = $state<unknown>(null);

  const tables = $derived((nav.tablesOf(db) ?? []).filter((x) => !x.view).map((x) => x.name));
  const siblings = $derived(others.filter((o) => o.table === target && o.name !== existing?.name));

  async function save() {
    error = null;
    const def = { name: name.trim(), table: target, timing, event, order, orderTrigger: order ? orderTrigger : '', body };
    try {
      const path = existing
        ? `/api/databases/${encodeURIComponent(db)}/triggers/${encodeURIComponent(existing.name)}`
        : `/api/databases/${encodeURIComponent(db)}/triggers`;
      const title = existing ? t('trigger.edit_title', { name: existing.name }) : t('trigger.create_title');
      const ran = await applyDDL(path, def, { title, confirm: t('structure.apply') }, existing ? t('trigger.saved') : t('trigger.created', { name: def.name }));
      if (ran !== null) onsaved();
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal
  title={existing ? t('trigger.edit_title', { name: existing.name }) : t('trigger.create_title')}
  submit={t('structure.apply')}
  onsubmit={save}
  {onclose}
  {error}
  wide
  testid="trigger-form"
>
  <div class="row">
    <label class="form-field">
      <span>{t('structure.name')}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" bind:value={name} required maxlength="64" autofocus data-testid="trigger-name" />
    </label>
    <label class="form-field">
      <span>{t('trigger.table')}</span>
      <select class="input" bind:value={target} required data-testid="trigger-table">
        {#each tables as x (x)}<option value={x}>{x}</option>{/each}
      </select>
    </label>
    <label class="form-field">
      <span>{t('trigger.timing')}</span>
      <select class="input" bind:value={timing} data-testid="trigger-timing">
        {#each ['BEFORE', 'AFTER'] as v (v)}<option value={v}>{v}</option>{/each}
      </select>
    </label>
    <label class="form-field">
      <span>{t('trigger.event')}</span>
      <select class="input" bind:value={event} data-testid="trigger-event">
        {#each ['INSERT', 'UPDATE', 'DELETE'] as v (v)}<option value={v}>{v}</option>{/each}
      </select>
    </label>
  </div>
  {#if siblings.length}
    <div class="row">
      <label class="form-field">
        <span>{t('trigger.order')}</span>
        <select class="input" bind:value={order} data-testid="trigger-order">
          <option value="">{t('trigger.order_none')}</option>
          {#each ['FOLLOWS', 'PRECEDES'] as v (v)}<option value={v}>{v}</option>{/each}
        </select>
      </label>
      {#if order}
        <label class="form-field">
          <span>{t('trigger.order_trigger')}</span>
          <select class="input" bind:value={orderTrigger} required data-testid="trigger-order-trigger">
            {#each siblings as s (s.name)}<option value={s.name}>{s.name}</option>{/each}
          </select>
        </label>
      {/if}
    </div>
  {/if}
  <div class="form-field">
    <span>{t('trigger.body')}</span>
    <p class="muted hint">{t('trigger.body_hint')}</p>
    <SqlField bind:value={body} {db} label={t('trigger.body')} testid="trigger-body" onsubmit={save} />
  </div>
</Modal>

<style>
  .row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
    gap: 0.75rem;
  }
  .hint {
    margin: 0;
    font-size: 0.85rem;
  }
</style>
