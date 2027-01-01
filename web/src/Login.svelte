<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import Logo from './Logo.svelte';
  import ThemeSwitch from './ThemeSwitch.svelte';
  import LanguageSelect from './LanguageSelect.svelte';
  import DbArt from './DbArt.svelte';
  import { i18n } from './lib/locale.svelte';
  import { brand } from './lib/brand.svelte';
  import { session } from './lib/session.svelte';
  import { errorMessage } from './lib/errors';
  import { ApiError } from './lib/api';
  import { loadRemembered, saveRemembered } from './lib/remember';

  const t = $derived(i18n.t);
  const mode = $derived(session.config?.mode ?? 'fixed');
  const servers = $derived(session.config?.servers ?? []);

  const remembered = loadRemembered();
  let server = $state(remembered.server ?? '');
  let host = $state(remembered.host ?? '');
  let port = $state(remembered.port ? String(remembered.port) : '');
  // The demo comes with its account filled in, on either server. Any password does there; this one is long and unique
  // because browsers warn about simple ones found in leaks.
  const [demo, demoPassword] = import.meta.env.MODE === 'demo' ? ['demo', 'raven-nest-27-quiet-harbor'] : ['', ''];
  let Picker = $state<typeof import('./demo/ServerPicker.svelte').default>();
  if (import.meta.env.MODE === 'demo') void import('./demo/ServerPicker.svelte').then((m) => (Picker = m.default));
  let user = $state(remembered.user || demo);
  let password = $state(demoPassword);
  let busy = $state(false);
  // kept as the raw error so the message follows a language switch
  let failure = $state<unknown>(null);

  // SSO failures land here as ?error=code
  const fromRedirect = new URLSearchParams(location.search).get('error');
  if (fromRedirect) {
    failure = new ApiError(fromRedirect, 0);
    history.replaceState(null, '', location.pathname);
  }

  // a host app can link to the login with the server filled in, as /?server=name
  const fromLink = new URLSearchParams(location.search).get('server');
  if (fromLink) {
    server = fromLink;
    history.replaceState(null, '', location.pathname);
  }

  $effect(() => {
    if (mode === 'list' && servers.length && !servers.includes(server)) server = servers[0];
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    failure = null;
    const p = port ? Number(port) : undefined;
    try {
      await session.login({
        server: mode === 'list' || mode === 'socket' ? server.trim() : undefined,
        host: mode === 'any' ? host.trim() : undefined,
        port: mode === 'any' ? p : undefined,
        user,
        password,
      });
      saveRemembered({ server, host: host.trim(), port: p, user });
      password = demoPassword;
    } catch (err) {
      failure = err;
    } finally {
      busy = false;
    }
  }
</script>

<div class="page">
  <div class="side">
    <div class="brand"><Logo />{#if !brand.logo}<span>{brand.name}</span>{/if}</div>
    <div class="middle">
  <form onsubmit={submit} data-testid="login-form">
    <h1>{t('login.title')}<span class="stop" class:bad={failure} aria-hidden="true">.</span></h1>
    <!-- the place of the message is always there, so the fields don't move -->
    <div class="message">
      {#if failure}
        <p class="error" role="alert" data-testid="login-error">{errorMessage(t, failure)}</p>
      {/if}
    </div>

    {#if mode === 'list' && Picker}
      <Picker label={t('login.server')} {servers} bind:value={server} />
    {:else if mode === 'list'}
      <label>
        <span>{t('login.server')}</span>
        <select bind:value={server} name="server" data-testid="login-server">
          {#each servers as s (s)}
            <option value={s}>{s}</option>
          {/each}
        </select>
      </label>
    {:else if mode === 'socket'}
      <label>
        <span>{t('login.account')}</span>
        <input
          bind:value={server}
          name="server"
          required
          autocapitalize="off"
          spellcheck="false"
          placeholder={t('login.account_placeholder')}
          data-testid="login-server"
        />
      </label>
    {:else if mode === 'any'}
      <div class="row">
        <label class="grow">
          <span>{t('login.host')}</span>
          <input
            bind:value={host}
            name="host"
            required
            autocomplete="url"
            autocapitalize="off"
            spellcheck="false"
            placeholder={t('login.host_placeholder')}
            data-testid="login-host"
          />
        </label>
        <label class="port">
          <span>{t('login.port')}</span>
          <input bind:value={port} name="port" inputmode="numeric" pattern="[0-9]*" placeholder="3306" data-testid="login-port" />
        </label>
      </div>
    {/if}

    <label>
      <span>{t('login.user')}</span>
      <input
        bind:value={user}
        name="username"
        required
        autocomplete="username"
        autocapitalize="off"
        spellcheck="false"
        data-testid="login-user"
      />
    </label>
    <label>
      <span>{t('login.password')}</span>
      <input bind:value={password} name="password" type="password" autocomplete="current-password" data-testid="login-password" />
    </label>

    <button class="submit" type="submit" disabled={busy} data-testid="login-submit">
      {busy ? t('login.signing_in') : t('login.submit')}
    </button>
  </form>
    </div>
    <div class="foot">
      <LanguageSelect />
      <ThemeSwitch />
    </div>
  </div>
  <!-- the server lights up bay by bay while someone signs in -->
  <div class="stage on-dark">
    <div class="scene"><DbArt lit={Math.min(8, password.length)} on={busy || password.length > 0} /></div>
  </div>
</div>

<style>
  .page {
    display: grid;
    grid-template-columns: 42% minmax(0, 1fr);
    min-block-size: 100%;
    background: var(--color-bg);
  }
  .side {
    display: flex;
    flex-direction: column;
    min-inline-size: 0;
    padding: 2.3rem clamp(1.75rem, 4vw, 4.5rem);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    font-size: 1.3rem;
    font-weight: 600;
    letter-spacing: -0.02em;
  }
  .brand :global(.logo) {
    inline-size: 34px;
    block-size: 34px;
  }
  .middle {
    display: flex;
    flex: 1;
    align-items: center;
    padding-block: 2rem;
  }
  form {
    display: flex;
    flex-direction: column;
    gap: 1.3rem;
    inline-size: 100%;
    max-inline-size: 27rem;
  }
  h1 {
    margin: 0;
    font-size: clamp(2.6rem, 4.2vw, 3.9rem);
    line-height: 1.02;
    font-weight: 600;
    letter-spacing: -0.05em;
    text-wrap: balance;
  }
  .stop {
    color: var(--color-accent);
  }
  .stop.bad {
    color: var(--color-danger);
  }
  .message {
    min-block-size: 3.2rem;
    line-height: 1.6rem;
  }
  .error {
    margin: 0;
    padding-inline-start: 0.85rem;
    border-inline-start: 2px solid var(--color-danger);
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
    font-weight: 500;
  }
  .row {
    display: flex;
    gap: var(--space-2);
  }
  .grow {
    flex: 1;
    min-inline-size: 0;
  }
  .port {
    inline-size: 6rem;
  }
  form input,
  form select {
    inline-size: 100%;
    block-size: 48px;
    padding-inline: 0.85rem;
    font: inherit;
    font-size: 1.07rem;
    font-weight: 400;
    color: var(--color-text);
    background: var(--color-input-bg);
    border: 1px solid var(--color-input-border);
    border-radius: 10px;
  }
  input:focus,
  select:focus {
    outline: none;
    border-color: var(--color-focus);
    box-shadow: 0 0 0 3px var(--color-focus-ring);
  }
  .submit {
    block-size: 48px;
    font: inherit;
    font-size: 1.07rem;
    font-weight: 600;
    color: var(--color-primary-text);
    background: var(--color-primary);
    border: none;
    border-radius: 10px;
    cursor: pointer;
  }
  .submit:hover:not(:disabled) {
    background: var(--color-primary-hover);
  }
  .submit:disabled {
    opacity: 0.7;
    cursor: progress;
  }
  .foot {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    justify-content: space-between;
  }
  .foot :global(select) {
    padding-block: 0.35rem;
    margin-inline-start: -0.5rem;
    color: var(--color-text-muted);
    background: transparent;
    border-color: transparent;
    cursor: pointer;
  }
  .stage {
    position: sticky;
    inset-block-start: var(--gap);
    display: grid;
    place-items: center;
    block-size: calc(100svh - 2 * var(--gap));
    margin: var(--gap);
    margin-inline-start: 0;
    overflow: hidden;
    background: var(--stage);
    border-radius: var(--radius-panel);
  }
  .scene {
    inline-size: min(112%, 66rem);
  }
  .scene :global(.art) {
    inline-size: 100%;
    block-size: auto;
  }
  @media (max-width: 73rem) {
    .page {
      display: flex;
      flex-direction: column-reverse;
      justify-content: flex-end;
    }
    .side {
      flex: 1;
      padding: 1.5rem 1.7rem;
    }
    .middle {
      align-items: flex-start;
      padding-block: 1.75rem;
    }
    form {
      max-inline-size: none;
      gap: 1.1rem;
    }
    .stage {
      position: relative;
      inset: auto;
      block-size: 15rem;
      margin: var(--gap) var(--gap) 0;
    }
    .scene {
      inline-size: 29rem;
    }
  }
</style>
