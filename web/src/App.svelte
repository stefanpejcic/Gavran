<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import Logo from './Logo.svelte';
  import ThemeSwitch from './ThemeSwitch.svelte';
  import LanguageSelect from './LanguageSelect.svelte';
  import { i18n } from './lib/locale.svelte';

  const t = $derived(i18n.t);
</script>

<div class="shell">
  <header>
    <div class="brand">
      <Logo />
      <span class="name">{t('app.name')}</span>
    </div>
    <div class="tools">
      <LanguageSelect />
      <ThemeSwitch />
    </div>
  </header>
  <main>
    <section class="welcome" data-testid="welcome">
      <h1>{t('welcome.title')}</h1>
      <p>{t('welcome.body')}</p>
    </section>
  </main>
</div>

<style>
  .shell {
    display: grid;
    grid-template-rows: var(--header-height) 1fr;
    block-size: 100%;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-inline: var(--space-3);
    border-block-end: 1px solid var(--color-border);
    background: var(--color-surface-raised);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .name {
    font-weight: 600;
    font-size: 1.05rem;
  }
  .tools {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  main {
    display: grid;
    place-items: center;
    background: var(--color-surface);
  }
  .welcome {
    max-inline-size: 32rem;
    padding: var(--space-4);
    text-align: center;
  }
  h1 {
    margin-block: 0 var(--space-2);
    font-size: 1.5rem;
  }
  p {
    margin: 0;
    color: var(--color-text-muted);
  }
</style>
