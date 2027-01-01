<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { errorMessage } from './lib/errors';
  import { i18n } from './lib/locale.svelte';
  import { tablePath } from './lib/table';
  import { type AccountInfo, type PrivilegeHolder } from './lib/users';
  import PrivilegesPanel from './PrivilegesPanel.svelte';

  let { db, table = '', schema }: { db: string; table?: string; schema?: string } = $props();

  const t = $derived(i18n.t);
  let holders = $state<PrivilegeHolder[] | null>(null);
  let accounts = $state<AccountInfo[]>([]);
  let failed = $state<unknown>(null);
  let editing = $state<AccountInfo | null>(null);

  const roles = $derived(accounts.filter((a) => a.role));

  onMount(() => void load());

  async function load() {
    try {
      const path = table ? `${tablePath(db, table, schema)}/privileges` : `/api/databases/${encodeURIComponent(db)}/privileges`;
      [holders, accounts] = await Promise.all([api<PrivilegeHolder[]>('GET', path), api<AccountInfo[]>('GET', '/api/users')]);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  function edit(h: PrivilegeHolder) {
    editing = accounts.find((a) => a.user === h.user && a.host === h.host) ?? null;
  }
</script>

<section class="holders" data-testid="privilege-holders">
  <h2>{t(table ? 'holders.title_table' : 'holders.title_db', { name: table || db })}</h2>
  {#if failed}
    <p class="error" role="alert" data-testid="holders-error">{errorMessage(t, failed)}</p>
    <p class="muted">{t('users.need_privilege')}</p>
  {:else if holders === null}
    <!-- loading -->
  {:else if holders.length === 0}
    <p class="muted">{t('holders.none')}</p>
  {:else}
    <div class="scroll">
      <table class="list" data-testid="holders-table">
        <thead>
          <tr>
            <th>{t('users.user')}</th>
            <th>{t('users.host')}</th>
            <th>{t('holders.type')}</th>
            <th>{t('holders.privileges')}</th>
            <th>{t('users.grant')}</th>
            <th>{t('users.action')}</th>
          </tr>
        </thead>
        <tbody>
          {#each holders as h, i (i)}
            <tr data-testid="holder-row">
              <td>{h.user}</td>
              <td>{h.host}</td>
              <td>{t(`holders.level_${h.level}`)}{#if h.level !== 'global' && h.level !== 'column'}<span class="on">{h.on}</span>{/if}</td>
              <td><code>{h.privileges}</code></td>
              <td>{t(h.grant ? 'users.yes' : 'users.no')}</td>
              <td>
                <button class="link-btn" type="button" onclick={() => edit(h)} data-testid="holder-edit">{t('users.edit_privileges')}</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

{#if editing}
  <PrivilegesPanel account={editing} {roles} onclose={() => ((editing = null), void load())} />
{/if}

<style>
  h2 {
    margin-block: var(--space-3);
    font-size: 1.1rem;
  }
  .muted {
    color: var(--color-text-muted);
  }
  .error {
    color: var(--color-danger);
  }
  .on {
    margin-inline-start: var(--space-2);
    color: var(--color-text-muted);
    font-size: 0.85rem;
  }
  .scroll {
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  code {
    white-space: normal;
  }
  .link-btn {
    padding: 0;
    color: var(--color-link);
    background: none;
    border: 0;
    font: inherit;
    cursor: pointer;
  }
  .link-btn:hover {
    text-decoration: underline;
  }
</style>
