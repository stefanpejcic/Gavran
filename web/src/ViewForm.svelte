<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL } from './lib/ddl';
  import { createEditor, type Editor } from './lib/editor';
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { tablePath } from './lib/table';
  import Modal from './Modal.svelte';

  // with view set the form edits that view, otherwise it makes a new one, from definition if given
  let {
    db,
    view = '',
    definition = '',
    onclose,
    onsaved,
  }: { db: string; view?: string; definition?: string; onclose: () => void; onsaved: (name: string) => void } = $props();

  const t = $derived(i18n.t);
  // svelte-ignore state_referenced_locally
  let name = $state(view);
  let algorithm = $state('');
  let security = $state('');
  let checkOption = $state('');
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
      const v = await api<{ definition: string; algorithm: string; security: string; checkOption: string }>('GET', `${tablePath(db, view)}/view`);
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
    const body = { name: name.trim(), definition: editor?.view.state.doc.toString() ?? '', algorithm, security, checkOption };
    try {
      const path = view ? `${tablePath(db, view)}/view` : `/api/databases/${encodeURIComponent(db)}/views`;
      const title = view ? t('view.edit_title', { name: view }) : t('view.create_title');
      const ran = await applyDDL(path, body, { title, confirm: t('structure.apply') }, view ? t('view.saved') : t('view.created', { name: body.name }));
      if (ran !== null) onsaved(view || body.name);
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
  {/if}
  <div class="form-field">
    <span>{t('view.definition')}</span>
    <div class="editor" bind:this={host} data-testid="view-definition"></div>
  </div>
  <div class="row">
    <label class="form-field">
      <span>{t('view.algorithm')}</span>
      <select class="input" bind:value={algorithm} data-testid="view-algorithm">
        <option value="">{t('structure.server_default')}</option>
        <option value="MERGE">{'MERGE'}</option>
        <option value="TEMPTABLE">{'TEMPTABLE'}</option>
      </select>
    </label>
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
        <option value="CASCADED">{'CASCADED'}</option>
        <option value="LOCAL">{'LOCAL'}</option>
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
