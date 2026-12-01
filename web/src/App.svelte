<script>
  import { onMount } from 'svelte';
  import { api, UNAUTHORIZED_EVENT } from './lib/api.js';
  import ThemeToggle from './lib/ThemeToggle.svelte';
  import Login from './pages/Login.svelte';
  import ServerDetail from './pages/ServerDetail.svelte';
  import Servers from './pages/Servers.svelte';
  import Switches from './pages/Switches.svelte';

  const pages = [
    { id: 'server', label: 'Server', hash: '#/server' },
    { id: 'switch', label: 'Switch', hash: '#/switch' },
  ];

  let user = $state(null);
  let checking = $state(true);
  let route = $state(parseHash());
  const page = $derived(route.page);

  // #/server, #/server/123, #/switch
  function parseHash() {
    const m = /^#\/server\/(\d+)$/.exec(location.hash);
    if (m) return { page: 'server', id: Number(m[1]) };
    return { page: pages.find((p) => p.hash === location.hash)?.id ?? 'server', id: null };
  }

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
    <div class="brand">ServerMNGT</div>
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
    {#if page === 'switch'}
      <Switches />
    {:else if route.id}
      {#key route.id}
        <ServerDetail id={route.id} {user} />
      {/key}
    {:else}
      <Servers />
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
    font-weight: 700;
    font-size: 16px;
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
