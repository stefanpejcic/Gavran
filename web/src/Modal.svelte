<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { i18n } from './lib/locale.svelte';
  import { errorMessage } from './lib/errors';

  let {
    title,
    submit,
    onsubmit,
    onclose,
    error = null,
    wide = false,
    disabled = false,
    testid,
    children,
  }: {
    title: string;
    submit: string;
    onsubmit: () => Promise<void> | void;
    onclose: () => void;
    error?: unknown;
    wide?: boolean;
    // the submit button waits until the form has what it needs
    disabled?: boolean;
    testid: string;
    children: Snippet;
  } = $props();

  const t = $derived(i18n.t);
  let el = $state<HTMLDialogElement>();
  let busy = $state(false);

  $effect(() => {
    if (el && !el.open) el.showModal();
  });

  async function handle(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      await onsubmit();
    } finally {
      busy = false;
    }
  }
</script>

<dialog bind:this={el} class="modal" class:wide aria-label={title} oncancel={(e) => (e.preventDefault(), onclose())} data-testid={testid}>
  <form onsubmit={handle}>
    <h2>{title}</h2>
    <div class="form-fields">
      {@render children()}
    </div>
    {#if error}
      <p class="form-error" role="alert" data-testid="{testid}-error">{errorMessage(t, error)}</p>
    {/if}
    <div class="modal-buttons">
      <button class="btn" type="button" onclick={onclose}>{t('dialog.cancel')}</button>
      <button class="btn btn-primary" type="submit" disabled={busy || disabled} data-testid="{testid}-submit">{submit}</button>
    </div>
  </form>
</dialog>
