<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import Logo from './Logo.svelte';
  import ThemeSwitch from './ThemeSwitch.svelte';
  import LanguageSelect from './LanguageSelect.svelte';
  import { i18n } from './lib/locale.svelte';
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
  <div class="corner">
    <LanguageSelect />
    <ThemeSwitch />
  </div>
  <form class="card" onsubmit={submit} data-testid="login-form">
    <div class="head">
      <Logo />
      <h1>{t('login.title')}</h1>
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

    {#if failure}
      <p class="error" role="alert" data-testid="login-error">{errorMessage(t, failure)}</p>
    {/if}

    <button type="submit" disabled={busy} data-testid="login-submit">
      {busy ? t('login.signing_in') : t('login.submit')}
    </button>
  </form>
</div>

<style>
  .page {
    position: relative;
    display: grid;
    place-items: center;
    min-block-size: 100%;
    padding: var(--space-3);
    background: var(--color-surface);
  }
  .corner {
    position: absolute;
    inset-block-start: var(--space-3);
    inset-inline-end: var(--space-3);
    display: flex;
    gap: var(--space-2);
    align-items: center;
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    inline-size: min(100%, 24rem);
    padding: var(--space-4);
    background: var(--color-surface-raised);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
  }
  .head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  h1 {
    margin: 0;
    font-size: 1.25rem;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  label span {
    font-weight: 500;
    color: var(--color-text-muted);
  }
  .row {
    display: flex;
    gap: var(--space-2);
  }
  .grow {
    flex: 1;
  }
  .port {
    inline-size: 6rem;
  }
  input,
  select {
    padding-block: 0.5rem;
    padding-inline: 0.625rem;
    font: inherit;
    color: var(--color-text);
    background: var(--color-input-bg);
    border: 1px solid var(--color-input-border);
    border-radius: var(--radius);
  }
  input:focus,
  select:focus {
    outline: none;
    border-color: var(--color-focus);
    box-shadow: 0 0 0 3px var(--color-focus-ring);
  }
  button {
    padding-block: 0.55rem;
    font: inherit;
    font-weight: 600;
    color: var(--color-accent-text);
    background: var(--color-accent);
    border: none;
    border-radius: var(--radius);
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.7;
    cursor: progress;
  }
  .error {
    margin: 0;
    padding: var(--space-2);
    color: var(--color-danger);
    background: color-mix(in srgb, var(--color-danger) 8%, transparent);
    border-radius: var(--radius);
  }
</style>
