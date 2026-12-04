<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import type { IndexDef } from './lib/ddl';
  import { nav } from './lib/nav.svelte';
  import Modal from './Modal.svelte';

  let {
    columns,
    hasPrimary,
    onsave,
    onclose,
  }: { columns: string[]; hasPrimary: boolean; onsave: (ix: IndexDef) => Promise<void>; onclose: () => void } = $props();

  const t = $derived(i18n.t);
  let name = $state('');
  let kind = $state<IndexDef['kind']>('index');
  // svelte-ignore state_referenced_locally
  let parts = $state([{ column: columns[0] ?? '', length: 0 }]);
  let error = $state<unknown>(null);

  async function save() {
    error = null;
    try {
      await onsave({ name: kind === 'primary' ? '' : name.trim(), kind, columns: parts.map((p) => ({ column: p.column, length: Number(p.length) || 0 })) });
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={t('structure.add_index')} submit={t('structure.add_index')} onsubmit={save} {onclose} {error} testid="index-form">
  <div class="form-row">
    <label class="form-field">
      <span>{t('structure.kind')}</span>
      <select class="input" bind:value={kind} data-testid="index-kind">
        <option value="index">{t('structure.kind_index')}</option>
        <option value="unique">{t('structure.unique')}</option>
        {#if !hasPrimary}<option value="primary">{t('structure.primary')}</option>{/if}
        {#if !nav.postgres}
          <option value="fulltext">{t('structure.kind_fulltext')}</option>
          <option value="spatial">{t('structure.kind_spatial')}</option>
        {/if}
      </select>
    </label>
    {#if kind !== 'primary'}
      <label class="form-field">
        <span>{t('structure.name_optional')}</span>
        <input class="input" bind:value={name} maxlength="64" data-testid="index-name" />
      </label>
    {/if}
  </div>
  {#each parts as p, i (i)}
    <div class="form-row">
      <label class="form-field">
        <span>{t('structure.column_n', { n: i + 1 })}</span>
        <select class="input" bind:value={p.column} data-testid="index-column-{i}">
          {#each columns as c (c)}<option value={c}>{c}</option>{/each}
        </select>
      </label>
      {#if !nav.postgres}
        <label class="form-field">
          <span>{t('structure.prefix_length')}</span>
          <input class="input" type="number" min="0" max="65535" bind:value={p.length} />
        </label>
      {/if}
      {#if parts.length > 1}
        <button class="btn" type="button" onclick={() => parts.splice(i, 1)}>{t('structure.remove')}</button>
      {/if}
    </div>
  {/each}
  <div>
    <button class="btn" type="button" onclick={() => parts.push({ column: columns[0] ?? '', length: 0 })} data-testid="index-add-column">
      {t('structure.add_index_column')}
    </button>
  </div>
</Modal>
