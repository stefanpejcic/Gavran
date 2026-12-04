<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { loadSchemas } from './lib/schemas';
  import Modal from './Modal.svelte';

  let {
    mode,
    db,
    table,
    schema,
    onsave,
    onclose,
  }: {
    mode: 'rename' | 'copy';
    db: string;
    table: string;
    schema?: string;
    onsave: (r: { database: string; name: string; data: boolean; schema?: string }) => Promise<void>;
    onclose: () => void;
  } = $props();

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let database = $state(db);
  // svelte-ignore state_referenced_locally
  let name = $state(mode === 'copy' ? `${table}_copy` : table);
  let data = $state(true);
  // svelte-ignore state_referenced_locally
  let toSchema = $state(schema ?? 'public');
  // a PostgreSQL table moves between the schemas of its database
  let loaded = $state<string[]>([]);
  const schemas = $derived(loaded.length ? loaded : [schema ?? 'public']);
  $effect(() => {
    if (nav.postgres) void loadSchemas(db, [schema ?? 'public']).then((l) => (loaded = l));
  });
  let error = $state<unknown>(null);

  async function save() {
    error = null;
    try {
      await onsave(nav.postgres ? { database: db, schema: toSchema, name: name.trim(), data } : { database, name: name.trim(), data });
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal
  title={mode === 'copy' ? t('structure.copy_title', { name: table }) : t('structure.rename_title', { name: table })}
  submit={mode === 'copy' ? t('structure.copy') : t('structure.rename')}
  onsubmit={save}
  {onclose}
  {error}
  testid="move-form"
>
  <label class="form-field">
    <span>{t('structure.new_name')}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" bind:value={name} required maxlength="64" autofocus data-testid="move-name" />
  </label>
  {#if nav.postgres}
    <label class="form-field">
      <span>{t('structure.schema')}</span>
      <select class="input" bind:value={toSchema} data-testid="move-schema">
        {#each schemas as s (s)}<option value={s}>{s}</option>{/each}
      </select>
    </label>
  {:else}
    <label class="form-field">
      <span>{t('sql.database')}</span>
      <select class="input" bind:value={database} data-testid="move-database">
        {#each nav.databases ?? [] as d (d.name)}<option value={d.name}>{d.name}</option>{/each}
      </select>
    </label>
  {/if}
  {#if mode === 'copy'}
    <label class="form-check"><input type="checkbox" bind:checked={data} data-testid="move-data" /> {t('structure.copy_data')}</label>
  {/if}
</Modal>
