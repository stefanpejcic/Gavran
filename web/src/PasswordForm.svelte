<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { ApiError } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { i18n } from './lib/locale.svelte';
  import Modal from './Modal.svelte';

  let { onclose }: { onclose: () => void } = $props();

  const t = $derived(i18n.t);
  let password = $state('');
  let again = $state('');
  let error = $state<unknown>(null);

  async function save() {
    error = null;
    if (password !== again) {
      error = new ApiError('account.mismatch', 400);
      return;
    }
    try {
      const ran = await applyDDL('/api/account/password', { password }, { title: t('users.own_password'), confirm: t('structure.apply') }, t('users.own_password_done'));
      if (ran !== null) onclose();
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={t('users.own_password')} submit={t('structure.apply')} onsubmit={save} {onclose} {error} testid="own-password">
  <label class="form-field">
    <span>{t('users.new_password')}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" type="password" bind:value={password} required autocomplete="new-password" autofocus data-testid="own-password-new" />
  </label>
  <label class="form-field">
    <span>{t('users.repeat_password')}</span>
    <input class="input" type="password" bind:value={again} required autocomplete="new-password" data-testid="own-password-again" />
  </label>
</Modal>
