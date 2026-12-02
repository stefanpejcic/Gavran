<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';

  const t = $derived(i18n.t);
  const n = $derived(notice.current);
</script>

{#if n}
  <div class="notice {n.kind}" role={n.kind === 'error' ? 'alert' : 'status'} data-testid="notice">
    <div class="text">
      <span>{n.text}</span>
      {#if n.sql}
        <pre class="sql" data-testid="notice-sql">{n.sql}</pre>
      {/if}
    </div>
    <button class="close" type="button" aria-label={t('dialog.close')} onclick={() => notice.clear()}>
      <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" /></svg>
    </button>
  </div>
{/if}

<style>
  .notice {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    margin-block-end: var(--space-3);
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--color-border);
    border-inline-start: 3px solid var(--color-success);
    border-radius: var(--radius);
    background: var(--color-surface-raised);
  }
  .notice.error {
    border-inline-start-color: var(--color-danger);
  }
  .text {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: var(--space-2);
    min-inline-size: 0;
  }
  .close {
    padding: var(--space-1);
    color: var(--color-text-muted);
    background: none;
    border: none;
    cursor: pointer;
  }
</style>
