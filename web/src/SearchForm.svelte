<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { tableId } from './lib/schemas';
  import { api } from './lib/api';
  import { errorMessage } from './lib/errors';
  import { formatCount } from './lib/format';
  import { i18n } from './lib/locale.svelte';
  import { router } from './lib/router.svelte';
  import { href } from './lib/route';

  let { db, onclose }: { db: string; onclose: () => void } = $props();

  interface Hit {
    table: string;
    schema?: string;
    count: number;
    error?: { number?: number; message: string };
  }

  const t = $derived(i18n.t);
  let term = $state('');
  let searched = $state('');
  let hits = $state<Hit[] | null>(null);
  let busy = $state(false);
  let error = $state<unknown>(null);
  const total = $derived((hits ?? []).reduce((n, h) => n + h.count, 0));

  async function run(e: SubmitEvent) {
    e.preventDefault();
    const q = term.trim();
    if (!q) return;
    busy = true;
    error = null;
    try {
      hits = await api<Hit[]>('POST', `/api/databases/${encodeURIComponent(db)}/search`, { term: q });
      searched = q;
    } catch (err) {
      error = err;
    } finally {
      busy = false;
    }
  }
</script>

<section class="search-panel" data-testid="db-search">
  <form onsubmit={run}>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" type="search" bind:value={term} placeholder={t('search.placeholder')} aria-label={t('search.placeholder')} autofocus data-testid="db-search-term" />
    <button class="btn btn-primary" type="submit" disabled={busy || !term.trim()} data-testid="db-search-run">{t('search.run')}</button>
    <button class="btn" type="button" onclick={onclose}>{t('maintain.close')}</button>
  </form>
  {#if error}
    <p class="error" role="alert">{errorMessage(t, error)}</p>
  {:else if busy}
    <p class="muted" role="status">{t('search.running')}</p>
  {:else if hits}
    <p class="muted" data-testid="db-search-summary">{t('search.summary', { count: total, tables: hits.filter((h) => h.count).length, term: searched })}</p>
    {#if hits.length}
      <table class="list" data-testid="db-search-results">
        <tbody>
          {#each hits as h (tableId({ name: h.table, schema: h.schema }))}
            <tr data-testid="db-search-hit">
              <td>
                <a
                  href={href({ db, table: h.table, schema: h.schema, search: searched })}
                  onclick={(e) => {
                    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
                    e.preventDefault();
                    router.go({ db, table: h.table, schema: h.schema, search: searched });
                  }}>{tableId({ name: h.table, schema: h.schema })}</a
                >
              </td>
              <td class="num">
                {#if h.error}
                  <span class="error-text">{h.error.number ? `${h.error.number}: ` : ''}{h.error.message}</span>
                {:else}
                  {t('search.matches', { count: h.count, n: formatCount(h.count, i18n.locale) })}
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  {/if}
</section>

<style>
  .search-panel {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  form {
    display: flex;
    gap: var(--space-2);
  }
  form .input {
    flex: 1;
  }
  p {
    margin: 0;
  }
  .error,
  .error-text {
    color: var(--color-danger);
  }
</style>
