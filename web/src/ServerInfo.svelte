<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { i18n } from './lib/locale.svelte';
  import { formatBytes, formatCount, formatUptime } from './lib/format';

  interface Info {
    name: string;
    server: {
      version: string;
      comment: string;
      hostname: string;
      port: number;
      protocol: number;
      user: string;
      account: string;
      charset: string;
      collation: string;
      connectionCharset: string;
      timeZone: string;
      systemTimeZone: string;
      sslCipher: string;
      uptime: number;
      threads: number;
      questions: number;
    };
    app: { version: string; go: string; mode: string; queryTimeout: number; maxRows: number; importMaxSize: number };
  }

  const t = $derived(i18n.t);
  let info = $state<Info | null>(null);

  onMount(async () => {
    try {
      info = await api<Info>('GET', '/api/server/info');
    } catch {
      // the panel is extra; the database list works without it
    }
  });

  const zone = (s: Info['server']) => (s.timeZone === 'SYSTEM' ? `SYSTEM (${s.systemTimeZone})` : s.timeZone);
</script>

{#if info}
  {@const s = info.server}
  {@const a = info.app}
  <div class="panels" data-testid="server-info">
    <section class="panel">
      <h2>{t('info.server')}</h2>
      <dl>
        <dt>{t('info.server_name')}</dt>
        <dd data-testid="info-version">{info.name} {s.version}{s.comment ? ` · ${s.comment}` : ''}</dd>
        <dt>{t('info.host')}</dt>
        <dd>{s.hostname}:{s.port}</dd>
        <dt>{t('info.connection')}</dt>
        <dd data-testid="info-tls">{s.sslCipher ? t('info.tls', { cipher: s.sslCipher }) : t('info.no_tls')}</dd>
        <dt>{t('info.protocol')}</dt>
        <dd>{s.protocol}</dd>
        <dt>{t('info.user')}</dt>
        <dd data-testid="info-user">{s.user}{s.account !== s.user ? ` (${s.account})` : ''}</dd>
        <dt>{t('info.charset')}</dt>
        <dd>{s.charset} · {s.collation}</dd>
        <dt>{t('info.connection_charset')}</dt>
        <dd>{s.connectionCharset}</dd>
        <dt>{t('info.time_zone')}</dt>
        <dd>{zone(s)}</dd>
        {#if s.uptime > 0}
          <dt>{t('info.uptime')}</dt>
          <dd data-testid="info-uptime">{formatUptime(s.uptime, i18n.locale)}</dd>
          <dt>{t('info.threads')}</dt>
          <dd>{formatCount(s.threads, i18n.locale)}</dd>
          <dt>{t('info.questions')}</dt>
          <dd>{formatCount(s.questions, i18n.locale)}</dd>
        {/if}
      </dl>
    </section>
    <section class="panel">
      <h2>{t('app.name')}</h2>
      <dl>
        <dt>{t('info.app_version')}</dt>
        <dd data-testid="info-app-version">{a.version}</dd>
        <dt>{t('info.go')}</dt>
        <dd>{a.go}</dd>
        <dt>{t('info.mode')}</dt>
        <dd>{a.mode}</dd>
        <dt>{t('info.query_timeout')}</dt>
        <dd>{a.queryTimeout > 0 ? t('info.seconds', { count: a.queryTimeout }) : t('info.unlimited')}</dd>
        <dt>{t('info.max_rows')}</dt>
        <dd>{formatCount(a.maxRows, i18n.locale)}</dd>
        <dt>{t('info.import_max')}</dt>
        <dd>{a.importMaxSize > 0 ? formatBytes(a.importMaxSize, i18n.locale) : t('info.unlimited')}</dd>
      </dl>
      <p class="links">
        <a href="https://github.com/stefanpejcic/Gavran" target="_blank" rel="noopener noreferrer">{t('info.source')}</a>
        <a href="https://github.com/stefanpejcic/Gavran/issues" target="_blank" rel="noopener noreferrer">{t('info.issues')}</a>
      </p>
    </section>
  </div>
{/if}

<style>
  .panels {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .panel {
    padding: 1.35rem 1.5rem;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  h2 {
    margin: 0 0 var(--space-2);
    font-size: 1rem;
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
  .links {
    display: flex;
    gap: var(--space-3);
    margin: var(--space-3) 0 0;
    font-size: 0.9rem;
  }
</style>
