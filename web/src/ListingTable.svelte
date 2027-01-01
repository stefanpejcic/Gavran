<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { i18n } from './lib/locale.svelte';

  // a server list shown as it came, with a filter over every column
  let {
    columns,
    rows,
    testid,
    filterable = true,
    actions,
  }: { columns: string[]; rows: (string | null)[][]; testid: string; filterable?: boolean; actions?: Snippet<[(string | null)[]]> } = $props();

  const t = $derived(i18n.t);
  let filter = $state('');
  const needle = $derived(filter.trim().toLowerCase());
  const shown = $derived(needle ? rows.filter((r) => r.some((v) => v !== null && v.toLowerCase().includes(needle))) : rows);
</script>

<div class="listing">
  {#if filterable}
    <div class="bar">
      <input class="input" type="search" bind:value={filter} placeholder={t('server.filter')} aria-label={t('server.filter')} data-testid="{testid}-filter" />
      <span class="muted">{t('server.shown', { count: shown.length, total: rows.length })}</span>
    </div>
  {/if}
  <div class="scroll">
    <table class="list" data-testid={testid}>
      <thead>
        <tr>
          {#each columns as c (c)}<th>{c}</th>{/each}
          {#if actions}<th aria-label={t('routine.actions')}></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#each shown as r, i (i)}
          <tr data-testid="{testid}-row">
            {#each r as v, j (j)}<td class:null={v === null}>{v === null ? t('cell.null') : v}</td>{/each}
            {#if actions}<td class="actions">{@render actions(r)}</td>{/if}
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .listing {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    min-inline-size: 0;
  }
  .bar {
    display: flex;
    gap: var(--space-2);
    align-items: center;
  }
  .bar .input {
    max-inline-size: 20rem;
  }
  .scroll {
    overflow: auto;
    max-block-size: 70dvh;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  td {
    max-inline-size: 40rem;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }
  .null {
    color: var(--color-text-muted);
    font-style: italic;
  }
  .actions {
    white-space: nowrap;
  }
</style>
