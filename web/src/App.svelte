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
  import { i18n } from './lib/locale.svelte';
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

  // "/" jumps to the sidebar filter, unless the user is typing somewhere
  function shortcut(e: KeyboardEvent) {
    if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return;
    const el = e.target as HTMLElement | null;
    if (el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName) || el.closest('.cm-editor'))) return;
    const filter = document.querySelector<HTMLInputElement>('[data-testid="nav-filter"]');
    if (!filter) return;
    e.preventDefault();
    filter.focus();
  }
</script>

<svelte:window onkeydown={shortcut} />

{#if session.status === 'anonymous'}
  <Login />
{:else if session.status === 'authenticated' && session.info}
  <div class="shell" class:menu-open={menuOpen}>
    <header>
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
          <span class="name">{t('app.name')}</span>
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
        <LanguageSelect />
        <ThemeSwitch />
        {#if !session.info.temp && !session.info.embedded}
          <button type="button" class="btn" onclick={() => (changingPassword = true)} data-testid="own-password-open">{t('users.own_password')}</button>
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
  </div>
  <Dialog />
  {#if changingPassword}
    <PasswordForm onclose={() => (changingPassword = false)} />
  {/if}
{/if}

<style>
  .shell {
    display: grid;
    grid-template-columns: var(--sidebar-width) 1fr;
    grid-template-rows: var(--header-height) 1fr;
    grid-template-areas: 'header header' 'sidebar main';
    block-size: 100%;
  }
  header {
    grid-area: header;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    padding-inline: var(--space-3);
    border-block-end: 1px solid var(--color-border);
    background: var(--color-surface-raised);
  }
  .shell > :global(.sidebar) {
    grid-area: sidebar;
  }
  main {
    grid-area: main;
    min-inline-size: 0;
    padding: var(--space-4);
    overflow: auto;
    background: var(--color-surface);
  }
  .brand {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--space-2);
    /* as wide as the sidebar, so the trail starts where the page does */
    inline-size: calc(var(--sidebar-width) - var(--space-3));
  }
  .trail {
    flex: 1;
    min-inline-size: 0;
    /* the header gap already gives part of the page padding */
    padding-inline-start: calc(var(--space-4) - var(--space-2));
  }
  .home {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    color: var(--color-text);
    text-decoration: none;
  }
  .name {
    font-weight: 600;
    font-size: 1.05rem;
  }
  .menu {
    display: none;
    padding: var(--space-1);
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
    color: var(--color-text-muted);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .version {
    margin-inline-start: var(--space-2);
    padding-block: 0.1rem;
    padding-inline: 0.4rem;
    font-size: 0.8rem;
    background: var(--color-hover);
    border-radius: var(--radius);
  }
  @media (max-width: 48rem) {
    .shell {
      grid-template-columns: 1fr;
      grid-template-areas: 'header' 'main';
    }
    .shell > :global(.sidebar) {
      display: none;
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
    .menu {
      display: block;
    }
    .brand {
      inline-size: auto;
    }
    .trail {
      display: none;
    }
    .who {
      display: none;
    }
  }
</style>
