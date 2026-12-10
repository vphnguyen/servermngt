<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { formatTime, matches } from '../text.js';

  /** Quản trị người dùng (chỉ role Quản trị; API kiểm lại). Xóa tài khoản vẫn giữ lịch sử (tên người làm giữ nguyên). */
  let { me } = $props();

  const ROLES = ['Xem', 'Vận hành', 'Quản trị'];
  const ROLE_HINT = {
    Xem: 'Tra cứu mọi màn hình, export CSV',
    'Vận hành': 'Thêm/sửa server, đấu nối, gán/gỡ IP, nhập Excel sheet Server',
    'Quản trị': 'Mọi quyền: model, vị trí, switch, range, người dùng, backup',
  };

  let users = $state([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let query = $state('');
  let busy = $state(false);

  let adding = $state(null); // { username, password, role }
  let addError = $state('');
  let pwFor = $state(null); // { id, username, password }
  let rowError = $state({ id: 0, msg: '' });
  let delFor = $state(0); // id tài khoản đang hỏi xác nhận xóa

  async function load() {
    try {
      users = await api('/api/users');
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const shown = $derived(users.filter((u) => matches(u, query, ['username', 'role'])));
  const activeAdmins = $derived(users.filter((u) => u.role === 'Quản trị' && !u.disabled).length);

  async function create() {
    busy = true;
    addError = '';
    try {
      const u = await api('/api/users', { method: 'POST', body: adding });
      notice = `Đã tạo tài khoản ${u.username}`;
      adding = null;
      await load();
    } catch (err) {
      addError = err.message;
    } finally {
      busy = false;
    }
  }

  async function update(u, body, label) {
    busy = true;
    rowError = { id: 0, msg: '' };
    notice = '';
    try {
      await api(`/api/users/${u.id}`, { method: 'PUT', body });
      notice = `${label} ${u.username}`;
      await load();
    } catch (err) {
      rowError = { id: u.id, msg: err.message };
      await load(); // trả select role về giá trị thật
    } finally {
      busy = false;
    }
  }

  async function remove(u) {
    busy = true;
    rowError = { id: 0, msg: '' };
    notice = '';
    try {
      await api(`/api/users/${u.id}`, { method: 'DELETE' });
      notice = `Đã xóa tài khoản ${u.username} (lịch sử vẫn giữ)`;
      delFor = 0;
      await load();
    } catch (err) {
      rowError = { id: u.id, msg: err.message };
    } finally {
      busy = false;
    }
  }

  async function setPassword() {
    busy = true;
    rowError = { id: 0, msg: '' };
    try {
      await api(`/api/users/${pwFor.id}/password`, { method: 'POST', body: { password: pwFor.password } });
      notice = `Đã đặt lại mật khẩu cho ${pwFor.username} (các phiên đang mở đã bị đăng xuất)`;
      pwFor = null;
      await load();
    } catch (err) {
      rowError = { id: pwFor.id, msg: err.message };
    } finally {
      busy = false;
    }
  }
</script>

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm tài khoản…" aria-label="Tìm tài khoản" bind:value={query} />
  <button
    class="primary"
    disabled={adding != null}
    onclick={() => {
      adding = { username: '', password: '', role: 'Xem' };
      addError = '';
      notice = '';
    }}>+ Thêm tài khoản</button
  >
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">{users.length} tài khoản · {activeAdmins} Quản trị đang hoạt động</span>
</div>

{#if adding}
  <form
    class="card add"
    onsubmit={(e) => {
      e.preventDefault();
      create();
    }}
  >
    <label>Tên đăng nhập <input bind:value={adding.username} maxlength="64" autocomplete="off" required /></label>
    <label>
      Mật khẩu (≥ 8 ký tự)
      <input type="password" bind:value={adding.password} minlength="8" autocomplete="new-password" required />
    </label>
    <label>
      Role
      <select bind:value={adding.role}>
        {#each ROLES as r (r)}<option value={r}>{r}</option>{/each}
      </select>
    </label>
    <div class="actions">
      <button class="primary" type="submit" disabled={busy}>{busy ? 'Đang tạo…' : 'Tạo'}</button>
      <button type="button" disabled={busy} onclick={() => (adding = null)}>Hủy</button>
    </div>
    <p class="muted small hint">{ROLE_HINT[adding.role]}</p>
    {#if addError}<div class="err" role="alert">{addError}</div>{/if}
  </form>
{/if}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Tài khoản</th>
          <th>Role</th>
          <th>Trạng thái</th>
          <th>Đăng nhập gần nhất</th>
          <th class="num">Phiên đang mở</th>
          <th>Tạo lúc</th>
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan="7" class="empty">Đang tải…</td></tr>
        {:else}
          {#each shown as u (u.id)}
            {@const self = u.id === me?.id}
            <tr class:disabled={u.disabled}>
              <td>
                <b>{u.username}</b>
                {#if self}<span class="badge accent">bạn</span>{/if}
              </td>
              <td>
                <select
                  aria-label="Role của {u.username}"
                  value={u.role}
                  disabled={busy || self}
                  title={self ? 'Không tự đổi role của chính mình' : ROLE_HINT[u.role]}
                  onchange={(e) => update(u, { role: e.currentTarget.value }, `Đã đổi role của`)}
                >
                  {#each ROLES as r (r)}<option value={r}>{r}</option>{/each}
                </select>
              </td>
              <td>
                {#if u.disabled}<span class="badge danger">Đã khóa</span>{:else}<span class="badge">Hoạt động</span>{/if}
              </td>
              <td>{u.lastLoginAt ? formatTime(u.lastLoginAt) : '—'}</td>
              <td class="num">{u.sessions}</td>
              <td class="muted">{u.createdAt ? formatTime(u.createdAt) : '—'}</td>
              <td class="actions">
                <button disabled={busy} onclick={() => (pwFor = { id: u.id, username: u.username, password: '' })}>Đặt mật khẩu</button>
                {#if !self}
                  {#if u.disabled}
                    <button disabled={busy} onclick={() => update(u, { disabled: false }, 'Đã mở khóa')}>Mở khóa</button>
                  {:else}
                    <button disabled={busy} onclick={() => update(u, { disabled: true }, 'Đã khóa')}>Khóa</button>
                  {/if}
                  <button disabled={busy} onclick={() => (delFor = u.id)}>Xóa</button>
                {/if}
              </td>
            </tr>
            {#if delFor === u.id}
              <tr class="editing">
                <td colspan="7">
                  <span class="confirm">
                    Xóa hẳn tài khoản <b>{u.username}</b>? Lịch sử thao tác của người này vẫn giữ; tài khoản không khôi phục được.
                    <button class="danger" disabled={busy} onclick={() => remove(u)}>{busy ? 'Đang xóa…' : 'Xóa tài khoản'}</button>
                    <button disabled={busy} onclick={() => (delFor = 0)}>Hủy</button>
                  </span>
                </td>
              </tr>
            {/if}
            {#if pwFor?.id === u.id}
              <tr class="editing">
                <td colspan="7">
                  <form
                    class="pw"
                    onsubmit={(e) => {
                      e.preventDefault();
                      setPassword();
                    }}
                  >
                    Mật khẩu mới cho <b>{u.username}</b>:
                    <!-- svelte-ignore a11y_autofocus -->
                    <input type="password" bind:value={pwFor.password} minlength="8" autocomplete="new-password" autofocus required />
                    <button class="primary" type="submit" disabled={busy}>Lưu</button>
                    <button type="button" onclick={() => (pwFor = null)}>Hủy</button>
                    <span class="muted small">Người này sẽ bị đăng xuất khỏi mọi phiên.</span>
                  </form>
                </td>
              </tr>
            {/if}
            {#if rowError.id === u.id}
              <tr><td colspan="7" class="err-row"><div role="alert">{rowError.msg}</div></td></tr>
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    Xóa tài khoản vẫn giữ lịch sử ai đã làm gì (tên người làm giữ nguyên); khóa tài khoản sẽ đăng xuất ngay mọi phiên của người đó.
    Phải luôn còn ít nhất một Quản trị đang hoạt động.
  </p>
{/if}

<style>
  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }

  .confirm {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }

  .card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    padding: 14px 16px;
    margin-bottom: 12px;
  }

  .add {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    align-items: flex-end;
  }

  .add label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--text-muted);
  }

  .add .hint {
    flex-basis: 100%;
    margin: 0;
  }

  .actions {
    display: flex;
    gap: 6px;
  }

  td.actions {
    text-align: right;
  }

  tr.disabled td {
    color: var(--text-muted);
  }

  .pw {
    display: flex;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
  }

  .ok {
    color: var(--ok);
  }

  .err,
  .err-row {
    color: var(--danger);
  }

  .err-row {
    background: var(--danger-soft);
  }

  .small {
    font-size: 12px;
  }

  .hint {
    margin-top: 10px;
  }

  .editing {
    background: var(--accent-soft);
  }
</style>
