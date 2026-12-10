<script>
  import { onMount } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from '../lib/api.js';
  import { formatChange, formatTime } from '../lib/text.js';
  import MultiSelect from '../lib/MultiSelect.svelte';

  /** `isAdmin`: Quản trị được tick chọn và xóa lịch sử (server kiểm lại quyền). */
  let { isAdmin = false } = $props();

  // Khớp domain.ObjectTypeLabels.
  const TYPES = [
    ['server', 'Server'],
    ['switch', 'Switch'],
    ['range', 'Subnet'],
    ['zone', 'Zone'],
    ['vlan', 'VLAN'],
    ['site', 'Site'],
    ['building', 'Building'],
    ['room', 'DC/Hall'],
    ['rack', 'Rack'],
    ['cluster', 'Cụm switch'],
    ['server_model', 'Model server'],
    ['switch_model', 'Model switch'],
    ['user', 'Người dùng'],
    ['backup', 'Backup'],
    ['import', 'Import Excel'],
    ['issue', 'Cần chuẩn hóa'],
    ['settings', 'Cài đặt'],
    ['history', 'Lịch sử'],
  ];
  const TYPE_LABEL = Object.fromEntries(TYPES);

  let items = $state([]);
  let actors = $state([]);
  let next = $state(0);
  let loading = $state(true);
  let more = $state(false);
  let error = $state('');

  let type = $state([]); // loại đối tượng đang chọn, rỗng = mọi đối tượng
  let actor = $state([]); // người làm đang chọn, rỗng = mọi người
  let from = $state('');
  let to = $state('');
  let query = $state('');

  function params(before) {
    const p = new URLSearchParams();
    for (const t of type) p.append('type', t);
    for (const a of actor) p.append('actor', a);
    if (from) p.set('from', from);
    if (to) p.set('to', to);
    if (from || to) p.set('tz', String(-new Date().getTimezoneOffset()));
    if (query.trim()) p.set('q', query.trim());
    if (before) p.set('before', String(before));
    p.set('limit', '100');
    return p.toString();
  }

  // Mỗi lần tải mang số thứ tự; phản hồi của lần tải cũ (bộ lọc đã đổi) bị bỏ qua.
  let loadSeq = 0;

  async function load() {
    const seq = ++loadSeq;
    loading = true;
    selected.clear();
    try {
      const page = await api(`/api/history?${params(0)}`);
      if (seq !== loadSeq) return;
      items = page.items;
      actors = page.actors;
      next = page.nextBeforeId;
      error = '';
    } catch (err) {
      if (seq === loadSeq) error = err.message;
    } finally {
      if (seq === loadSeq) loading = false;
    }
  }

  async function loadMore() {
    const seq = loadSeq;
    more = true;
    try {
      const page = await api(`/api/history?${params(next)}`);
      if (seq !== loadSeq) return;
      items = [...items, ...page.items];
      next = page.nextBeforeId;
    } catch (err) {
      error = err.message;
    } finally {
      more = false;
    }
  }

  onMount(load);

  // Gõ tìm kiếm: đợi ngừng gõ rồi mới tải.
  let timer;
  function onQuery() {
    clearTimeout(timer);
    timer = setTimeout(load, 350);
  }

  function reset() {
    type = [];
    actor = [];
    from = to = query = '';
    load();
  }

  const filtered = $derived(Boolean(type.length || actor.length || from || to || query.trim()));

  // ---------- Xóa lịch sử (Quản trị) ----------
  const selected = new SvelteSet();
  let deleting = $state(false);
  let notice = $state('');
  const allSelected = $derived(items.length > 0 && items.every((h) => selected.has(h.id)));

  function toggleAll(on) {
    for (const h of items) {
      if (on) selected.add(h.id);
      else selected.delete(h.id);
    }
  }

  function toggle(id, on) {
    if (on) selected.add(id);
    else selected.delete(id);
  }

  async function remove(body, question) {
    if (!confirm(question)) return;
    deleting = true;
    notice = '';
    try {
      const res = await api(`/api/history/delete?${params(0)}`, { method: 'POST', body });
      notice = `Đã xóa ${res.deleted} dòng lịch sử (đã ghi lại một dòng "Xóa lịch sử").`;
      await load();
    } catch (err) {
      error = err.message;
    } finally {
      deleting = false;
    }
  }

  function deleteSelected() {
    const ids = [...selected];
    remove({ ids }, `Xóa ${ids.length} dòng lịch sử đã chọn? Không khôi phục được (trừ khi restore backup).`);
  }

  function clearAll() {
    remove(
      { all: true },
      filtered
        ? 'Xóa TẤT CẢ dòng lịch sử khớp bộ lọc đang chọn (kể cả các dòng chưa tải)? Không khôi phục được (trừ khi restore backup).'
        : 'Xóa TOÀN BỘ lịch sử? Không khôi phục được (trừ khi restore backup).',
    );
  }
