<script>
  import { onMount } from 'svelte';
  import { api, UNAUTHORIZED_EVENT } from './lib/api.js';
  import ThemeToggle from './lib/ThemeToggle.svelte';
  import { app, loadAppName, loadVersion } from './lib/appname.svelte.js';
  import Login from './pages/Login.svelte';
  import Racks from './pages/Racks.svelte';
  import Ranges from './pages/Ranges.svelte';
  import ServerDetail from './pages/ServerDetail.svelte';
  import Servers from './pages/Servers.svelte';
  import Switches from './pages/Switches.svelte';
  import Settings from './pages/Settings.svelte';
  import Overview from './pages/Overview.svelte';
  import History from './pages/History.svelte';
  import SwitchPorts from './pages/SwitchPorts.svelte';

  const pages = [
    { id: 'overview', label: 'Tổng quan', hash: '#/' },
    { id: 'server', label: 'Server', hash: '#/server' },
    { id: 'rack', label: 'Layout', hash: '#/rack' },
    { id: 'range', label: 'Subnet / Zone', hash: '#/range' },
    { id: 'switch', label: 'Switch', hash: '#/switch' },
    { id: 'history', label: 'Lịch sử', hash: '#/history' },
    { id: 'settings', label: 'Settings', hash: '#/settings' },
  ];

  let user = $state(null);
  let checking = $state(true);
  let route = $state(parseHash());
  const page = $derived(route.page);

  // #/server, #/server/123, #/rack, #/rack/wide, #/rack/wide/5, #/range, #/switch, #/settings, #/settings/sites, #/settings/buildings, #/settings/rooms, #/settings/racks
  // #/range?tab=Mgmt&q=..., #/switch?q=...: mở tab tương ứng và điền sẵn ô tìm (link từ trang server).
  function parseHash() {
    const [h, qs] = location.hash.split('?');
    if (qs != null && (h === '#/range' || h === '#/switch')) {
      const p = new URLSearchParams(qs);
      return { page: h.slice(2), id: null, q: p.get('q') ?? '', tab: p.get('tab') ?? '', nonce: Date.now() };
    }
    let m = /^#\/server\/(\d+)$/.exec(h);
    if (m) return { page: 'server', id: Number(m[1]) };
    m = /^#\/switch\/(\d+)$/.exec(h);
    if (m) return { page: 'switch', id: Number(m[1]) };
    m = /^#\/rack(\/wide(?:\/(\d+))?)?$/.exec(h);
    if (m) return { page: 'rack', id: null, mode: m[1] ? 'wide' : 'grid', focusId: m[2] ? Number(m[2]) : null };
    m = /^#\/settings(?:\/(sites|buildings|rooms|racks|server-models|switch-models|users|backup|issues|ping))?$/.exec(h);
    if (m) return { page: 'settings', id: null, section: m[1] ?? 'general' };
    // Màn mở đầu là Tổng quan (#/, hoặc chưa có hash).
    return { page: pages.find((p) => p.hash === h)?.id ?? 'overview', id: null };
  }

  onMount(loadAppName);
  onMount(loadVersion);

  onMount(() => {
    const onHash = () => (route = parseHash());
    const onUnauthorized = () => (user = null);
    addEventListener('hashchange', onHash);
    addEventListener(UNAUTHORIZED_EVENT, onUnauthorized);

    api('/api/me', { silent401: true })
      .then((u) => (user = u))
      .catch(() => (user = null))
      .finally(() => (checking = false));

    return () => {
      removeEventListener('hashchange', onHash);
      removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    };
  });

  async function logout() {
    try {
      await api('/api/logout', { method: 'POST', silent401: true });
    } finally {
      user = null;
    }
  }
</script>

{#if checking}
  <div class="center muted">Đang tải…</div>
{:else if !user}
  <Login onLogin={(u) => (user = u)} />
{:else}
  <header>
    <a class="brand" href="#/" title="Về Tổng quan">
      <img src="/favicon.svg" alt="" width="28" height="28" />
      <span>{app.name}</span>
      {#if app.version}<span class="ver" title="Version đang chạy">v{app.version}</span>{/if}
    </a>
    <nav aria-label="Màn hình">
      {#each pages as p (p.id)}
        <a href={p.hash} class:active={page === p.id} aria-current={page === p.id ? 'page' : undefined}>
          {p.label}
        </a>
      {/each}
    </nav>
    <div class="right">
      <span class="who">
        <strong>{user.username}</strong>
        <span class="badge">{user.role}</span>
      </span>
      <ThemeToggle />
      <button onclick={logout}>Đăng xuất</button>
    </div>
  </header>

  <main>
    {#if page === 'overview'}
      <Overview {user} />
    {:else if page === 'history'}
      <History isAdmin={user.role === 'Quản trị'} />
    {:else if page === 'switch'}
      {#if route.id}
        {#key route.id}<SwitchPorts id={route.id} {user} />{/key}
      {:else}
        <Switches {user} q={route.q} nonce={route.nonce} />
      {/if}
    {:else if page === 'settings'}
      <Settings {user} section={route.section} />
    {:else if page === 'range'}
      <Ranges {user} q={route.q} tab={route.tab} nonce={route.nonce} />
    {:else if page === 'rack'}
      <Racks {user} mode={route.mode} focusId={route.focusId} />
    {:else if route.id}
      {#key route.id}
        <ServerDetail id={route.id} {user} />
      {/key}
    {:else}
      <Servers {user} />
    {/if}
  </main>
{/if}

<style>
  .center {
    min-height: 100vh;
    display: grid;
    place-items: center;
  }

  header {
    display: flex;
    align-items: center;
    gap: 24px;
    padding: 0 20px;
    height: 56px;
    background: var(--surface);
    border-bottom: 1px solid var(--border);
    position: sticky;
    top: 0;
    z-index: 5;
  }

  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 700;
    font-size: 16px;
    color: inherit;
    text-decoration: none;
    white-space: nowrap;
  }

  .ver {
    font-size: 12px;
    font-weight: 500;
    color: var(--text-muted);
  }

  nav {
    display: flex;
    gap: 4px;
    height: 100%;
  }

  nav a {
    display: flex;
    align-items: center;
    padding: 0 14px;
    color: var(--text-muted);
    text-decoration: none;
    font-weight: 500;
    border-bottom: 2px solid transparent;
  }

  nav a:hover {
    color: var(--text);
  }

  nav a.active {
    color: var(--accent);
    border-bottom-color: var(--accent);
  }

  .right {
    margin-left: auto;
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .who {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  main {
    padding: 16px 20px;
  }
</style>
