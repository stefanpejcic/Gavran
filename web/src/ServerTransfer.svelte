<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import ExportForm from './ExportForm.svelte';
  import ImportForm from './ImportForm.svelte';

  // export and import work per database, so the server tab asks which one first
  let { mode }: { mode: 'export' | 'import' } = $props();

  const t = $derived(i18n.t);
  let db = $state('');
  let open = $state(false);
</script>

<form
  class="pick"
  onsubmit={(e) => {
    e.preventDefault();
    open = true;
  }}
>
  <label>
    <span>{mode === 'export' ? t('transfer.export_from') : t('transfer.import_into')}</span>
    <select class="input" bind:value={db} required data-testid="server-transfer-db">
      <option value="" disabled>{t('transfer.pick')}</option>
      {#each nav.databases ?? [] as d (d.name)}<option value={d.name}>{d.name}</option>{/each}
    </select>
  </label>
  <button class="btn btn-primary" type="submit" disabled={!db} data-testid="server-transfer-open">{mode === 'export' ? t('dump.export') : t('dump.import')}</button>
</form>

{#if open && mode === 'export'}
  <ExportForm {db} onclose={() => (open = false)} />
{:else if open}
  <ImportForm {db} onclose={() => (open = false)} ondone={() => (open = false)} />
{/if}

<style>
  .pick {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-3);
  }
  label {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  label span {
    color: var(--color-text-muted);
  }
</style>
