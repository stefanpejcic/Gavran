<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy } from 'svelte';
  import { api } from './lib/api';
  import { dialog } from './lib/dialog.svelte';
  import { errorMessage } from './lib/errors';
  import { formatBytes, formatCount, formatUptime } from './lib/format';
  import { i18n } from './lib/locale.svelte';
  import { notice } from './lib/notice.svelte';
  import { router } from './lib/router.svelte';
  import { href } from './lib/route';
  import { overview, pgOverview, type Listing } from './lib/serverinfo';
  import { nav } from './lib/nav.svelte';
  import ListingTable from './ListingTable.svelte';
  import UsersView from './UsersView.svelte';
  import ServerView from './ServerView.svelte';
  import ServerTransfer from './ServerTransfer.svelte';
  import SettingsPanels from './SettingsPanels.svelte';
  import { STATUS_TABS } from './lib/tabs';

  let { tab }: { tab: string } = $props();

  const TABS = ['overview', 'users', 'processes', 'variables', 'status', 'charsets', 'collations', 'engines', 'plugins', 'replication', 'databases', 'export', 'import', 'settings'];
  const t = $derived(i18n.t);
  const current = $derived(TABS.includes(tab) ? tab : 'overview');

  let lists = $state<Record<string, Listing | { error: unknown }>>({});
  let hideSleeping = $state(true);
  let autoRefresh = $state(false);
  let timer: ReturnType<typeof setInterval> | undefined;
  let binlog = $state<{ file: string; offset: number; list: Listing | null; error: unknown }>({ file: '', offset: 0, list: null, error: null });

  async function load(what: string) {
    try {
      lists[what] = await api<Listing>('GET', `/api/server/show/${what}`);
    } catch (e) {
      lists[what] = { error: e };
    }
  }

  // PostgreSQL has no binary logs or character set list, and its overview is one listing of its own
  const pg = $derived(nav.postgres);

  function need(): string[] {
    switch (current) {
      case 'overview':
        return pg ? ['overview'] : ['status', 'variables'];
      case 'replication':
        return pg ? ['primary', 'replica'] : ['primary', 'replica', 'binlogs'];
      case 'charsets':
      case 'collations':
        return pg ? ['collations'] : ['charsets', 'collations'];
      case 'users':
      case 'databases':
      case 'export':
      case 'import':
      case 'settings':
        return [];
      default:
        return [current];
    }
  }

  $effect(() => {
    for (const w of need()) void load(w);
  });

  $effect(() => {
    clearInterval(timer);
    if (autoRefresh && current === 'processes') timer = setInterval(() => void load('processes'), 5000);
  });

  onDestroy(() => clearInterval(timer));

  const ok = (w: string): Listing | null => {
    const l = lists[w];
    return l && 'rows' in l ? l : null;
  };
  const failure = (w: string): unknown => {
    const l = lists[w];
    return l && 'error' in l ? l.error : null;
  };

  const ov = $derived(!pg && ok('status') && ok('variables') ? overview(ok('status')!, ok('variables')!) : null);
  const pov = $derived(pg && ok('overview') ? pgOverview(ok('overview')!) : null);

  const processes = $derived.by(() => {
    const l = ok('processes');
    if (!l) return null;
    const cmd = l.columns.indexOf('Command');
    // a PostgreSQL session waiting for its next statement is idle, as a MySQL one sleeps
    return { columns: l.columns, rows: hideSleeping ? l.rows.filter((r) => r[cmd] !== 'Sleep' && r[cmd] !== 'Daemon' && r[cmd] !== 'idle') : l.rows };
  });

  async function kill(id: string, query: boolean) {
    const sql = pg ? `SELECT ${query ? 'pg_cancel_backend' : 'pg_terminate_backend'}(${id})` : `${query ? 'KILL QUERY' : 'KILL CONNECTION'} ${id}`;
    const yes = await dialog.confirm({ title: query ? t('server.kill_query_title', { id }) : t('server.kill_title', { id }), sql, confirm: t('server.kill'), danger: true });
    if (!yes) return;
    try {
      await api('POST', `/api/server/processes/${encodeURIComponent(id)}/kill`, { query });
      notice.show({ kind: 'success', text: t('server.killed', { id }), sql });
      void load('processes');
    } catch (e) {
      notice.show({ kind: 'error', text: errorMessage(t, e) });
    }
  }

  async function openBinlog(file: string, offset = 0) {
    binlog = { file, offset, list: null, error: null };
    try {
      binlog.list = await api<Listing>('GET', `/api/server/binlog?file=${encodeURIComponent(file)}&offset=${offset}`);
    } catch (e) {
      binlog.error = e;
    }
  }

  function go(e: MouseEvent, to: string) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    router.go({ server: to });
  }
