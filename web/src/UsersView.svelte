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
  import { dialog } from './lib/dialog.svelte';
  import { nav } from './lib/nav.svelte';
  import { SvelteSet } from 'svelte/reactivity';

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
      // an open privileges window follows the account it shows, so Lock turns into Unlock
      if (privileges) privileges = list.find((a) => keyOf(a) === keyOf(privileges!)) ?? null;
    } catch (e) {
      failed = e;
    }
  }

  const keyOf = (a: AccountInfo) => JSON.stringify([a.user, a.host, a.role]);
  const selected = new SvelteSet<string>();
  const selectedAccounts = $derived((list ?? []).filter((a) => selected.has(keyOf(a))));

  function toggleAll(on: boolean) {
    for (const a of shown) {
      if (on) selected.add(keyOf(a));
      else selected.delete(keyOf(a));
    }
  }

  // one confirm for all selected accounts, then one DROP per account, the way the server runs them
  async function dropSelected() {
    const targets = selectedAccounts;
    try {
      const shownSQL: string[] = [];
      for (const a of targets) shownSQL.push((await api<{ sql: string }>('POST', '/api/users/drop', { user: a.user, host: a.host, role: a.role, preview: true })).sql);
      const ok = await dialog.confirm({ title: t('users.drop_selected_title', { count: targets.length }), sql: shownSQL.join(';\n'), confirm: t('structure.drop'), danger: true });
      if (!ok) return;
      const ran: string[] = [];
      for (const a of targets) {
        ran.push((await api<{ sql: string }>('POST', '/api/users/drop', { user: a.user, host: a.host, role: a.role })).sql);
        selected.delete(keyOf(a));
      }
      notice.show({ kind: 'success', text: t('users.done'), sql: ran.join(';\n') });
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
    void load();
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
            <th class="pick">
              <input
                type="checkbox"
                checked={shown.length > 0 && shown.every((a) => selected.has(keyOf(a)))}
                onchange={(e) => toggleAll(e.currentTarget.checked)}
                aria-label={t('users.select_all')}
                data-testid="users-select-all"
              />
            </th>
            <th>{t('users.user')}</th>
            {#if !nav.postgres}<th>{t('users.host')}</th>{/if}
            <th>{t('users.password')}</th>
            <th>{t('users.global')}</th>
            <th>{t('users.grant_column')}</th>
            <th>{t('users.action')}</th>
          </tr>
        </thead>
        <tbody>
          {#each shown as a (keyOf(a))}
            <tr data-testid="users-row">
              <td class="pick">
                <input
                  type="checkbox"
                  checked={selected.has(keyOf(a))}
                  onchange={(e) => (e.currentTarget.checked ? selected.add(keyOf(a)) : selected.delete(keyOf(a)))}
                  aria-label={t('users.select', { name: accountLabel(a) })}
                  data-testid="users-select"
                />
              </td>
              <td>
                {a.user || t('users.anonymous')}
                {#if a.role}<span class="tag">{t('users.kind_role')}</span>{/if}
                {#if a.locked && !a.role}<span class="tag">{t('users.locked')}</span>{/if}
                {#if a.expired && !a.role}<span class="tag">{t('users.expired')}</span>{/if}
              </td>
              {#if !nav.postgres}<td>{a.host}</td>{/if}
              <td>{a.role ? '–' : a.password ? t('users.yes') : t('users.no')}</td>
              <td><code>{a.global}</code></td>
              <td>{a.grant ? t('users.yes') : t('users.no')}</td>
              <td>
                <button class="link-btn" type="button" onclick={() => (privileges = a)} data-testid="users-privileges">{t('users.edit_privileges')}</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="bar with-selected">
      <span class="muted">{t('users.with_selected', { count: selectedAccounts.length })}</span>
      <button class="btn btn-danger-outline" type="button" disabled={!selectedAccounts.length} onclick={dropSelected} data-testid="users-drop-selected">{t('users.drop_selected')}</button>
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
  {@const a = privileges}
  <PrivilegesPanel account={a} {roles} onclose={() => (privileges = null)}>
    {#snippet head()}
      {#if !a.role}
        <div class="account-actions" data-testid="account-actions">
          <button class="btn" type="button" onclick={() => (form = { mode: 'password', account: a })} data-testid="users-password">{t('users.password')}</button>
          <button class="btn" type="button" onclick={() => (form = { mode: 'rename', account: a })} data-testid="users-rename">{t('users.login_info')}</button>
          <button
            class="btn"
            type="button"
            onclick={() => act('option', a, { option: a.locked ? 'unlock' : 'lock' }, a.locked ? t('users.unlock_title', { name: accountLabel(a) }) : t('users.lock_title', { name: accountLabel(a) }))}
            data-testid="users-lock">{a.locked ? t('users.unlock') : t('users.lock')}</button
          >
        </div>
      {/if}
    {/snippet}
  </PrivilegesPanel>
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
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .pick {
    inline-size: 2rem;
  }
  .with-selected {
    padding-inline-start: var(--space-2);
  }
  .link-btn {
    padding: 0;
    color: var(--color-link);
    background: none;
    border: 0;
    font: inherit;
    cursor: pointer;
    white-space: nowrap;
  }
  .link-btn:hover {
    text-decoration: underline;
  }
  .account-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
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
