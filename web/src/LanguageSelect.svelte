<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n, LOCALES } from './lib/locale.svelte';

  const t = $derived(i18n.t);
</script>

<select
  aria-label={t('settings.language')}
  data-testid="language-select"
  value={i18n.locale}
  onchange={(e) => void i18n.set(e.currentTarget.value)}
>
  {#each LOCALES as l (l)}
    <option value={l}>{t(`language.${l}`)}</option>
  {/each}
</select>

<style>
  select {
    padding-block: 0.25rem;
    padding-inline: 0.5rem;
    font: inherit;
    color: var(--color-text);
    background: var(--color-input-bg);
    border: 1px solid var(--color-input-border);
    border-radius: var(--radius);
  }
</style>
