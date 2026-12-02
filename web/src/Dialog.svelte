<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { dialog } from './lib/dialog.svelte';

  const t = $derived(i18n.t);
  let el = $state<HTMLDialogElement>();
  const ask = $derived(dialog.current);

  $effect(() => {
    if (!el) return;
    if (ask && !el.open) el.showModal();
    else if (!ask && el.open) el.close();
  });
</script>

<dialog
  bind:this={el}
  class="modal"
  aria-labelledby="dialog-title"
  oncancel={(e) => (e.preventDefault(), dialog.answer(false))}
  data-testid="dialog"
>
  {#if ask}
    <form
      onsubmit={(e) => {
        e.preventDefault();
        dialog.answer(true);
      }}
    >
      <h2 id="dialog-title">{ask.title}</h2>
      {#if ask.text}<p>{ask.text}</p>{/if}
      {#if ask.sql}
        <p class="muted">{t('dialog.will_run')}</p>
        <pre class="sql" data-testid="dialog-sql">{ask.sql}</pre>
      {/if}
      <div class="modal-buttons">
        <button class="btn" type="button" onclick={() => dialog.answer(false)} data-testid="dialog-cancel">{t('dialog.cancel')}</button>
        <button class="btn {ask.danger ? 'btn-danger' : 'btn-primary'}" type="submit" data-testid="dialog-confirm">{ask.confirm}</button>
      </div>
    </form>
  {/if}
</dialog>
