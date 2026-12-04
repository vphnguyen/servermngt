<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { formatTime, matches } from '../text.js';

  /** Danh sách "cần chuẩn hóa" sinh ra khi chuyển từ Excel. Vận hành trở lên đánh dấu đã xử lý / mở lại. */
  let { canEdit } = $props();

  let items = $state([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  let kind = $state('');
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
      .filter((i) => !kind || i.kind === kind)
      .filter((i) => matches(i, query, ['kind', 'target', 'detail', 'todo'])),
  );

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
  <select bind:value={kind} aria-label="Loại">
    <option value="">Mọi loại</option>
    {#each kinds as k (k)}<option value={k}>{k}</option>{/each}
  </select>
  <select bind:value={show} aria-label="Trạng thái">
    <option value="open">Chưa xử lý ({openCount})</option>
    <option value="done">Đã xử lý ({items.length - openCount})</option>
    <option value="all">Tất cả ({items.length})</option>
  </select>
  <span class="count">{shown.length} mục</span>
</div>

{#if error}<div class="error-box" role="alert">{error}</div>{/if}

<div class="table-wrap">
  <table>
    <thead>
      <tr>
        <th>Loại</th>
        <th>Đối tượng</th>
        <th>Nội dung</th>
        <th>Cần làm</th>
        <th>Trạng thái</th>
        {#if canEdit}<th></th>{/if}
      </tr>
    </thead>
    <tbody>
      {#if loading}
        <tr><td colspan="6" class="empty">Đang tải…</td></tr>
      {:else if shown.length === 0}
        <tr><td colspan="6" class="empty">{show === 'open' ? 'Không còn mục nào cần xử lý 🎉' : 'Không có mục nào khớp'}</td></tr>
      {:else}
        {#each shown as it (it.id)}
          <tr class:done={it.resolvedAt}>
            <td><span class="badge" class:warn={!it.resolvedAt}>{it.kind}</span></td>
            <td class="mono wrap">{it.target}</td>
            <td class="wrap">{it.detail}</td>
            <td class="wrap">{it.todo ?? ''}</td>
            <td>
              {#if it.resolvedAt}
                <span class="ok">Đã xử lý</span>
                <div class="muted small">{it.resolvedBy} · {formatTime(it.resolvedAt)}</div>
              {:else}<span class="muted">Chưa</span>{/if}
            </td>
            {#if canEdit}
              <td class="actions">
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
  Các mục này được ghi lại lúc chuyển từ file Excel cũ (dữ liệu chưa chuẩn, giá trị tạm). Sửa dữ liệu ở màn hình tương ứng rồi đánh dấu đã xử lý.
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
  }
</style>
