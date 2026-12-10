<script>
  import { api } from '../lib/api.js';
  import ThemeToggle from '../lib/ThemeToggle.svelte';
  import { app } from '../lib/appname.svelte.js';

  let { onLogin } = $props();

  let username = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const u = await api('/api/login', { method: 'POST', body: { username, password }, silent401: true });
      onLogin(u);
    } catch (err) {
      error = err.message;
      password = '';
    } finally {
      busy = false;
    }
  }
</script>

<div class="page">
  <div class="theme"><ThemeToggle /></div>
  <form class="card" onsubmit={submit}>
    <img class="logo" src="/favicon.svg" alt="" width="44" height="44" />
    <h1>{app.name}</h1>
    <p class="muted">Quản lý server, rack, switch và IP</p>

    <label>
      Tên đăng nhập
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:value={username} autocomplete="username" autofocus required />
    </label>
    <label>
      Mật khẩu
      <input type="password" bind:value={password} autocomplete="current-password" required />
    </label>

    {#if error}
      <div class="error-box" role="alert">{error}</div>
    {/if}

    <button class="primary" type="submit" disabled={busy}>
      {busy ? 'Đang đăng nhập…' : 'Đăng nhập'}
    </button>
    {#if app.version}<p class="ver muted">Version {app.version}</p>{/if}
  </form>
</div>

<style>
  .page {
    min-height: 100vh;
    display: grid;
    place-items: center;
    padding: 16px;
  }

  .theme {
    position: fixed;
    top: 12px;
    right: 16px;
  }

  .card {
    width: 100%;
    max-width: 360px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 12px;
    box-shadow: var(--shadow);
    padding: 28px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .logo {
    display: block;
  }

  .ver {
    margin: 0;
    font-size: 12px;
    text-align: center;
  }

  h1 {
    margin: 0;
    font-size: 22px;
  }

  p {
    margin: -8px 0 4px;
  }

  label {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-weight: 500;
  }

  button {
    margin-top: 4px;
    min-height: 38px;
  }
</style>
