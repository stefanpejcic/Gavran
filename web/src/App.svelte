<!-- SPDX-License-Identifier: GPL-3.0-or-later -->
<script lang="ts">
  import Logo from './Logo.svelte';
  import Login from './Login.svelte';
  import ThemeSwitch from './ThemeSwitch.svelte';
  import LanguageSelect from './LanguageSelect.svelte';
  import PasswordForm from './PasswordForm.svelte';
  import Sidebar from './Sidebar.svelte';
  import HomeView from './HomeView.svelte';
  import Breadcrumb from './Breadcrumb.svelte';
  import TopTabs from './TopTabs.svelte';
  import DatabaseView from './DatabaseView.svelte';
  import TableView from './TableView.svelte';
  import Dialog from './Dialog.svelte';
  import NoticeBar from './NoticeBar.svelte';
  import Dock from './Dock.svelte';
  import { i18n } from './lib/locale.svelte';
  import { brand } from './lib/brand.svelte';
  import { session } from './lib/session.svelte';
  import { nav } from './lib/nav.svelte';
  import { router } from './lib/router.svelte';
  import { notice } from './lib/notice.svelte';
  import { routePath, href } from './lib/route';

  const t = $derived(i18n.t);
  const route = $derived(router.route);
  let menuOpen = $state(false);

  void session.load();

  $effect(() => {
    if (session.status === 'authenticated') {
      void nav.loadServer().catch(() => undefined);
      void nav.loadDatabases();
    } else {
      nav.reset();
    }
  });

  $effect(() => {
    if (session.status === 'authenticated' && route.db !== undefined) void nav.loadTables(route.db);
  });

  // a notice belongs to the page it was shown on
  let lastPath = '';
  $effect(() => {
    const p = routePath(route);
    if (lastPath && p !== lastPath && notice.current?.kind === 'error') notice.clear();
    lastPath = p;
    menuOpen = false;
  });

  let changingPassword = $state(false);

  async function logout() {
    await session.logout();
    router.go({}, true);
  }

  // Ctrl+K jumps to the sidebar filter, "/" too unless the user is typing somewhere
  function shortcut(e: KeyboardEvent) {
    const k = (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k';
    if (!k && (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey)) return;
    const el = e.target as HTMLElement | null;
    if (!k && el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName) || el.closest('.cm-editor'))) return;
    const filter = document.querySelector<HTMLInputElement>('[data-testid="nav-filter"]');
    if (!filter || document.querySelector('dialog[open]')) return;
    e.preventDefault();
    filter.focus();
    filter.select();
  }
</script>

<svelte:window onkeydown={shortcut} />

