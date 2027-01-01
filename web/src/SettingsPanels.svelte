<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import { i18n } from './lib/locale.svelte';
  import { session } from './lib/session.svelte';
  import LanguageSelect from './LanguageSelect.svelte';
  import ThemeSwitch from './ThemeSwitch.svelte';
  import PasswordForm from './PasswordForm.svelte';

  const t = $derived(i18n.t);
  let changingPassword = $state(false);
</script>

<div class="panels">
  <section class="panel" data-testid="home-general">
    <h2>{t('home.general')}</h2>
    {#if !session.info?.temp && !session.info?.embedded}
      <button class="btn" type="button" onclick={() => (changingPassword = true)} data-testid="home-password">{t('users.own_password')}</button>
    {:else}
      <p class="muted">{t('errors.account.temporary')}</p>
    {/if}
  </section>
  <section class="panel" data-testid="home-appearance">
    <h2>{t('home.appearance')}</h2>
    <div class="field">
      <span>{t('settings.language')}</span>
      <LanguageSelect />
    </div>
    <div class="field">
      <span>{t('settings.theme')}</span>
      <ThemeSwitch />
    </div>
    <p class="muted">{t('home.kept_in_browser')}</p>
  </section>
</div>

{#if changingPassword}
  <PasswordForm onclose={() => (changingPassword = false)} />
{/if}

<style>
  .panels {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .panel {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-2);
    padding: 1.35rem 1.5rem;
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-soft);
  }
  h2 {
    margin: 0;
    font-size: 1rem;
  }
  .field {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }
  .field span {
    min-inline-size: 6rem;
    color: var(--color-text-muted);
  }
  p {
    margin: 0;
    font-size: 0.85rem;
  }
</style>
