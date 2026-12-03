<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { api } from './lib/api';
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { notice } from './lib/notice.svelte';
  import { router } from './lib/router.svelte';
  import { routePath } from './lib/route';
  import { errorMessage } from './lib/errors';
  import { formatBytes, formatCount } from './lib/format';
  import ServerInfo from './ServerInfo.svelte';

  interface Collation {
    name: string;
    charset: string;
    default: boolean;
  }

  const t = $derived(i18n.t);
  let creating = $state(false);
  let name = $state('');
  let collation = $state('');
  let collations = $state<Collation[]>([]);
  let busy = $state(false);

  async function startCreate() {
    creating = true;
    if (!collations.length) {
      const res = await api<{ default: string; collations: Collation[] }>('GET', '/api/collations');
      collations = res.collations;
      collation = res.default;
    }
  }

  async function create(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      const db = name.trim();
      const sql = await nav.createDatabase(db, collation);
      notice.show({ kind: 'success', text: t('db.created', { name: db }), sql });
      creating = false;
      name = '';
      router.go({ db });
    } catch (err) {
      notice.show({ kind: 'error', text: errorMessage(t, err) });
    } finally {
      busy = false;
    }
  }
</script>

<section class="view" data-testid="server-view">
  <div class="head">
    <h1>{t('db.list_title')}</h1>
    {#if !creating}
      <button class="btn btn-primary" type="button" onclick={startCreate} data-testid="db-create">{t('db.create')}</button>
    {/if}
  </div>

  {#if creating}
    <form class="create" onsubmit={create} data-testid="db-create-form">
      <label>
        <span>{t('db.name')}</span>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="input" bind:value={name} required maxlength="64" autofocus data-testid="db-create-name" />
      </label>
      <label>
        <span>{t('db.collation')}</span>
        <select class="input" bind:value={collation} data-testid="db-create-collation">
          {#each collations as c (c.name)}
            <option value={c.name}>{c.name}</option>
          {/each}
        </select>
      </label>
      <div class="buttons">
        <button class="btn" type="button" onclick={() => (creating = false)}>{t('dialog.cancel')}</button>
        <button class="btn btn-primary" type="submit" disabled={busy || !name.trim()} data-testid="db-create-submit">{t('db.create')}</button>
      </div>
    </form>
  {/if}

  <div class="columns">
    <div class="main-col">
      {#if nav.databases}
        {#if nav.databases.length === 0}
          <p class="muted">{t('db.none')}</p>
        {:else}
          <div class="scroll">
            <table class="list" data-testid="db-table">
              <thead>
                <tr>
                  <th>{t('db.name')}</th>
                  <th class="num">{t('db.tables')}</th>
                  <th class="num">{t('db.size')}</th>
                </tr>
              </thead>
              <tbody>
                {#each nav.databases as d (d.name)}
                  <tr>
                    <td>
                      <a
                        href={routePath({ db: d.name })}
                        onclick={(e) => {
                          if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
                          e.preventDefault();
                          router.go({ db: d.name });
                        }}>{d.name}</a
                      >
                    </td>
                    <td class="num">{formatCount(d.tables, i18n.locale)}</td>
                    <td class="num">{formatBytes(d.size, i18n.locale)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      {/if}
    </div>
    <aside class="info-col"><ServerInfo /></aside>
  </div>
</section>

<style>
  .view {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .head {
    display: flex;
    gap: var(--space-3);
    align-items: center;
    justify-content: space-between;
  }
  h1 {
    margin: 0;
    font-size: 1.3rem;
  }
  .create {
    display: grid;
    grid-template-columns: 1fr 1fr auto;
    gap: var(--space-3);
    align-items: end;
    padding: var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .create label {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .create label span {
    color: var(--color-text-muted);
  }
  .buttons {
    display: flex;
    gap: var(--space-2);
  }
  .scroll {
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .columns {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(16rem, 24rem);
    gap: var(--space-3);
    align-items: start;
  }
  .main-col {
    min-inline-size: 0;
  }
  @media (max-width: 64rem) {
    .columns {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 40rem) {
    .create {
      grid-template-columns: 1fr;
    }
  }
</style>
