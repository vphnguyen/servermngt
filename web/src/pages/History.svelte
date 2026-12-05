<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { formatChange, formatTime } from '../lib/text.js';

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
    ['settings', 'Cài đặt'],
  ];
  const TYPE_LABEL = Object.fromEntries(TYPES);

  let items = $state([]);
  let actors = $state([]);
  let next = $state(0);
  let loading = $state(true);
  let more = $state(false);
  let error = $state('');

  let type = $state('');
  let actor = $state('');
  let from = $state('');
  let to = $state('');
  let query = $state('');

  function params(before) {
    const p = new URLSearchParams();
    if (type) p.set('type', type);
    if (actor) p.set('actor', actor);
    if (from) p.set('from', from);
    if (to) p.set('to', to);
    if (from || to) p.set('tz', String(-new Date().getTimezoneOffset()));
    if (query.trim()) p.set('q', query.trim());
    if (before) p.set('before', String(before));
    p.set('limit', '100');
    return p.toString();
  }

  async function load() {
    loading = true;
    try {
      const page = await api(`/api/history?${params(0)}`);
      items = page.items;
      actors = page.actors;
      next = page.nextBeforeId;
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  async function loadMore() {
    more = true;
    try {
      const page = await api(`/api/history?${params(next)}`);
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
    type = actor = from = to = query = '';
    load();
  }

  const filtered = $derived(Boolean(type || actor || from || to || query.trim()));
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
  <select bind:value={type} onchange={load} aria-label="Loại đối tượng">
    <option value="">Mọi đối tượng</option>
    {#each TYPES as [v, l] (v)}<option value={v}>{l}</option>{/each}
  </select>
  <select bind:value={actor} onchange={load} aria-label="Người thao tác">
    <option value="">Mọi người</option>
    {#each actors as a (a)}<option value={a}>{a}</option>{/each}
  </select>
  <label class="date">Từ <input type="date" bind:value={from} onchange={load} /></label>
  <label class="date">đến <input type="date" bind:value={to} onchange={load} /></label>
  {#if filtered}<button onclick={reset}>Bỏ lọc</button>{/if}
  <span class="count">{items.length}{next ? '+' : ''} dòng</span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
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
          <tr><td colspan="6" class="empty">Đang tải…</td></tr>
        {:else if items.length === 0}
          <tr><td colspan="6" class="empty">Không có thao tác nào khớp bộ lọc</td></tr>
        {:else}
          {#each items as h (h.id)}
            <tr>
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
