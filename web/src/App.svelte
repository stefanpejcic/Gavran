<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import Logo from './Logo.svelte';
  import Login from './Login.svelte';
  import ThemeSwitch from './ThemeSwitch.svelte';
  import LanguageSelect from './LanguageSelect.svelte';
  import { i18n } from './lib/locale.svelte';
  import { session } from './lib/session.svelte';

  const t = $derived(i18n.t);

  void session.load();
</script>

{#if session.status === 'anonymous'}
  <Login />
{:else if session.status === 'authenticated' && session.info}
  <div class="shell">
    <header>
      <div class="brand">
        <Logo />
        <span class="name">{t('app.name')}</span>
      </div>
      <div class="tools">
        <span class="who" data-testid="session-user">
          {t('session.user_at_server', { user: session.info.user, server: session.info.server })}
        </span>
        <LanguageSelect />
        <ThemeSwitch />
        <button type="button" class="logout" onclick={() => session.logout()} data-testid="logout">
          {t('session.logout')}
        </button>
      </div>
    </header>
    <main>
      <section class="welcome" data-testid="welcome">
        <h1>{t('welcome.title')}</h1>
        <p>{t('welcome.body')}</p>
      </section>
    </main>
  </div>
{/if}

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
    gap: var(--space-2);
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
    min-inline-size: 0;
  }
  .who {
    overflow: hidden;
    color: var(--color-text-muted);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .logout {
    padding-block: 0.3rem;
    padding-inline: 0.75rem;
    font: inherit;
    color: var(--color-text);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-input-border);
    border-radius: var(--radius);
    cursor: pointer;
  }
  .logout:hover {
    background: var(--color-hover);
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
  @media (max-width: 40rem) {
    .who {
      display: none;
    }
  }
</style>
