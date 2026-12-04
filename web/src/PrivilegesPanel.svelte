<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { errorMessage } from './lib/errors';
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { notice } from './lib/notice.svelte';
  import type { Structure } from './lib/table';
  import { tablePath } from './lib/table';
  import { accountLabel, COLUMN_PRIVILEGES, type AccountInfo, type GrantsInfo } from './lib/users';
  import { loadSchemas } from './lib/schemas';
  import Modal from './Modal.svelte';
  import type { Snippet } from 'svelte';

  let { account, roles, onclose, head }: { account: AccountInfo; roles: AccountInfo[]; onclose: () => void; head?: Snippet } = $props();

  const t = $derived(i18n.t);
  const who = $derived({ user: account.user, host: account.host, role: account.role });
  let info = $state<GrantsInfo | null>(null);
  let failed = $state<unknown>(null);
  let error = $state<unknown>(null);
  let level = $state<'global' | 'database' | 'schema' | 'table'>('database');
  // on PostgreSQL a table sits in a schema of its database, and schemas take grants of their own
  const pg = nav.postgres;
  let schema = $state('public');
  let schemas = $state<string[]>(['public']);
  let database = $state('');
  let table = $state('');
  let columns = $state<string[]>([]);
  let picked = $state<string[]>([]);
  let chosenColumns = $state<string[]>([]);
  let grantOption = $state(false);
  let role = $state('');

  const offered = $derived(chosenColumns.length ? COLUMN_PRIVILEGES : (info?.privileges[level] ?? []));
  const tables = $derived(
    database ? (nav.tablesOf(database) ?? []).filter((x) => !pg || (x.schema ?? 'public') === schema).map((x) => x.name) : [],
  );

  onMount(() => void load());

  async function load() {
    try {
      info = await api<GrantsInfo>('GET', `/api/users/grants?user=${encodeURIComponent(account.user)}&host=${encodeURIComponent(account.host)}`);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  $effect(() => {
    if (database) void nav.loadTables(database);
    if (database && pg) void loadSchemas(database).then((l) => (schemas = l));
  });

  $effect(() => {
    // the columns of the chosen table, for privileges on single columns
    columns = [];
    chosenColumns = [];
    if (level !== 'table' || !database || !table) return;
    api<Structure>('GET', `${tablePath(database, table, pg ? schema : undefined)}/structure`)
      .then((s) => (columns = s.columns.map((c) => c.name)))
      .catch(() => {});
  });

  async function revoke(line: number) {
    try {
      const ran = await applyDDL('/api/users/revoke', { ...who, line }, { title: t('users.revoke_title'), confirm: t('users.revoke'), danger: true }, t('users.done'));
      if (ran !== null) void load();
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }

  async function grant() {
    error = null;
    const g = {
      privileges: picked.filter((p) => offered.includes(p)),
      database: level === 'global' ? '' : database,
      table: level === 'table' ? table : '',
      columns: level === 'table' ? chosenColumns : [],
      schema: pg && (level === 'schema' || level === 'table') ? schema : '',
      grantOption,
    };
    try {
      const ran = await applyDDL('/api/users/grant', { ...who, grant: g }, { title: t('users.grant_title'), confirm: t('users.grant') }, t('users.done'));
      if (ran !== null) {
        picked = [];
        void load();
      }
    } catch (e) {
      error = e;
    }
  }

  async function grantRole() {
    const r = roles.find((x) => accountLabel(x) === role);
    if (!r) return;
    try {
      const ran = await applyDDL(
        '/api/users/grant-role',
        { ...who, grantRole: { user: r.user, host: r.host, role: true } },
        { title: t('users.grant_role_title'), confirm: t('users.grant') },
        t('users.done'),
      );
      if (ran !== null) void load();
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }
</script>

<Modal title={t('users.privileges_title', { name: accountLabel(account) })} submit={t('users.grant')} onsubmit={grant} {onclose} {error} wide testid="privileges">
  {@render head?.()}
  {#if failed}
    <p class="error" role="alert">{errorMessage(t, failed)}</p>
  {:else if info}
    <ul class="grants" data-testid="grant-lines">
      {#each info.grants as g, i (g.text)}
        <li data-testid="grant-line">
          <code>{g.text}</code>
          {#if pg && g.on}<span class="muted on">{g.on}</span>{/if}
          {#if g.revocable}
            <button class="btn btn-danger-outline" type="button" onclick={() => revoke(i)} data-testid="grant-revoke">{t('users.revoke')}</button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  <fieldset class="box">
    <legend>{t('users.grant_title')}</legend>
    <div class="row">
      <label class="form-field">
        <span>{t('users.level')}</span>
        <select class="input" bind:value={level} data-testid="grant-level">
          <option value="global">{pg ? t('users.level_attributes') : t('users.level_global')}</option>
          <option value="database">{t('users.level_database')}</option>
          {#if pg}<option value="schema">{t('users.level_schema')}</option>{/if}
          <option value="table">{t('users.level_table')}</option>
        </select>
      </label>
      {#if level !== 'global'}
        <label class="form-field">
          <span>{t('sql.database')}</span>
          <select class="input" bind:value={database} required data-testid="grant-database">
            <option value=""></option>
            {#each nav.databases ?? [] as d (d.name)}<option value={d.name}>{d.name}</option>{/each}
          </select>
        </label>
      {/if}
      {#if pg && (level === 'schema' || level === 'table')}
        <label class="form-field">
          <span>{t('structure.schema')}</span>
          <select class="input" bind:value={schema} required data-testid="grant-schema">
            {#each schemas as s (s)}<option value={s}>{s}</option>{/each}
          </select>
        </label>
      {/if}
      {#if level === 'table'}
        <label class="form-field">
          <span>{t('trigger.table')}</span>
          <select class="input" bind:value={table} required data-testid="grant-table">
            <option value=""></option>
            {#each tables as x (x)}<option value={x}>{x}</option>{/each}
          </select>
        </label>
      {/if}
    </div>
    {#if columns.length}
      <div class="form-field">
        <span>{t('users.columns')}</span>
        <div class="checks">
          {#each columns as c (c)}
            <label class="form-check"><input type="checkbox" value={c} bind:group={chosenColumns} data-testid="grant-column-{c}" /> {c}</label>
          {/each}
        </div>
      </div>
    {/if}
    <div class="checks privs" data-testid="grant-privileges">
      {#each offered as p (p)}
        <label class="form-check"><input type="checkbox" value={p} bind:group={picked} data-testid="grant-priv-{p.replaceAll(' ', '_')}" /> {p}</label>
      {/each}
    </div>
    {#if !(pg && level === 'global')}
      <label class="form-check"><input type="checkbox" bind:checked={grantOption} data-testid="grant-option" /> {t('users.grant_option')}</label>
    {/if}
  </fieldset>

  {#if !account.role && roles.length}
    <div class="role">
      <select class="input" bind:value={role} aria-label={t('users.role')} data-testid="grant-role-pick">
        <option value="">{t('users.role')}</option>
        {#each roles as r (accountLabel(r))}<option value={accountLabel(r)}>{accountLabel(r)}</option>{/each}
      </select>
      <button class="btn" type="button" disabled={!role} onclick={grantRole} data-testid="grant-role">{t('users.grant_role')}</button>
    </div>
  {/if}
</Modal>

<style>
  .grants {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .grants li {
    display: flex;
    gap: 0.5rem;
    align-items: center;
    justify-content: space-between;
  }
  .on {
    margin-inline-start: auto;
    font-size: 0.85rem;
  }
  .grants code {
    font-family: var(--font-mono);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .box {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    margin: 0;
    padding: 0.75rem;
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.75rem;
  }
  .checks {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1rem;
  }
  .privs {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr));
  }
  .role {
    display: flex;
    gap: 0.5rem;
  }
  .error {
    color: var(--color-danger);
  }
</style>
