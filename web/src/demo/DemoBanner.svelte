<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from '../lib/locale.svelte';
  import { resetDemo } from './client';

  const t = $derived(i18n.t);
  let open = $state(true);
  let busy = $state(false);

  async function reset() {
    busy = true;
    await resetDemo();
  }
</script>

<aside class="demo" class:open aria-label={t('demo.badge')} data-testid="demo-banner">
  <button type="button" class="badge" onclick={() => (open = !open)} aria-expanded={open}>{t('demo.badge')}</button>
  {#if open}
    <span class="note">{t('demo.note')}</span>
    <button type="button" class="reset" onclick={reset} disabled={busy} data-testid="demo-reset">{t('demo.reset')}</button>
  {/if}
</aside>

<style>
  .demo {
    position: fixed;
    inset-block-end: 12px;
    inset-inline-end: 12px;
    z-index: 50;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 4px;
    border: 1px solid var(--color-border);
    border-radius: 999px;
    background: var(--color-surface-raised);
    color: var(--color-text);
    box-shadow: var(--shadow);
    font: 13px/1.3 var(--font-system);
    max-inline-size: calc(100vw - 24px);
  }
  .open {
    padding-inline-end: 6px;
  }
  .badge {
    border: 0;
    border-radius: 999px;
    padding: 4px 10px;
    background: var(--color-primary);
    color: var(--color-primary-text);
    font: inherit;
    font-weight: 600;
    cursor: pointer;
  }
  .note {
    color: var(--color-text-muted);
  }
  .reset {
    border: 1px solid var(--color-border);
    border-radius: 999px;
    padding: 3px 10px;
    background: transparent;
    color: var(--color-text);
    font: inherit;
    cursor: pointer;
    white-space: nowrap;
  }
  .reset:hover {
    background: var(--color-hover);
  }
  .badge:hover {
    background: var(--color-primary-hover);
  }
  @media (max-width: 48rem) {
    :global(body:has(.dock)) .demo {
      inset-block-end: 92px;
    }
  }
  @media (max-width: 640px) {
    .note {
      display: none;
    }
  }
</style>
