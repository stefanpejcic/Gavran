<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { errorMessage } from './lib/errors';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { accountLabel, type AccountInfo } from './lib/users';
  import AccountForm from './AccountForm.svelte';
  import PrivilegesPanel from './PrivilegesPanel.svelte';

  const t = $derived(i18n.t);
  let list = $state<AccountInfo[] | null>(null);
  let failed = $state<unknown>(null);
  let filter = $state('');
  let form = $state<{ mode: 'create' | 'role' | 'password' | 'rename'; account?: AccountInfo } | null>(null);
  let privileges = $state<AccountInfo | null>(null);

  const needle = $derived(filter.trim().toLowerCase());
  const shown = $derived((list ?? []).filter((a) => !needle || accountLabel(a).toLowerCase().includes(needle)));
  const roles = $derived((list ?? []).filter((a) => a.role));

  onMount(() => void load());

  async function load() {
    try {
      list = await api<AccountInfo[]>('GET', '/api/users');
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  async function act(op: string, a: AccountInfo, extra: Record<string, unknown>, title: string, danger = false) {
    try {
      const ran = await applyDDL(`/api/users/${op}`, { user: a.user, host: a.host, role: a.role, ...extra }, { title, confirm: t('structure.apply'), danger }, t('users.done'));
      if (ran !== null) void load();
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }
</script>

<div class="users" data-testid="users">
  <div class="bar">
    <input class="input" type="search" bind:value={filter} placeholder={t('server.filter')} aria-label={t('server.filter')} data-testid="users-filter" />
    <span class="spacer"></span>
    <button class="btn btn-primary" type="button" onclick={() => (form = { mode: 'create' })} data-testid="users-create">{t('users.create')}</button>
    <button class="btn" type="button" onclick={() => (form = { mode: 'role' })} data-testid="users-create-role">{t('users.create_role')}</button>
  </div>
  {#if failed}
    <p class="error" role="alert" data-testid="users-error">{errorMessage(t, failed)}</p>
    <p class="muted">{t('users.need_privilege')}</p>
  {:else if list}
    <div class="scroll">
      <table class="list" data-testid="users-table">
        <thead>
          <tr>
            <th>{t('users.user')}</th>
            <th>{t('users.host')}</th>
            <th>{t('table.type')}</th>
            <th>{t('users.state')}</th>
            <th>{t('users.plugin')}</th>
            <th aria-label={t('routine.actions')}></th>
          </tr>
        </thead>
        <tbody>
          {#each shown as a (accountLabel(a) + a.role)}
            <tr data-testid="users-row">
              <td>{a.user || t('users.anonymous')}</td>
              <td>{a.host}</td>
              <td>{a.role ? t('users.kind_role') : t('users.kind_account')}</td>
              <td>
                {#if a.locked && !a.role}<span class="tag">{t('users.locked')}</span>{/if}
                {#if a.expired && !a.role}<span class="tag">{t('users.expired')}</span>{/if}
              </td>
              <td>{a.plugin}</td>
              <td class="actions">
                <button class="btn" type="button" onclick={() => (privileges = a)} data-testid="users-privileges">{t('users.privileges')}</button>
                {#if !a.role}
                  <button class="btn" type="button" onclick={() => (form = { mode: 'password', account: a })} data-testid="users-password">{t('users.password')}</button>
                  <button
                    class="btn"
                    type="button"
                    onclick={() => act('option', a, { option: a.locked ? 'unlock' : 'lock' }, a.locked ? t('users.unlock_title', { name: accountLabel(a) }) : t('users.lock_title', { name: accountLabel(a) }))}
                    data-testid="users-lock">{a.locked ? t('users.unlock') : t('users.lock')}</button
                  >
                  <button class="btn" type="button" onclick={() => (form = { mode: 'rename', account: a })} data-testid="users-rename">{t('structure.rename')}</button>
                {/if}
                <button
                  class="btn btn-danger-outline"
                  type="button"
                  onclick={() => act('drop', a, {}, t('users.drop_title', { name: accountLabel(a) }), true)}
                  data-testid="users-drop">{t('structure.drop')}</button
                >
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

{#if form}
  <AccountForm
    mode={form.mode}
    account={form.account ?? null}
    onclose={() => (form = null)}
    ondone={() => {
      form = null;
      void load();
    }}
  />
{/if}
{#if privileges}
  <PrivilegesPanel account={privileges} {roles} onclose={() => (privileges = null)} />
{/if}

<style>
  .users {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: center;
  }
  .bar .input {
    max-inline-size: 20rem;
  }
  .spacer {
    flex: 1;
  }
  .scroll {
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    justify-content: flex-end;
  }
  .tag {
    margin-inline-end: var(--space-1);
    padding-inline: 0.35rem;
    font-size: 0.8rem;
    background: var(--color-hover);
    border-radius: var(--radius);
  }
  .error {
    margin: 0;
    color: var(--color-danger);
  }
</style>
