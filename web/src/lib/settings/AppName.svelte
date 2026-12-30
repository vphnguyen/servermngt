<script>
  import { api } from '../api.js';
  import { app, DEFAULT_APP_NAME, setAppName } from '../appname.svelte.js';

  /** Đổi tên hệ thống (chỉ Quản trị): áp dụng cho mọi người dùng, ghi lịch sử. */
  let name = $state(app.name);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');

  async function save(value) {
    busy = true;
    error = '';
    notice = '';
    try {
      const res = await api('/api/app-name', { method: 'PUT', body: { name: value } });
      setAppName(res.name);
      name = res.name;
      notice = 'Đã lưu';
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<section class="card">
  <h2>Tên hệ thống</h2>
  <p class="muted small">Hiện ở thanh trên cùng, trang đăng nhập và tiêu đề tab trình duyệt. Áp dụng cho mọi người dùng.</p>
  {#if app.version}<p class="small">Version đang chạy: <strong>{app.version}</strong></p>{/if}
  <form class="row" onsubmit={(e) => (e.preventDefault(), save(name))}>
    <input bind:value={name} maxlength="40" aria-label="Tên hệ thống" placeholder={DEFAULT_APP_NAME} />
    <button class="primary" type="submit" disabled={busy || name.trim() === app.name}>{busy ? 'Đang lưu…' : 'Lưu'}</button>
    {#if app.name !== DEFAULT_APP_NAME}
      <button type="button" disabled={busy} onclick={() => save('')}>Về mặc định ({DEFAULT_APP_NAME})</button>
    {/if}
    {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  </form>
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
</section>

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
  }

  input {
    width: 260px;
  }

  .small {
    font-size: 12px;
  }

  .ok {
    color: var(--ok);
  }
</style>