{#if session.status === 'anonymous'}
  <Login />
{:else if session.status === 'authenticated' && session.info}
  <div class="shell" class:menu-open={menuOpen}>
    <header class="on-dark">
      <div class="brand">
        <button
          class="menu"
          type="button"
          aria-label={t('nav.menu')}
          aria-expanded={menuOpen}
          onclick={() => (menuOpen = !menuOpen)}
        >
          <svg class="icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M2 4h12M2 8h12M2 12h12" /></svg>
        </button>
        <a
          class="home"
          href={href({})}
          onclick={(e) => {
            e.preventDefault();
            router.go({});
          }}
        >
          <Logo />
          {#if !brand.logo}<span class="name">{brand.name}</span>{/if}
        </a>
      </div>
      <div class="trail"><Breadcrumb {route} /></div>
      <div class="tools">
        <span class="who">
          <span data-testid="session-user">{session.info.user}</span>
          {#if nav.server}
            <span class="version" data-testid="server-version">{nav.server.name} {nav.server.server.version}</span>
          {/if}
        </span>
        <span class="extras"><LanguageSelect /><ThemeSwitch /></span>
        {#if !session.info.temp && !session.info.embedded}
          <button type="button" class="btn password" onclick={() => (changingPassword = true)} data-testid="own-password-open">{t('users.own_password')}</button>
        {/if}
        {#if !session.info.embedded}
          <button type="button" class="btn" onclick={logout} data-testid="logout">{t('session.logout')}</button>
        {:else if session.info.exit}
          <button type="button" class="btn" onclick={logout} data-testid="logout">{t('session.exit')}</button>
        {/if}
      </div>
    </header>
    <Sidebar />
    <main>
      <TopTabs {route} />
      <NoticeBar />
      {#if route.server}
        {#await import('./ServerPages.svelte') then m}
          <m.default tab={route.server} />
        {/await}
      {:else if route.sql}
        {#key route.db ?? ''}
          {#await import('./SqlView.svelte') then m}
            <m.default db={route.db ?? ''} />
          {/await}
        {/key}
      {:else if route.db === undefined}
        <HomeView />
      {:else if route.designer}
        {#key route.db}
          {#await import('./DesignerView.svelte') then m}
            <m.default db={route.db} />
          {/await}
        {/key}
      {:else if route.table === undefined}
        {#key route.db}
          <DatabaseView db={route.db} tab={route.dbtab ?? 'structure'} />
        {/key}
      {:else}
        {#key `${route.db}\u0000${route.schema ?? ''}\u0000${route.table}\u0000${JSON.stringify(route.filters ?? [])}\u0000${route.search ?? ''}`}
          <TableView db={route.db} table={route.table} schema={route.schema} tab={route.tabletab ?? 'browse'} initialFilters={route.filters} initialSearch={route.search} />
        {/key}
      {/if}
    </main>
    <Dock {menuOpen} ontoggle={() => (menuOpen = !menuOpen)} />
  </div>
  <Dialog />
  {#if changingPassword}
    <PasswordForm onclose={() => (changingPassword = false)} />
  {/if}
{/if}

<style>
  /* one dark frame around the page, the content is a light panel set into it */
  .shell {
    display: grid;
    grid-template-columns: var(--sidebar-width) minmax(0, 1fr);
    grid-template-rows: var(--header-height) minmax(0, 1fr);
    grid-template-areas: 'header header' 'sidebar main';
    block-size: 100%;
    padding-block-end: var(--gap);
    padding-inline-end: var(--gap);
    background:
      var(--shell-light),
      var(--shell);
  }
  header {
    grid-area: header;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    padding-inline: 1rem var(--space-1);
  }
  .shell > :global(.sidebar) {
    grid-area: sidebar;
  }
  main {
    grid-area: main;
    min-inline-size: 0;
    padding: var(--space-4);
    overflow: auto;
    background: var(--color-bg);
    border-radius: var(--radius-panel);
  }
  .brand {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--space-2);
    /* as wide as the sidebar, so the trail starts where the page does */
    inline-size: calc(var(--sidebar-width) - 1rem);
  }
  .trail {
    flex: 1;
    min-inline-size: 0;
    padding-inline-start: var(--space-2);
  }
  .home {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    color: #fafafa;
    text-decoration: none;
  }
  .home :global(.logo) {
    inline-size: 2.3rem;
    block-size: 2.3rem;
  }
  .name {
    font-weight: 600;
    font-size: 1.2rem;
    letter-spacing: -0.02em;
  }
  .menu {
    display: none;
    place-items: center;
    inline-size: 2.5rem;
    block-size: 2.5rem;
    padding: 0;
    color: var(--color-text);
    background: none;
    border: none;
    cursor: pointer;
  }
  .tools {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-inline-size: 0;
  }
  .who {
    overflow: hidden;
    padding: 0.55rem 0.85rem;
    font-weight: 500;
    color: var(--color-text);
    text-overflow: ellipsis;
    white-space: nowrap;
    background: rgb(255 255 255 / 0.07);
    border-radius: 11px;
  }
  .extras {
    display: flex;
    gap: var(--space-2);
    align-items: center;
  }
  .version {
    margin-inline-start: var(--space-2);
    font-weight: 400;
    color: var(--color-text-muted);
  }
  @media (max-width: 75rem) {
    .version {
      display: none;
    }
  }
  @media (max-width: 62rem) {
    .who {
      display: none;
    }
  }
  @media (max-width: 48rem) {
    .shell {
      grid-template-columns: minmax(0, 1fr);
      grid-template-areas: 'header' 'main';
      padding: 0;
    }
    header {
      padding-inline: var(--space-2);
    }
    .shell > :global(.sidebar) {
      display: none;
      padding-block-end: 6rem;
    }
    .shell.menu-open {
      grid-template-areas: 'header' 'sidebar';
    }
    .shell.menu-open > :global(.sidebar) {
      display: flex;
    }
    .shell.menu-open main {
      display: none;
    }
    main {
      padding: var(--space-3) var(--space-3) 7.5rem;
      border-radius: var(--radius-panel) var(--radius-panel) 0 0;
    }
    .menu {
      display: grid;
    }
    .brand {
      inline-size: auto;
    }
    .trail {
      display: none;
    }
    /* the home page has these too */
    .extras,
    .password {
      display: none;
    }
  }
</style>
