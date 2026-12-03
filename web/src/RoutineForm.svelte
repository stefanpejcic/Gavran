<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api } from './lib/api';
  import { applyDDL, TYPE_SUGGESTIONS } from './lib/ddl';
  import { createEditor, type Editor } from './lib/editor';
  import { i18n } from './lib/locale.svelte';
  import { nav } from './lib/nav.svelte';
  import { DATA_ACCESS, routinePath, type RoutineDef, type RoutineInfo, type RoutineParam } from './lib/routines';
  import Modal from './Modal.svelte';

  // with existing set the form edits that routine, otherwise it makes a new one
  let {
    db,
    existing = null,
    onclose,
    onsaved,
  }: { db: string; existing?: { type: string; name: string } | null; onclose: () => void; onsaved: () => void } = $props();

  const t = $derived(i18n.t);
  let r = $state<RoutineDef>({
    type: 'PROCEDURE',
    name: '',
    params: [],
    returns: 'int',
    body: '',
    deterministic: false,
    dataAccess: '',
    security: '',
    comment: '',
  });
  let unreadable = $state(false);
  let error = $state<unknown>(null);
  let host = $state<HTMLDivElement>();
  let editor: Editor | undefined;

  onMount(() => {
    editor = createEditor(host!, {
      doc: 'BEGIN\n  \nEND',
      mariadb: nav.server?.server.flavor === 'mariadb',
      placeholder: 'BEGIN … END',
      label: t('routine.body'),
      onRun: () => void save(),
      onRunCurrent: () => void save(),
      onChange: () => {},
    });
    void load();
  });

  onDestroy(() => editor?.destroy());

  async function load() {
    try {
      editor?.setSchema(await api<Record<string, string[]>>('GET', `/api/databases/${encodeURIComponent(db)}/columns`));
    } catch {
      // autocomplete is a help; the form works without it
    }
    if (!existing) return;
    try {
      const info = await api<RoutineInfo>('GET', routinePath(db, existing.type, existing.name));
      r = {
        type: info.type,
        name: info.name,
        params: info.params ?? [],
        returns: info.returns,
        body: info.body ?? '',
        deterministic: info.deterministic,
        dataAccess: info.dataAccess === 'CONTAINS SQL' ? '' : info.dataAccess,
        security: info.security === 'DEFINER' ? '' : info.security,
        comment: info.comment,
      };
      unreadable = info.body === undefined;
      editor?.setDoc(r.body);
    } catch (e) {
      error = e;
    }
  }

  function addParam() {
    r.params.push({ mode: r.type === 'PROCEDURE' ? 'IN' : '', name: '', type: 'int' });
  }

  function removeParam(p: RoutineParam) {
    r.params = r.params.filter((x) => x !== p);
  }

  async function save() {
    error = null;
    const body = { ...$state.snapshot(r), name: r.name.trim(), body: editor?.view.state.doc.toString() ?? '' };
    if (body.type === 'FUNCTION') body.params = body.params.map((p) => ({ ...p, mode: '' }));
    try {
      const path = existing ? routinePath(db, existing.type, existing.name) : `/api/databases/${encodeURIComponent(db)}/routines`;
      const title = existing ? t('routine.edit_title', { name: existing.name }) : t('routine.create_title');
      const ran = await applyDDL(path, body, { title, confirm: t('structure.apply') }, existing ? t('routine.saved') : t('routine.created', { name: body.name }));
      if (ran !== null) onsaved();
    } catch (e) {
      error = e;
    }
  }
</script>

<Modal
  title={existing ? t('routine.edit_title', { name: existing.name }) : t('routine.create_title')}
  submit={t('structure.apply')}
  onsubmit={save}
  {onclose}
  {error}
  wide
  testid="routine-form"
>
  <div class="row">
    <label class="form-field">
      <span>{t('routine.type')}</span>
      <select class="input" bind:value={r.type} disabled={!!existing} data-testid="routine-type">
        <option value="PROCEDURE">{t('routine.procedure')}</option>
        <option value="FUNCTION">{t('routine.function')}</option>
      </select>
    </label>
    <label class="form-field">
      <span>{t('structure.name')}</span>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="input" bind:value={r.name} required maxlength="64" autofocus={!existing} data-testid="routine-name" />
    </label>
    {#if r.type === 'FUNCTION'}
      <label class="form-field">
        <span>{t('routine.returns')}</span>
        <input class="input" bind:value={r.returns} required list="routine-types" data-testid="routine-returns" />
      </label>
    {/if}
  </div>

  <fieldset class="params">
    <legend>{t('routine.params')}</legend>
    {#each r.params as p, i (p)}
      <div class="param" data-testid="routine-param">
        {#if r.type === 'PROCEDURE'}
          <select class="input mode" bind:value={p.mode} aria-label={t('routine.mode')} data-testid="routine-param-mode-{i}">
            {#each ['IN', 'OUT', 'INOUT'] as m (m)}<option value={m}>{m}</option>{/each}
          </select>
        {/if}
        <input class="input" bind:value={p.name} required maxlength="64" placeholder={t('structure.name')} aria-label={t('structure.name')} data-testid="routine-param-name-{i}" />
        <input class="input" bind:value={p.type} required list="routine-types" placeholder={t('structure.type')} aria-label={t('structure.type')} data-testid="routine-param-type-{i}" />
        <button class="btn" type="button" onclick={() => removeParam(p)}>{t('structure.remove')}</button>
      </div>
    {/each}
    <button class="btn" type="button" onclick={addParam} data-testid="routine-param-add">{t('routine.add_param')}</button>
  </fieldset>
  <datalist id="routine-types">
    {#each TYPE_SUGGESTIONS as s (s)}<option value={s}></option>{/each}
  </datalist>

  <div class="form-field">
    <span>{t('routine.body')}</span>
    {#if unreadable}
      <p class="muted">{t('routine.unreadable')}</p>
    {/if}
    <div class="editor" bind:this={host} data-testid="routine-body"></div>
  </div>

  <div class="row">
    <label class="form-field">
      <span>{t('routine.data_access')}</span>
      <select class="input" bind:value={r.dataAccess} data-testid="routine-data-access">
        <option value="">{t('structure.server_default')}</option>
        {#each DATA_ACCESS.slice(1) as a (a)}<option value={a}>{a}</option>{/each}
      </select>
    </label>
    <label class="form-field">
      <span>{t('view.security')}</span>
      <select class="input" bind:value={r.security} data-testid="routine-security">
        <option value="">{t('view.security_definer')}</option>
        <option value="INVOKER">{t('view.security_invoker')}</option>
      </select>
    </label>
    <label class="form-field">
      <span>{t('structure.comment')}</span>
      <input class="input" bind:value={r.comment} maxlength="1024" data-testid="routine-comment" />
    </label>
  </div>
  <label class="form-check"><input type="checkbox" bind:checked={r.deterministic} data-testid="routine-deterministic" /> {t('routine.deterministic')}</label>
</Modal>

<style>
  .row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.75rem;
  }
  .params {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin: 0;
    padding: 0.75rem;
    border: 1px solid var(--color-border);
    border-radius: var(--radius);
  }
  .params > .btn {
    align-self: flex-start;
  }
  .param {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) minmax(0, 1fr) auto;
    gap: 0.5rem;
  }
  .param:not(:has(.mode)) {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  }
</style>
