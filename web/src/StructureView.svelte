<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import type { Structure } from './lib/table';

  let { structure }: { structure: Structure } = $props();
  const t = $derived(i18n.t);
</script>

<div class="structure" data-testid="structure-view">
  <h2>{t('structure.columns')}</h2>
  <div class="wrap">
    <table class="list">
      <thead>
        <tr>
          <th>{t('structure.name')}</th>
          <th>{t('structure.type')}</th>
          <th>{t('structure.null')}</th>
          <th>{t('structure.default')}</th>
          <th>{t('structure.extra')}</th>
          <th>{t('structure.collation')}</th>
          <th>{t('structure.comment')}</th>
        </tr>
      </thead>
      <tbody>
        {#each structure.columns as c (c.name)}
          <tr data-testid="structure-column">
            <td class="name">{c.name}{#if structure.key?.includes(c.name)}<span class="badge">{t('rows.key_badge')}</span>{/if}</td>
            <td class="mono">{c.type}</td>
            <td>{c.nullable ? t('structure.yes') : t('structure.no')}</td>
            <td class="mono">{#if c.default === null}<span class="muted">{c.nullable ? 'NULL' : ''}</span>{:else}{c.default}{/if}</td>
            <td class="mono">{c.extra}</td>
            <td class="muted">{c.collation}</td>
            <td>{c.comment}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>

  <h2>{t('structure.indexes')}</h2>
  {#if structure.indexes.length}
    <div class="wrap">
      <table class="list">
        <thead><tr><th>{t('structure.name')}</th><th>{t('structure.columns')}</th><th>{t('structure.kind')}</th></tr></thead>
        <tbody>
          {#each structure.indexes as ix (ix.name)}
            <tr data-testid="structure-index">
              <td class="name">{ix.name}</td>
              <td class="mono">{ix.columns.join(', ')}</td>
              <td>{ix.primary ? t('structure.primary') : ix.unique ? t('structure.unique') : ix.type}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="muted">{t('structure.none')}</p>
  {/if}

  <h2>{t('structure.foreign_keys')}</h2>
  {#if structure.foreignKeys.length}
    <div class="wrap">
      <table class="list">
        <thead><tr><th>{t('structure.name')}</th><th>{t('structure.columns')}</th><th>{t('structure.references')}</th></tr></thead>
        <tbody>
          {#each structure.foreignKeys as fk (fk.name)}
            <tr data-testid="structure-fk">
              <td class="name">{fk.name}</td>
              <td class="mono">{fk.columns.join(', ')}</td>
              <td class="mono">{fk.refSchema}.{fk.refTable} ({fk.refColumns.join(', ')})</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <p class="muted">{t('structure.none')}</p>
  {/if}

  <h2>{t('structure.triggers')}</h2>
  {#if structure.triggers.length}
    {#each structure.triggers as tr (tr.name)}
      <div class="trigger" data-testid="structure-trigger">
        <strong>{tr.name}</strong> <span class="muted">{tr.timing} {tr.event}</span>
        <pre class="sql">{tr.statement}</pre>
      </div>
    {/each}
  {:else}
    <p class="muted">{t('structure.none')}</p>
  {/if}
</div>

<style>
  .structure h2 {
    margin-block: var(--space-4) var(--space-2);
    font-size: 1rem;
  }
  .wrap {
    overflow-x: auto;
  }
  .name {
    font-weight: 600;
  }
  .mono {
    font-family: var(--font-mono);
    font-size: 0.85rem;
  }
  .badge {
    margin-inline-start: 0.4rem;
    padding-inline: 0.3rem;
    font-size: 0.7rem;
    color: var(--color-accent);
    background: color-mix(in srgb, var(--color-accent) 12%, transparent);
    border-radius: 0.25rem;
  }
  .trigger {
    margin-block-end: var(--space-3);
  }
</style>
