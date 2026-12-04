<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { applyDDL } from './lib/ddl';
  import { i18n } from './lib/locale.svelte';
  import { accountLabel, type AccountInfo } from './lib/users';
  import { nav } from './lib/nav.svelte';
  import Modal from './Modal.svelte';

  // create makes an account, role makes a role, password sets one, rename moves an account
  let {
    mode,
    account = null,
    onclose,
    ondone,
  }: { mode: 'create' | 'role' | 'password' | 'rename'; account?: AccountInfo | null; onclose: () => void; ondone: () => void } = $props();

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let user = $state(mode === 'rename' ? (account?.user ?? '') : '');
  // svelte-ignore state_referenced_locally
  let host = $state(mode === 'rename' ? (account?.host ?? '%') : '%');
  let password = $state('');
  let error = $state<unknown>(null);
  // a PostgreSQL role has no host
  const pg = nav.postgres;

  const titles = $derived({
    create: t('users.create'),
    role: t('users.create_role'),
    password: t('users.password_title', { name: account ? accountLabel(account) : '' }),
    rename: t('users.rename_title', { name: account ? accountLabel(account) : '' }),
  });

  function generate() {
    const b = new Uint8Array(18);
    crypto.getRandomValues(b);
    password = btoa(String.fromCharCode(...b)).replace(/[+/=]/g, '');
  }

  async function save() {
    error = null;
    const who = account ? { user: account.user, host: account.host, role: account.role } : {};
    const body =
      mode === 'create'
        ? { user: user.trim(), host: pg ? '' : host.trim(), password }
        : mode === 'role'
          ? { name: user.trim() }
          : mode === 'password'
            ? { ...who, password }
            : { ...who, to: { user: user.trim(), host: pg ? '' : host.trim() } };
    try {
      const ran = await applyDDL(`/api/users/${mode}`, body, { title: titles[mode], confirm: t('structure.apply') }, t('users.done'));
      if (ran !== null) ondone();
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={titles[mode]} submit={t('structure.apply')} onsubmit={save} {onclose} {error} testid="account-form">
  {#if mode !== 'password'}
    <div class="row">
      <label class="form-field">
        <span>{mode === 'role' ? t('users.role_name') : t('users.user')}</span>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="input" bind:value={user} required maxlength="80" autofocus autocomplete="off" data-testid="account-user" />
      </label>
      {#if mode !== 'role' && !pg}
        <label class="form-field">
          <span>{t('users.host')}</span>
          <input class="input" bind:value={host} required maxlength="255" list="account-hosts" data-testid="account-host" />
          <datalist id="account-hosts">
            {#each ['%', 'localhost', '127.0.0.1'] as h (h)}<option value={h}></option>{/each}
          </datalist>
        </label>
      {/if}
    </div>
    {#if mode !== 'role' && !pg}<p class="muted hint">{t('users.host_hint')}</p>{/if}
  {/if}
  {#if mode === 'create' || mode === 'password'}
    <label class="form-field">
      <span>{t('users.password')}</span>
      <div class="pw">
        <input class="input" bind:value={password} required autocomplete="new-password" data-testid="account-password" />
        <button class="btn" type="button" onclick={generate} data-testid="account-generate">{t('users.generate')}</button>
      </div>
    </label>
  {/if}
</Modal>

<style>
  .row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.75rem;
  }
  .pw {
    display: flex;
    gap: 0.5rem;
  }
  .pw .input {
    flex: 1;
    font-family: var(--font-mono);
  }
  .hint {
    margin: 0;
    font-size: 0.85rem;
  }
</style>
