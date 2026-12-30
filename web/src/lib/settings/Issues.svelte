<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { formatTime, matches } from '../text.js';
  import MultiSelect from '../MultiSelect.svelte';

  /** Danh sách "cần chuẩn hóa" sinh ra khi chuyển từ Excel. Vận hành trở lên đánh dấu đã xử lý / mở lại. */
  let { canEdit } = $props();

  let items = $state([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  let kind = $state([]); // loại đang chọn, rỗng = mọi loại
  let show = $state('open'); // open | done | all
  let busy = $state(0);

  async function load() {
    try {
      items = await api('/api/issues');
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const kinds = $derived([...new Set(items.map((i) => i.kind))].sort());
  const openCount = $derived(items.filter((i) => !i.resolvedAt).length);
  const shown = $derived(
    items
      .filter((i) => show === 'all' || (show === 'open') === !i.resolvedAt)
      .filter((i) => kind.length === 0 || kind.includes(i.kind))
      .filter((i) => matches({ ...i, assignee: assigneeLabel(i) }, query, ['kind', 'target', 'detail', 'todo', 'assignee'])),
  );

  // Thêm tay một mục cần xử lý.
  // Ô "Giao cho": '' = chưa giao, ALL = mọi người, còn lại = id người dùng.
  const ALL = 'all';
  const EMPTY = { id: 0, kind: '', target: '', detail: '', todo: '', assignee: '' };
  // Người được giao (Vận hành trở lên mới tải được danh sách; Xem không giao việc được).
  let users = $state([]);
  const assigneeOf = (it) => (it.assignAll ? ALL : it.assigneeId ? String(it.assigneeId) : '');
  const assigneeLabel = (it) => (it.assignAll ? 'Mọi người' : (it.assignee ?? ''));
  // Thêm mới (it = null) hoặc sửa một mục có sẵn.
  async function startAdd(it = null) {
    adding = it
      ? { id: it.id, kind: it.kind, target: it.target, detail: it.detail, todo: it.todo ?? '', assignee: assigneeOf(it) }
      : { ...EMPTY };
    if (users.length === 0) {
      try {
        users = await api('/api/users/names');
      } catch (err) {
        error = err.message;
      }
    }
  }
  let adding = $state(null);
  let saving = $state(false);

  async function addIssue(e) {
    e.preventDefault();
    saving = true;
    error = '';
    try {
      const { id, assignee, ...rest } = adding;
      const body = { ...rest, assignAll: assignee === ALL, assigneeId: assignee && assignee !== ALL ? Number(assignee) : null };
      if (id) await api(`/api/issues/${id}/edit`, { method: 'PUT', body });
      else await api('/api/issues', { method: 'POST', body });
      if (!adding.id) show = 'open';
      adding = null;
      await load();
    } catch (err) {
      error = err.message;
    } finally {
      saving = false;
    }
  }

  async function setResolved(it, resolved) {
    busy = it.id;
    error = '';
    try {
      await api(`/api/issues/${it.id}`, { method: 'PUT', body: { resolved } });
      await load();
    } catch (err) {
      error = err.message;
    } finally {
      busy = 0;
    }
  }
</script>

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm đối tượng, nội dung…" aria-label="Tìm mục" bind:value={query} />
  <MultiSelect
    options={kinds.map((k) => ({ value: k, label: k }))}
    value={kind}
    allLabel="Mọi loại"
    noun="loại"
    ariaLabel="Loại"
    onchange={(v) => (kind = v)}
  />
  <select bind:value={show} aria-label="Trạng thái">
    <option value="open">Chưa xử lý ({openCount})</option>
    <option value="done">Đã xử lý ({items.length - openCount})</option>
    <option value="all">Tất cả ({items.length})</option>
  </select>
  <span class="count">{shown.length} mục</span>
  {#if canEdit && !adding}
    <button class="primary" onclick={() => startAdd()}>+ Thêm mục</button>
  {/if}
</div>

{#if adding}
  <form class="add" onsubmit={addIssue}>
    <strong class="wide">{adding.id ? `Sửa mục: ${adding.target}` : 'Thêm mục cần chuẩn hóa'}</strong>
    <label>Loại <input list="issue-kinds" bind:value={adding.kind} placeholder="Server, Subnet, Dây…" required /></label>
    <datalist id="issue-kinds">{#each kinds as k (k)}<option value={k}></option>{/each}</datalist>
    <label>Đối tượng <input bind:value={adding.target} placeholder="Serial, CIDR, tên switch…" required /></label>
    <label class="wide">Nội dung <input bind:value={adding.detail} placeholder="Sai / thiếu gì" required /></label>
    <label>Cần làm <input bind:value={adding.todo} placeholder="Không bắt buộc" /></label>
    <label title="Người được giao thấy popup danh sách việc khi vào Tổng quan">
      Giao cho
      <select bind:value={adding.assignee}>
        <option value="">(Chưa giao)</option>
        <option value={ALL}>(Mọi người)</option>
        {#each users as u (u.id)}<option value={String(u.id)}>{u.username}</option>{/each}
      </select>
    </label>
    <div class="buttons">
      <button type="submit" class="primary" disabled={saving}>{saving ? 'Đang lưu…' : 'Lưu'}</button>
      <button type="button" onclick={() => (adding = null)} disabled={saving}>Hủy</button>
    </div>
  </form>
{/if}

{#if error}<div class="error-box" role="alert">{error}</div>{/if}

<div class="table-wrap">
  <table>
    <thead>
      <tr>
        <th>Loại</th>
        <th>Đối tượng</th>
        <th>Nội dung</th>
        <th>Cần làm</th>
        <th>Giao cho</th>
        <th>Trạng thái</th>
        {#if canEdit}<th></th>{/if}
      </tr>
    </thead>
    <tbody>
      {#if loading}
        <tr><td colspan="7" class="empty">Đang tải…</td></tr>
      {:else if shown.length === 0}
        <tr><td colspan="7" class="empty">{show === 'open' ? 'Không còn mục nào cần xử lý 🎉' : 'Không có mục nào khớp'}</td></tr>
      {:else}
        {#each shown as it (it.id)}
          <tr class:done={it.resolvedAt}>
            <td><span class="badge" class:warn={!it.resolvedAt}>{it.kind}</span></td>
            <td class="mono wrap">{it.target}</td>
            <td class="wrap">{it.detail}</td>
            <td class="wrap">{it.todo ?? ''}</td>
            <td>{assigneeLabel(it)}</td>
            <td>
              {#if it.resolvedAt}
                <span class="ok">Đã xử lý</span>
                <div class="muted small">{it.resolvedBy} · {formatTime(it.resolvedAt)}</div>
              {:else}<span class="muted">Chưa</span>{/if}
            </td>
            {#if canEdit}
              <td class="actions">
                <button disabled={busy === it.id || adding != null} onclick={() => startAdd(it)}>Sửa</button>
                {#if it.resolvedAt}
                  <button disabled={busy === it.id} onclick={() => setResolved(it, false)}>Mở lại</button>
                {:else}
                  <button disabled={busy === it.id} onclick={() => setResolved(it, true)}>Đã xử lý</button>
                {/if}
              </td>
            {/if}
          </tr>
        {/each}
      {/if}
    </tbody>
  </table>
</div>
<p class="muted small hint">
  Các mục này được ghi lại lúc chuyển từ file Excel cũ (dữ liệu chưa chuẩn, giá trị tạm) hoặc thêm tay bằng nút "+ Thêm mục".
  Sửa dữ liệu ở màn hình tương ứng rồi đánh dấu đã xử lý.
</p>

<style>
  tr.done td {
    color: var(--text-muted);
  }

  .ok {
    color: var(--ok);
  }

  .small {
    font-size: 12px;
  }

  .hint {
    margin-top: 10px;
  }

  .actions {
    text-align: right;
    white-space: nowrap;
  }

  .actions button + button {
    margin-left: 6px;
  }

  .add {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px 12px;
    margin-bottom: 12px;
    padding: 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .add label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    color: var(--text-muted);
    font-size: 13px;
  }

  .add .wide,
  .add .buttons {
    grid-column: 1 / -1;
  }

  .add .buttons {
    display: flex;
    gap: 8px;
  }
</style>
