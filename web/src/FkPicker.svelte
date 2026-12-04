<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { api } from './lib/api';
  import { loadDisplay, saveDisplay } from './lib/fkdisplay';
  import { i18n } from './lib/locale.svelte';
  import { tablePath } from './lib/table';

  // a text field for a foreign key column that suggests the referenced rows as the user types
  let {
    db,
    table,
    column,
    value = $bindable(''),
    disabled = false,
    placeholder = '',
    oninput,
    schema,
  }: { db: string; table: string; column: string; value?: string; disabled?: boolean; placeholder?: string; oninput?: () => void; schema?: string } = $props();

  interface Values {
    display: string;
    columns: string[];
    values: { value: string; label: string | null }[];
  }

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let display = $state(loadDisplay(db, table, column));
  let found = $state<Values | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const listId = $derived(`fk-${column}`);

  async function fetchValues(q: string) {
    const params = new URLSearchParams({ column, q, display });
    try {
      found = await api<Values>('GET', `${tablePath(db, table, schema)}/fk-values?${params}`);
    } catch {
      // suggestions are a help; the field takes any value without them
      found = null;
    }
  }

  function typed() {
    oninput?.();
    clearTimeout(timer);
    // a picked suggestion is the whole value, so it needs no new search
    if (found?.values.some((v) => v.value === value)) return;
    timer = setTimeout(() => void fetchValues(value), 200);
  }

  function pickDisplay(e: Event) {
    display = (e.currentTarget as HTMLSelectElement).value;
    saveDisplay(db, table, column, display);
    void fetchValues('');
  }
</script>

<div class="fk">
  <input
    id="f-{column}"
    class="input"
    list={listId}
    bind:value
    {disabled}
    {placeholder}
    autocomplete="off"
    onfocus={() => found ?? fetchValues('')}
    oninput={typed}
    data-testid="field-{column}"
  />
  <datalist id={listId} data-testid="fk-options-{column}">
    {#each found?.values ?? [] as v (v.value)}<option value={v.value} label={v.label ?? v.value}></option>{/each}
  </datalist>
  {#if found && found.columns.length > 1}
    <select class="input display" value={found.display} onchange={pickDisplay} aria-label={t('rows.fk_display')} title={t('rows.fk_display')} data-testid="fk-display-{column}">
      {#each found.columns as c (c)}<option value={c}>{c}</option>{/each}
    </select>
  {/if}
</div>
{#if found && value && found.values.find((v) => v.value === value)?.label}
  <span class="muted label" data-testid="fk-label-{column}">{found.values.find((v) => v.value === value)?.label}</span>
{/if}

<style>
  .fk {
    display: flex;
    gap: 0.5rem;
  }
  .fk .input:first-child {
    flex: 1;
  }
  .display {
    inline-size: auto;
    max-inline-size: 10rem;
  }
  .label {
    font-size: 0.85rem;
  }
</style>
