<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { router } from './lib/router.svelte';
  import { href } from './lib/route';
  import { formatBytes, formatCount } from './lib/format';
  import DbArt from './DbArt.svelte';

  const t = $derived(i18n.t);
  const list = $derived(nav.databases ?? []);
  const tables = $derived(list.reduce((n, d) => n + d.tables, 0));
  // the name often ends with the version already
  const version = $derived(nav.server && !nav.server.name.includes(nav.server.server.version) ? nav.server.server.version : '');
  const size = $derived(list.reduce((n, d) => n + d.size, 0));
</script>

<div class="hero on-dark" data-testid="home-hero">
  <div class="drawing"><DbArt lit={list.length} on={!!nav.server} /></div>
  <div class="words">
    <p>{t('home.connected')}</p>
    <h1>{nav.server?.name ?? ''}{#if nav.server}<span aria-hidden="true">.</span>{/if}</h1>
    {#if version}<p class="version">{version}</p>{/if}
    <div class="do">
      <a
        class="btn btn-primary"
        href={href({ sql: true })}
        onclick={(e) => {
          if (e.button !== 0 || e.metaKey || e.ctrlKey) return;
          e.preventDefault();
          router.go({ sql: true });
        }}>{t('sql.open_editor')}</a
      >
    </div>
  </div>
  <dl>
    <div><dt>{t('db.list_title')}</dt><dd>{formatCount(list.length, i18n.locale)}</dd></div>
    <div><dt>{t('db.tables')}</dt><dd>{formatCount(tables, i18n.locale)}</dd></div>
    <div><dt>{t('db.size')}</dt><dd>{formatBytes(size, i18n.locale)}</dd></div>
  </dl>
</div>

<style>
  .hero {
    container: hero / inline-size;
    position: relative;
    isolation: isolate;
    overflow: hidden;
    background: var(--stage);
    border-radius: var(--radius-lg);
    box-shadow:
      inset 0 0 0 1px rgb(255 255 255 / 0.06),
      0 30px 60px -30px rgb(0 0 0 / 0.55);
  }
  .drawing {
    position: absolute;
    z-index: -1;
    inset-block: -1rem 4.5rem;
    inset-inline-end: 0;
    inline-size: min(58%, 48rem);
  }
  .drawing :global(.art) {
    inline-size: 100%;
    block-size: 100%;
  }
  .words {
    max-inline-size: 30rem;
    padding: 2.75rem 2.75rem 2.25rem;
  }
  p {
    margin: 0;
    color: #b3b3b3;
  }
  h1 {
    margin-block: 0.7rem 1rem;
    font-size: clamp(2.9rem, 7.5cqi, 5.4rem);
    line-height: 0.98;
    font-weight: 600;
    letter-spacing: -0.05em;
    color: #fafafa;
    overflow-wrap: anywhere;
  }
  h1 span {
    color: var(--color-accent);
  }
  .version {
    font-size: 1.1rem;
    font-variant-numeric: tabular-nums;
  }
  .do {
    margin-block-start: 1.7rem;
  }
  .btn {
    padding: 0.7rem 1.1rem;
    text-decoration: none;
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem 3.25rem;
    margin: 0;
    padding: 1.1rem 2.75rem 1.2rem;
    background: rgb(255 255 255 / 0.035);
  }
  dt {
    font-size: 0.9rem;
    color: #a3a3a3;
  }
  dd {
    margin: 0;
    font-size: 1.3rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    color: #fafafa;
  }
  @container hero (max-width: 40rem) {
    .drawing {
      position: relative;
      inset: auto;
      inline-size: 100%;
      block-size: 15rem;
      margin-block-end: -1rem;
    }
    .words {
      padding: 1rem 1.6rem 1.75rem;
    }
    dl {
      padding-inline: 1.6rem;
    }
  }
</style>
