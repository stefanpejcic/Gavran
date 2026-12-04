<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { meta } from './lib/meta.svelte';
  import { nav } from './lib/nav.svelte';
  import type { TableOptions } from './lib/ddl';
  import Modal from './Modal.svelte';

  let {
    initial,
    onsave,
    onclose,
  }: {
    initial: TableOptions;
    onsave: (o: { engine?: string; collation?: string; convert?: boolean; comment?: string }) => Promise<void>;
    onclose: () => void;
  } = $props();

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let engine = $state(initial.engine);
  // svelte-ignore state_referenced_locally
  let collation = $state(initial.collation);
  // svelte-ignore state_referenced_locally
  let comment = $state(initial.comment);
  let convert = $state(true);
  let error = $state<unknown>(null);

  // a PostgreSQL table has only its comment here
  if (!nav.postgres) {
    void meta.loadEngines().catch(() => {});
    void meta.loadCollations().catch(() => {});
  }

  async function save() {
    error = null;
    const o: { engine?: string; collation?: string; convert?: boolean; comment?: string } = {};
    if (engine !== initial.engine) o.engine = engine;
    if (collation !== initial.collation) {
      o.collation = collation;
      o.convert = convert;
    }
    if (comment !== initial.comment) o.comment = comment;
    if (Object.keys(o).length === 0) {
      onclose();
      return;
    }
    try {
      await onsave(o);
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={t('structure.options')} submit={t('rows.save')} onsubmit={save} {onclose} {error} testid="options-form">
  {#if !nav.postgres}
  <label class="form-field">
    <span>{t('table.engine')}</span>
    <select class="input" bind:value={engine} data-testid="options-engine">
      {#if !meta.engines.includes(engine)}<option value={engine}>{engine}</option>{/if}
      {#each meta.engines as e (e)}<option value={e}>{e}</option>{/each}
    </select>
  </label>
  <label class="form-field">
    <span>{t('table.collation')}</span>
    <select class="input" bind:value={collation} data-testid="options-collation">
      {#if !meta.collations.some((c) => c.name === collation)}<option value={collation}>{collation}</option>{/if}
      {#each meta.collations as c (c.name)}<option value={c.name}>{c.name}</option>{/each}
    </select>
  </label>
  {#if collation !== initial.collation}
    <label class="form-check"><input type="checkbox" bind:checked={convert} data-testid="options-convert" /> {t('structure.convert')}</label>
  {/if}
  {/if}
  <label class="form-field">
    <span>{t('structure.comment')}</span>
    <input class="input" bind:value={comment} maxlength="2048" data-testid="options-comment" />
  </label>
</Modal>
