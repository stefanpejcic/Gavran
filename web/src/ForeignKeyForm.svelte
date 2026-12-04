<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { meta } from './lib/meta.svelte';
  import { REF_ACTIONS, splitRef, type ForeignKeyDef } from './lib/ddl';
  import Modal from './Modal.svelte';

  let {
    db,
    columns,
    onsave,
    onclose,
  }: { db: string; columns: string[]; onsave: (fk: ForeignKeyDef) => Promise<void>; onclose: () => void } = $props();

  const t = $derived(i18n.t);
  let name = $state('');
  // svelte-ignore state_referenced_locally
  let refDatabase = $state(db);
  let refTable = $state('');
  // svelte-ignore state_referenced_locally
  let pairs = $state([{ column: columns[0] ?? '', ref: '' }]);
  let onDelete = $state('RESTRICT');
  let onUpdate = $state('RESTRICT');
  let error = $state<unknown>(null);

  const refTables = $derived(Object.keys(meta.columnsOf(refDatabase) ?? {}));
  const refColumns = $derived(meta.columnsOf(refDatabase)?.[refTable] ?? []);

  $effect(() => {
    void meta.loadColumns(refDatabase).catch((e) => (error = e));
  });

  $effect(() => {
    // pick sensible targets once the referenced table is known
    if (refColumns.length) for (const p of pairs) if (!refColumns.includes(p.ref)) p.ref = refColumns.includes('id') ? 'id' : refColumns[0];
  });

  async function save() {
    error = null;
    try {
      // on PostgreSQL the reference names a schema of the same database
      const ref = nav.postgres ? splitRef(refTable) : { schema: refDatabase, table: refTable };
      await onsave({
        name: name.trim(),
        columns: pairs.map((p) => p.column),
        refDatabase: ref.schema,
        refTable: ref.table,
        refColumns: pairs.map((p) => p.ref),
        onDelete,
        onUpdate,
      });
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={t('structure.add_foreign_key')} submit={t('structure.add_foreign_key')} onsubmit={save} {onclose} {error} wide testid="fk-form">
  <label class="form-field">
    <span>{t('structure.name_optional')}</span>
    <input class="input" bind:value={name} maxlength="64" data-testid="fk-name" />
  </label>
  <div class="form-row">
    {#if !nav.postgres}
      <label class="form-field">
        <span>{t('structure.ref_database')}</span>
        <select class="input" bind:value={refDatabase} data-testid="fk-ref-db">
          {#each nav.databases ?? [] as d (d.name)}<option value={d.name}>{d.name}</option>{/each}
        </select>
      </label>
    {/if}
    <label class="form-field">
      <span>{t('structure.ref_table')}</span>
      <select class="input" bind:value={refTable} required data-testid="fk-ref-table">
        <option value=""></option>
        {#each refTables as tb (tb)}<option value={tb}>{tb}</option>{/each}
      </select>
    </label>
  </div>
  {#each pairs as p, i (i)}
    <div class="form-row">
      <label class="form-field">
        <span>{t('structure.column_n', { n: i + 1 })}</span>
        <select class="input" bind:value={p.column} data-testid="fk-column-{i}">
          {#each columns as c (c)}<option value={c}>{c}</option>{/each}
        </select>
      </label>
      <label class="form-field">
        <span>{t('structure.references')}</span>
        <select class="input" bind:value={p.ref} data-testid="fk-ref-column-{i}">
          {#each refColumns as c (c)}<option value={c}>{c}</option>{/each}
        </select>
      </label>
      {#if pairs.length > 1}
        <button class="btn" type="button" onclick={() => pairs.splice(i, 1)}>{t('structure.remove')}</button>
      {/if}
    </div>
  {/each}
  <div>
    <button class="btn" type="button" onclick={() => pairs.push({ column: columns[0] ?? '', ref: refColumns[0] ?? '' })}>
      {t('structure.add_index_column')}
    </button>
  </div>
  <div class="form-row">
    <label class="form-field">
      <span>{t('structure.on_delete')}</span>
      <select class="input" bind:value={onDelete} data-testid="fk-on-delete">
        {#each REF_ACTIONS as a (a)}<option value={a}>{a}</option>{/each}
      </select>
    </label>
    <label class="form-field">
      <span>{t('structure.on_update')}</span>
      <select class="input" bind:value={onUpdate}>
        {#each REF_ACTIONS as a (a)}<option value={a}>{a}</option>{/each}
      </select>
    </label>
  </div>
</Modal>
