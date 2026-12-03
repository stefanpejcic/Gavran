<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api } from './lib/api';
  import { createEditor, type Editor } from './lib/editor';
  import { nav } from './lib/nav.svelte';

  // a SQL editor bound to a value, with the database's tables and columns for autocomplete
  let {
    value = $bindable(''),
    db,
    label,
    placeholder = '',
    testid,
    onsubmit,
  }: { value?: string; db: string; label: string; placeholder?: string; testid: string; onsubmit?: () => void } = $props();

  let host = $state<HTMLDivElement>();
  let editor: Editor | undefined;

  onMount(() => {
    editor = createEditor(host!, {
      doc: value,
      mariadb: nav.server?.server.flavor === 'mariadb',
      placeholder,
      label,
      onRun: () => onsubmit?.(),
      onRunCurrent: () => onsubmit?.(),
      onChange: (text) => (value = text),
    });
    void api<Record<string, string[]>>('GET', `/api/databases/${encodeURIComponent(db)}/columns`)
      .then((cols) => editor?.setSchema(cols))
      .catch(() => {
        // autocomplete is a help; the field works without it
      });
  });

  // a value set from outside, such as a loaded definition, replaces the text
  $effect(() => {
    if (editor && value !== editor.view.state.doc.toString()) editor.setDoc(value);
  });

  onDestroy(() => editor?.destroy());
</script>

<div class="editor" bind:this={host} data-testid={testid}></div>