</script>

<div class="toolbar">
  <input
    class="search"
    type="search"
    placeholder="Tìm trong thao tác, giá trị, serial, CIDR…"
    aria-label="Tìm trong lịch sử"
    bind:value={query}
    oninput={onQuery}
  />
  <MultiSelect
    options={TYPES.map(([v, l]) => ({ value: v, label: l }))}
    value={type}
    allLabel="Mọi đối tượng"
    noun="loại đối tượng"
    ariaLabel="Loại đối tượng"
    onchange={(v) => ((type = v), load())}
  />
  <MultiSelect
    options={actors.map((a) => ({ value: a, label: a }))}
    value={actor}
    allLabel="Mọi người"
    noun="người"
    ariaLabel="Người thao tác"
    onchange={(v) => ((actor = v), load())}
  />
  <label class="date">Từ <input type="date" bind:value={from} onchange={load} /></label>
  <label class="date">đến <input type="date" bind:value={to} onchange={load} /></label>
  {#if filtered}<button onclick={reset}>Bỏ lọc</button>{/if}
  <span class="count">{items.length}{next ? '+' : ''} dòng</span>
  {#if isAdmin}
    <span class="admin-actions">
      <button class="danger" disabled={deleting || selected.size === 0} onclick={deleteSelected}>
        Xóa đã chọn ({selected.size})
      </button>
      <button class="danger" disabled={deleting || items.length === 0} onclick={clearAll}>
        {filtered ? 'Xóa tất cả (theo bộ lọc)' : 'Xóa tất cả'}
      </button>
    </span>
  {/if}
</div>

{#if notice}<div class="ok-box" role="status">{notice}</div>{/if}
{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          {#if isAdmin}
            <th class="pick">
              <input
                type="checkbox"
                aria-label="Chọn tất cả dòng đang hiện"
                title="Chọn tất cả dòng đang hiện"
                checked={allSelected}
                disabled={items.length === 0}
                onchange={(e) => toggleAll(e.currentTarget.checked)}
              />
            </th>
          {/if}
          <th>Thời gian</th>
          <th>Người làm</th>
          <th>Đối tượng</th>
          <th>Thao tác</th>
          <th>Trước</th>
          <th>Sau</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan={isAdmin ? 7 : 6} class="empty">Đang tải…</td></tr>
        {:else if items.length === 0}
          <tr><td colspan={isAdmin ? 7 : 6} class="empty">Không có thao tác nào khớp bộ lọc</td></tr>
        {:else}
          {#each items as h (h.id)}
            <tr class:picked={selected.has(h.id)}>
              {#if isAdmin}
                <td class="pick">
                  <input
                    type="checkbox"
                    aria-label="Chọn dòng"
                    checked={selected.has(h.id)}
                    onchange={(e) => toggle(h.id, e.currentTarget.checked)}
                  />
                </td>
              {/if}
              <td class="time">{formatTime(h.at)}</td>
              <td>{h.actor}</td>
              <td>
                <span class="badge">{TYPE_LABEL[h.objectType] ?? h.objectType}</span>
                {#if h.objectType === 'server' && h.objectId && h.objectLabel}
                  <a class="mono" href="#/server/{h.objectId}">{h.objectLabel}</a>
                {:else if h.objectLabel}
                  <span class="mono">{h.objectLabel}</span>
                {:else if h.objectId}
                  <span class="muted" title="Đối tượng đã bị xóa">#{h.objectId}</span>
                {/if}
              </td>
              <td><strong>{h.action}</strong></td>
              <td class="wrap muted">{formatChange(h.old)}</td>
              <td class="wrap">{formatChange(h.new)}</td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
    {#if next && !loading}
      <div class="more">
        <button onclick={loadMore} disabled={more}>{more ? 'Đang tải…' : 'Tải thêm 100 dòng'}</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .date {
    display: inline-flex;
    gap: 6px;
    align-items: center;
    color: var(--text-muted);
  }

  .time {
    font-variant-numeric: tabular-nums;
  }

  .ok-box {
    background: var(--accent-soft);
    border-radius: var(--radius);
    padding: 10px 12px;
    margin-bottom: 12px;
  }

  button.danger:not(:disabled) {
    color: var(--danger);
    border-color: var(--danger);
  }

  .admin-actions {
    display: inline-flex;
    gap: 6px;
    margin-left: auto;
  }

  th.pick,
  td.pick {
    width: 28px;
    text-align: center;
  }

  tr.picked td {
    background: var(--accent-soft, rgba(0, 120, 255, 0.08));
  }

  td.wrap {
    max-width: 420px;
    font-size: 13px;
  }

  a {
    color: var(--accent);
    text-decoration: none;
  }

  a:hover {
    text-decoration: underline;
  }

  .more {
    padding: 12px;
    text-align: center;
  }
</style>
