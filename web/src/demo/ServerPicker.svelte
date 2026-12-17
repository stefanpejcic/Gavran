<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<!-- the demo has two servers, so they stand side by side with their logos instead of in a list -->
<script lang="ts">
  import mysql from './mysql.svg';
  import postgresql from './postgresql.svg';

  let { label, servers, value = $bindable() }: { label: string; servers: string[]; value: string } = $props();
  const logos: Record<string, string> = { MySQL: mysql, PostgreSQL: postgresql };
</script>

<fieldset>
  <legend>{label}</legend>
  <div>
    {#each servers as s (s)}
      <label class:on={value === s}>
        <input type="radio" name="server" value={s} bind:group={value} data-testid="login-server-{s}" />
        <img src={logos[s]} alt="" width="32" height="32" />
        <span>{s}</span>
      </label>
    {/each}
  </div>
</fieldset>

<style>
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    margin-block-end: var(--space-1);
    padding: 0;
    font-weight: 500;
    color: var(--color-text-muted);
  }
  div {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-2);
  }
  label {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-1);
    padding: var(--space-2);
    font-weight: 500;
    border: 1px solid var(--color-input-border);
    border-radius: var(--radius);
    cursor: pointer;
  }
  label:hover {
    background: var(--color-hover);
  }
  .on {
    border-color: var(--color-accent);
    box-shadow: inset 0 0 0 1px var(--color-accent);
  }
  label:focus-within {
    box-shadow: 0 0 0 3px var(--color-focus-ring);
  }
  input {
    position: absolute;
    opacity: 0;
  }
  img {
    object-fit: contain;
  }
</style>
