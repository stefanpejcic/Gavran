<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { clearHistory, deleteSaved, loadHistory, loadSaved, type HistoryEntry, type SavedQuery } from './lib/history';
  import { i18n } from './lib/locale.svelte';

  // tab picks the list; refresh changes when a run or a save added to it
  let {
    tab,
    refresh,
    onpick,
  }: { tab: 'history' | 'saved'; refresh: number; onpick: (sql: string, db: string) => void } = $props();

  const t = $derived(i18n.t);
  let filter = $state('');
  let history = $state<HistoryEntry[]>([]);
  let saved = $state<SavedQuery[]>([]);

  $effect(() => {
    void refresh;
    history = loadHistory();
    saved = loadSaved();
  });

  const needle = $derived(filter.trim().toLowerCase());
  const shownHistory = $derived(history.filter((e) => !needle || e.sql.toLowerCase().includes(needle) || e.db.toLowerCase().includes(needle)));
  const shownSaved = $derived(saved.filter((q) => !needle || q.name.toLowerCase().includes(needle) || q.sql.toLowerCase().includes(needle)));
  const when = (at: number) => new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'short', timeStyle: 'short' }).format(at);
</script>

<section class="library" data-testid="query-{tab}">
  <div class="bar">
    <input class="input" type="search" bind:value={filter} placeholder={t('history.filter')} aria-label={t('history.filter')} data-testid="query-library-filter" />
    {#if tab === 'history' && history.length}
      <button class="btn" type="button" onclick={() => (clearHistory(), (history = []))} data-testid="history-clear">{t('history.clear')}</button>
    {/if}
  </div>
  {#if tab === 'history'}
    {#if shownHistory.length === 0}
      <p class="muted">{t('history.empty')}</p>
    {/if}
    <ul>
      {#each shownHistory as e (e.at + e.db + e.sql)}
        <li data-testid="history-entry">
          <button class="pick" type="button" onclick={() => onpick(e.sql, e.db)} title={t('history.load')}>
            <span class="meta">
              <span class:failed={!e.ok}>{when(e.at)}</span>
              {#if e.db}<span class="db">{e.db}</span>{/if}
            </span>
            <code>{e.sql.length > 300 ? e.sql.slice(0, 300) + '…' : e.sql}</code>
          </button>
        </li>
      {/each}
    </ul>
  {:else}
    {#if shownSaved.length === 0}
      <p class="muted">{t('history.saved_empty')}</p>
    {/if}
    <ul>
      {#each shownSaved as q (q.name)}
        <li data-testid="saved-entry">
          <button class="pick" type="button" onclick={() => onpick(q.sql, q.db)} title={t('history.load')}>
            <span class="meta">
              <strong>{q.name}</strong>
              {#if q.db}<span class="db">{q.db}</span>{/if}
            </span>
            <code>{q.sql.length > 300 ? q.sql.slice(0, 300) + '…' : q.sql}</code>
          </button>
          <button class="btn btn-danger-outline" type="button" onclick={() => (saved = deleteSaved(q.name))} aria-label={t('history.delete', { name: q.name })} data-testid="saved-delete"
            >{t('structure.drop')}</button
          >
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .library {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    max-block-size: 40dvh;
    padding: var(--space-2);
    overflow: auto;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .bar {
    display: flex;
    gap: var(--space-2);
  }
  .bar .input {
    flex: 1;
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
  }
  .pick {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 0.15rem;
    min-inline-size: 0;
    padding: var(--space-1) var(--space-2);
    color: inherit;
    text-align: start;
    background: none;
    border: 1px solid transparent;
    border-radius: var(--radius);
    cursor: pointer;
  }
  .pick:hover,
  .pick:focus-visible {
    background: var(--color-hover);
    border-color: var(--color-border);
  }
  .meta {
    display: flex;
    gap: var(--space-2);
    font-size: 0.8rem;
    color: var(--color-text-muted);
  }
  .failed {
    color: var(--color-danger);
  }
  .db {
    padding-inline: 0.35rem;
    background: var(--color-hover);
    border-radius: var(--radius);
  }
  code {
    overflow: hidden;
    font-family: var(--font-mono);
    font-size: 0.85rem;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-block-size: 4.5em;
  }
</style>
