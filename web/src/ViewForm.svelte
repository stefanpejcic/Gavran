<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { createEditor, type Editor } from './lib/editor';
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { tablePath } from './lib/table';
  import { loadSchemas } from './lib/schemas';
  import Modal from './Modal.svelte';

  // with view set the form edits that view, otherwise it makes a new one, from definition if given
  let {
    db,
    view = '',
    definition = '',
    schema,
    onclose,
    onsaved,
  }: { db: string; view?: string; definition?: string; schema?: string; onclose: () => void; onsaved: (name: string, schema?: string) => void } = $props();

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let name = $state(view);
  let algorithm = $state('');
  let security = $state('');
  let checkOption = $state('');
  // a new PostgreSQL view goes into one of the database's schemas; PostgreSQL views have no algorithm
  const pg = nav.postgres;
  // svelte-ignore state_referenced_locally
  let toSchema = $state(schema ?? 'public');
  let schemas = $state<string[]>(['public']);
  let error = $state<unknown>(null);
  let host = $state<HTMLDivElement>();
  let editor: Editor | undefined;

  onMount(() => {
    editor = createEditor(host!, {
      doc: definition,
      mariadb: nav.server?.server.flavor === 'mariadb',
      placeholder: 'SELECT …',
      label: t('view.definition'),
      onRun: () => void save(),
      onRunCurrent: () => void save(),
      onChange: () => {},
    });
    void load();
    if (pg && !view) void loadSchemas(db).then((l) => (schemas = l));
  });

  onDestroy(() => editor?.destroy());

  async function load() {
    try {
      const cols = await api<Record<string, string[]>>('GET', `/api/databases/${encodeURIComponent(db)}/columns`);
      editor?.setSchema(cols);
    } catch {
      // autocomplete is a help; the form works without it
    }
    if (!view) return;
    try {
      const v = await api<{ definition: string; algorithm: string; security: string; checkOption: string }>('GET', `${tablePath(db, view, schema)}/view`);
      editor?.setDoc(v.definition);
      algorithm = v.algorithm === 'UNDEFINED' ? '' : v.algorithm;
      security = v.security === 'DEFINER' ? '' : v.security;
      checkOption = v.checkOption;
    } catch (e) {
      error = e;
    }
  }

  async function save() {
    error = null;
    const body = { name: name.trim(), definition: editor?.view.state.doc.toString() ?? '', algorithm, security, checkOption, schema: pg && !view ? toSchema : undefined };
    try {
      const path = view ? `${tablePath(db, view, schema)}/view` : `/api/databases/${encodeURIComponent(db)}/views`;
      const title = view ? t('view.edit_title', { name: view }) : t('view.create_title');
      const ran = await applyDDL(path, body, { title, confirm: t('structure.apply') }, view ? t('view.saved') : t('view.created', { name: body.name }));
      if (ran !== null) onsaved(view || body.name, pg ? (view ? schema : toSchema) : undefined);
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal title={view ? t('view.edit_title', { name: view }) : t('view.create_title')} submit={t('structure.apply')} onsubmit={save} {onclose} {error} wide testid="view-form">
  {#if !view}
    <label class="form-field">
      <span>{t('structure.name')}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" bind:value={name} required maxlength="64" autofocus data-testid="view-name" />
    </label>
    {#if pg}
      <label class="form-field">
        <span>{t('structure.schema')}</span>
        <select class="input" bind:value={toSchema} data-testid="view-schema">
          {#each schemas as s (s)}<option value={s}>{s}</option>{/each}
        </select>
      </label>
    {/if}
  {/if}
  <div class="form-field">
    <span>{t('view.definition')}</span>
    <div class="editor" bind:this={host} data-testid="view-definition"></div>
  </div>
  <div class="row">
    {#if !pg}
      <label class="form-field">
        <span>{t('view.algorithm')}</span>
        <select class="input" bind:value={algorithm} data-testid="view-algorithm">
          <option value="">{t('structure.server_default')}</option>
          {#each ['MERGE', 'TEMPTABLE'] as a (a)}<option value={a}>{a}</option>{/each}
        </select>
      </label>
    {/if}
    <label class="form-field">
      <span>{t('view.security')}</span>
      <select class="input" bind:value={security} data-testid="view-security">
        <option value="">{t('view.security_definer')}</option>
        <option value="INVOKER">{t('view.security_invoker')}</option>
      </select>
    </label>
    <label class="form-field">
      <span>{t('view.check_option')}</span>
      <select class="input" bind:value={checkOption} data-testid="view-check">
        <option value="">{t('view.check_none')}</option>
        {#each ['CASCADED', 'LOCAL'] as c (c)}<option value={c}>{c}</option>{/each}
      </select>
    </label>
  </div>
</Modal>

<style>
  .row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.75rem;
  }
</style>