</script>

<section class="view" data-testid="server-pages">
  {#if STATUS_TABS.includes(current)}
    <nav class="subtabs" aria-label={t('server.tab_status')}>
      {#each STATUS_TABS as x (x)}
        <a href={href({ server: x })} aria-current={x === current ? 'page' : undefined} onclick={(e) => go(e, x)} data-testid="status-tab-{x}">{t(`server.sub_${x}`)}</a>
      {/each}
    </nav>
  {/if}

  {#snippet failed(w: string)}
    {#if failure(w)}<p class="error" role="alert" data-testid="server-error-{w}">{errorMessage(t, failure(w))}</p>{/if}
  {/snippet}

  {#if current === 'overview' && pg}
    {@render failed('overview')}
    {#if pov}
      <div class="cards" data-testid="server-overview">
        <section class="card">
          <h2>{t('server.uptime')}</h2>
          <p class="big" data-testid="overview-uptime">{formatUptime(pov.uptime, i18n.locale)}</p>
          <dl>
            <dt>{t('server.started')}</dt>
            <dd>{new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' }).format(Date.now() - pov.uptime * 1000)}</dd>
            <dt>{t('server.version')}</dt>
            <dd>{pov.version}</dd>
          </dl>
        </section>
        <section class="card">
          <h2>{t('server.pg_sessions')}</h2>
          <p class="big" data-testid="overview-connections">{formatCount(pov.connections, i18n.locale)} / {formatCount(pov.maxConnections, i18n.locale)}</p>
          <dl>
            <dt>{t('server.running')}</dt>
            <dd>{formatCount(pov.active, i18n.locale)}</dd>
          </dl>
        </section>
        <section class="card">
          <h2>{t('server.pg_transactions')}</h2>
          <p class="big">{t('server.per_second', { n: ((pov.commits + pov.rollbacks) / Math.max(pov.uptime, 1)).toLocaleString(i18n.locale, { maximumFractionDigits: 2 }) })}</p>
          <dl>
            <dt>{t('server.pg_commits')}</dt>
            <dd>{formatCount(pov.commits, i18n.locale)}</dd>
            <dt>{t('server.pg_rollbacks')}</dt>
            <dd>{formatCount(pov.rollbacks, i18n.locale)}</dd>
            <dt>{t('server.pg_deadlocks')}</dt>
            <dd>{formatCount(pov.deadlocks, i18n.locale)}</dd>
          </dl>
        </section>
        <section class="card">
          <h2>{t('server.pg_rows')}</h2>
          <p class="big">{formatCount(pov.fetched + pov.inserted + pov.updated + pov.deleted, i18n.locale)}</p>
          <dl>
            {#each [['SELECT', pov.fetched], ['INSERT', pov.inserted], ['UPDATE', pov.updated], ['DELETE', pov.deleted]] as [k, v] (k)}
              <dt>{k}</dt>
              <dd>{formatCount(Number(v), i18n.locale)}</dd>
            {/each}
          </dl>
        </section>
        <section class="card">
          <h2>{t('server.pg_cache')}</h2>
          <p class="big">{pov.hitRatio === null ? '–' : `${(pov.hitRatio * 100).toLocaleString(i18n.locale, { maximumFractionDigits: 2 })} %`}</p>
          <dl>
            <dt>{t('server.pg_temp')}</dt>
            <dd>{formatBytes(pov.tempBytes, i18n.locale)}</dd>
          </dl>
        </section>
      </div>
    {/if}
  {:else if current === 'overview'}
    {@render failed('status')}
    {#if ov}
      <div class="cards" data-testid="server-overview">
        <section class="card">
          <h2>{t('server.uptime')}</h2>
          <p class="big" data-testid="overview-uptime">{formatUptime(ov.uptime, i18n.locale)}</p>
          <dl>
            <dt>{t('server.started')}</dt>
            <dd>{new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' }).format(Date.now() - ov.uptime * 1000)}</dd>
            <dt>{t('server.version')}</dt>
            <dd>{ov.version}</dd>
          </dl>
        </section>
        <section class="card">
          <h2>{t('server.connections')}</h2>
          <p class="big" data-testid="overview-connections">{formatCount(ov.threadsConnected, i18n.locale)} / {formatCount(ov.maxConnections, i18n.locale)}</p>
          <dl>
            <dt>{t('server.running')}</dt>
            <dd>{formatCount(ov.threadsRunning, i18n.locale)}</dd>
            <dt>{t('server.max_used')}</dt>
            <dd>{formatCount(ov.maxUsed, i18n.locale)}</dd>
            <dt>{t('server.total_connections')}</dt>
            <dd>{formatCount(ov.connections, i18n.locale)}</dd>
            <dt>{t('server.aborted')}</dt>
            <dd>{formatCount(ov.abortedConnects + ov.abortedClients, i18n.locale)}</dd>
          </dl>
        </section>
        <section class="card">
          <h2>{t('server.traffic')}</h2>
          <p class="big">{formatBytes(ov.bytesReceived + ov.bytesSent, i18n.locale)}</p>
          <dl>
            <dt>{t('server.received')}</dt>
            <dd>{formatBytes(ov.bytesReceived, i18n.locale)}</dd>
            <dt>{t('server.sent')}</dt>
            <dd>{formatBytes(ov.bytesSent, i18n.locale)}</dd>
            <dt>{t('server.per_hour')}</dt>
            <dd>{formatBytes(((ov.bytesReceived + ov.bytesSent) / Math.max(ov.uptime, 1)) * 3600, i18n.locale)}</dd>
          </dl>
        </section>
        <section class="card">
          <h2>{t('server.statements')}</h2>
          <p class="big">{t('server.per_second', { n: (ov.questions / Math.max(ov.uptime, 1)).toLocaleString(i18n.locale, { maximumFractionDigits: 2 }) })}</p>
          <dl>
            {#each [['SELECT', ov.selects], ['INSERT', ov.inserts], ['UPDATE', ov.updates], ['DELETE', ov.deletes]] as [k, v] (k)}
              <dt>{k}</dt>
              <dd>{formatCount(Number(v), i18n.locale)}</dd>
            {/each}
            <dt>{t('server.slow')}</dt>
            <dd>{formatCount(ov.slow, i18n.locale)}</dd>
          </dl>
        </section>
        {#if ov.bufferPool > 0}
          <section class="card">
            <h2>{t('server.buffer_pool')}</h2>
            <p class="big">{ov.hitRatio === null ? '–' : `${(ov.hitRatio * 100).toLocaleString(i18n.locale, { maximumFractionDigits: 2 })} %`}</p>
            <dl>
              <dt>{t('server.pool_size')}</dt>
              <dd>{formatBytes(ov.bufferPool, i18n.locale)}</dd>
              <dt>{t('server.hit_ratio')}</dt>
              <dd>{t('server.hit_ratio_hint')}</dd>
            </dl>
          </section>
        {/if}
      </div>
    {/if}
  {:else if current === 'users'}
    <UsersView />
  {:else if current === 'databases'}
    <ServerView />
  {:else if current === 'export' || current === 'import'}
    <ServerTransfer mode={current} />
  {:else if current === 'settings'}
    <SettingsPanels />
  {:else if current === 'charsets' || current === 'collations'}
    {#each pg ? ['collations'] : ['charsets', 'collations'] as w (w)}
      <h2>{t(`server.tab_${w}`)}</h2>
      {@render failed(w)}
      {#if ok(w)}
        <ListingTable columns={ok(w)!.columns} rows={ok(w)!.rows} testid="listing-{w}" />
      {/if}
    {/each}
  {:else if current === 'processes'}
    {@render failed('processes')}
    <div class="bar">
      <label class="form-check"><input type="checkbox" bind:checked={hideSleeping} data-testid="processes-hide-sleeping" /> {t('server.hide_sleeping')}</label>
      <label class="form-check"><input type="checkbox" bind:checked={autoRefresh} data-testid="processes-auto" /> {t('server.auto_refresh')}</label>
      <button class="btn" type="button" onclick={() => load('processes')} data-testid="processes-refresh">{t('rows.refresh')}</button>
    </div>
    {#if processes}
      <ListingTable columns={processes.columns} rows={processes.rows} testid="processes">
        {#snippet actions(r)}
          {#if r[0]}
            <button class="btn" type="button" onclick={() => kill(r[0]!, true)} data-testid="process-kill-query">{pg ? t('server.pg_cancel') : t('server.kill_query')}</button>
            <button class="btn btn-danger-outline" type="button" onclick={() => kill(r[0]!, false)} data-testid="process-kill">{pg ? t('server.pg_terminate') : t('server.kill')}</button>
          {/if}
        {/snippet}
      </ListingTable>
    {/if}
  {:else if current === 'replication'}
    <h2>{t('server.primary')}</h2>
    {@render failed('primary')}
    {#if ok('primary')}
      {#if ok('primary')!.rows.length}<ListingTable columns={ok('primary')!.columns} rows={ok('primary')!.rows} testid="primary" filterable={false} />
      {:else}<p class="muted">{pg ? t('server.pg_no_standbys') : t('server.no_binlog_status')}</p>{/if}
    {/if}
    <h2>{t('server.replica')}</h2>
    {@render failed('replica')}
    {#if ok('replica')}
      {#if ok('replica')!.rows.length}
        <dl class="kv" data-testid="replica">
          {#each ok('replica')!.columns as c, i (c)}<dt>{c}</dt><dd>{ok('replica')!.rows[0][i] ?? ''}</dd>{/each}
        </dl>
      {:else}<p class="muted" data-testid="replica-none">{t('server.not_replica')}</p>{/if}
    {/if}
    {#if !pg}
    <h2>{t('server.binlogs')}</h2>
    {@render failed('binlogs')}
    {#if ok('binlogs')}
      <ListingTable columns={ok('binlogs')!.columns} rows={ok('binlogs')!.rows} testid="binlogs" filterable={false}>
        {#snippet actions(r)}
          <button class="btn" type="button" onclick={() => openBinlog(r[0] ?? '')}>{t('server.view_events')}</button>
        {/snippet}
      </ListingTable>
    {/if}
    {#if binlog.file}
      <h2>{binlog.file}</h2>
      {#if binlog.error}<p class="error" role="alert">{errorMessage(t, binlog.error)}</p>{/if}
      {#if binlog.list}
        <ListingTable columns={binlog.list.columns} rows={binlog.list.rows} testid="binlog-events" />
        <div class="bar">
          <button class="btn" type="button" disabled={binlog.offset === 0} onclick={() => openBinlog(binlog.file, Math.max(0, binlog.offset - 200))}>{t('rows.previous')}</button>
          <button class="btn" type="button" disabled={binlog.list.rows.length < 200} onclick={() => openBinlog(binlog.file, binlog.offset + 200)}>{t('rows.next')}</button>
        </div>
      {/if}
    {/if}
    {/if}
  {:else}
    {@render failed(current)}
    {#if ok(current)}
      <ListingTable columns={ok(current)!.columns} rows={ok(current)!.rows} testid="listing-{current}" />
    {/if}
  {/if}
</section>

<style>
  .view {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  h2 {
    margin: var(--space-2) 0 0;
    font-size: 1.05rem;
  }
  .subtabs {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
  }
  .subtabs a {
    padding: var(--space-1) var(--space-3);
    color: var(--color-text-muted);
    text-decoration: none;
    border-radius: var(--radius);
  }
  .subtabs a[aria-current='page'] {
    color: var(--color-text);
    background: var(--color-hover);
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
    gap: var(--space-3);
  }
  .card {
    padding: 1.35rem 1.5rem;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .card h2 {
    margin: 0;
    font-size: 0.95rem;
    color: var(--color-text-muted);
  }
  .big {
    margin: var(--space-1) 0 var(--space-2);
    font-size: 2.6rem;
    line-height: 1.1;
    font-weight: 600;
    letter-spacing: -0.045em;
    font-variant-numeric: tabular-nums;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: var(--space-1) var(--space-3);
    margin: 0;
    font-size: 0.9rem;
  }
  dt {
    color: var(--color-text-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .kv {
    padding: var(--space-3);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3);
    align-items: center;
  }
  .error {
    margin: 0;
    color: var(--color-danger);
  }
</style>
