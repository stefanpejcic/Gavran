<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { hexPreview, isBinary, isTruncated, type Cell } from './lib/cells';

  let { cell }: { cell: Cell } = $props();
  const t = $derived(i18n.t);
</script>

{#if cell === null}
  <span class="null">{t('cell.null')}</span>
{:else if isBinary(cell)}
  <span class="bin" title={t('rows.bytes', { count: cell.size })}>{hexPreview(cell)}</span>
{:else if isTruncated(cell)}
  <span title={t('rows.chars', { count: cell.length })}>{cell.text.slice(0, 200)}…</span>
{:else}
  <span>{cell.length > 200 ? cell.slice(0, 200) + '…' : cell}</span>
{/if}

<style>
  .null {
    font-style: italic;
    color: var(--color-text-muted);
  }
  .bin {
    font-family: var(--font-mono);
    font-size: 0.85rem;
  }
</style>
