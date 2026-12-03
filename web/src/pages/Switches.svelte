<script>
  import { onMount } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from '../lib/api.js';
  import { matches, naturalCompare } from '../lib/text.js';
  import { loc } from '../lib/settings.svelte.js';
  import { toSwitchBulkRequest } from '../lib/bulk.js';
  import BulkPanel from '../lib/bulk/BulkPanel.svelte';
  import SwitchDialog from '../lib/SwitchDialog.svelte';

  let { user } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');
  // Chế độ chỉnh sửa: chỉ khi bật mới hiện ô chọn từng switch để sửa một / hàng loạt.
  let editing = $state(false);
  let adding = $state(false);
  const canBulk = $derived(isAdmin && editing);

  const SEARCH_FIELDS = ['name', 'cluster', 'kind', 'model', 'location', 'locationShort'];
  const KINDS = ['LEAF', 'Optical pair', 'Management'];

  let rows = $state([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let cluster = $state('');

  const selected = new SvelteSet();
  let clusterList = $state([]);
  let models = $state([]);
  let notice = $state('');
  let bulkForm = $state(emptyBulkForm());

  function emptyBulkForm() {
    return { setCluster: false, clusterId: '', setKind: false, kind: 'LEAF', setModel: false, modelId: '' };
  }

  async function load() {
    try {
      rows = await api('/api/switches');
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    load();
    if (isAdmin) {
      api('/api/clusters').then((c) => (clusterList = c)).catch(() => {});
      api('/api/models/switches')
        .then((m) => (models = m.sort((a, b) => naturalCompare(a.name, b.name))))
        .catch(() => {});
    }
  });

  const clusters = $derived([...new Set(rows.map((r) => r.cluster).filter(Boolean))].sort(naturalCompare));

  const visible = $derived(
    rows
      .filter((r) => !cluster || r.cluster === cluster)
      .filter((r) => matches(r, query, SEARCH_FIELDS))
      .sort((a, b) => naturalCompare(a.cluster, b.cluster) || naturalCompare(a.name, b.name)),
  );

  const allVisibleSelected = $derived(visible.length > 0 && visible.every((s) => selected.has(s.id)));

  function toggleAll(on) {
    for (const s of visible) {
      if (on) selected.add(s.id);
      else selected.delete(s.id);
    }
  }

  function toggleOne(id) {
    if (selected.has(id)) selected.delete(id);
    else selected.add(id);
  }

  async function bulkDone(res) {
    notice = `Đã áp dụng cho ${res.changed} switch`;
    selected.clear();
    bulkForm = emptyBulkForm();
    await load();
  }

  function toggleEditing() {
    editing = !editing;
    if (!editing) selected.clear();
  }

  async function added(res) {
    adding = false;
    notice = `Đã thêm switch ${res.to}`;
    await load();
  }

  function usage(s) {
    const usable = s.portsTotal - s.portsUnusable;
    return usable > 0 ? s.portsUsed / usable : 0;
  }
</script>

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm tên, cụm, vị trí…" aria-label="Tìm switch" bind:value={query} />
  <select bind:value={cluster} aria-label="Lọc theo cụm">
    <option value="">Tất cả cụm</option>
    {#each clusters as c (c)}
      <option value={c}>Cụm {c}</option>
    {/each}
  </select>
  {#if isAdmin}
    <button class="primary" onclick={() => (adding = true)}>+ Thêm switch</button>
    <button class:active={editing} aria-pressed={editing} onclick={toggleEditing}>{editing ? 'Xong' : 'Chỉnh sửa'}</button>
  {/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {#if selected.size > 0}<b>{selected.size} đã chọn</b> ·{/if}
    {visible.length} / {rows.length} switch
  </span>
</div>

{#snippet bulkFields()}
  <div class="bf">
    <label class="tick"><input type="checkbox" bind:checked={bulkForm.setCluster} /> Cụm</label>
    <select disabled={!bulkForm.setCluster} bind:value={bulkForm.clusterId} aria-label="Cụm mới">
      <option value="">(không thuộc cụm)</option>
      {#each clusterList as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
    </select>
    <span class="muted small">IP của server không còn hợp lệ sẽ bị gắn cờ</span>
  </div>
  <div class="bf">
    <label class="tick"><input type="checkbox" bind:checked={bulkForm.setKind} /> Loại</label>
    <select disabled={!bulkForm.setKind} bind:value={bulkForm.kind} aria-label="Loại mới">
      {#each KINDS as k (k)}<option value={k}>{k}</option>{/each}
    </select>
  </div>
  <div class="bf">
    <label class="tick"><input type="checkbox" bind:checked={bulkForm.setModel} /> Model</label>
    <select disabled={!bulkForm.setModel} bind:value={bulkForm.modelId} aria-label="Model mới">
      <option value="">— chọn model —</option>
      {#each models as m (m.id)}
        <option value={m.id}>{m.name} ({m.ports} port × {m.memberCount} member, {m.uHeight}U)</option>
      {/each}
    </select>
    <span class="muted small">Chặn nếu khác số member, bỏ port đang có dây hoặc chồng U</span>
  </div>
{/snippet}

{#if canBulk && selected.size > 0}
  <BulkPanel
    count={selected.size}
    noun="switch"
    endpoint="/api/switches/bulk"
    buildRequest={() => toSwitchBulkRequest(selected, bulkForm)}
    onDone={bulkDone}
    onClear={() => selected.clear()}
    fields={bulkFields}
  />
{/if}

{#if adding}<SwitchDialog onClose={() => (adding = false)} onDone={added} />{/if}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          {#if canBulk}
            <th class="sel">
              <input
                type="checkbox"
                aria-label="Chọn tất cả switch đang hiện"
                checked={allVisibleSelected}
                onchange={(e) => toggleAll(e.currentTarget.checked)}
              />
            </th>
          {/if}
          <th>Tên</th>
          <th>Cụm</th>
          <th>Loại</th>
          <th>Model</th>
          <th>Vị trí</th>
          <th>Port đã cắm</th>
          <th class="num">Còn trống</th>
          <th class="num">Không dùng</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan="9" class="empty">Đang tải…</td></tr>
        {:else if visible.length === 0}
          <tr><td colspan="9" class="empty">Không có switch nào khớp bộ lọc</td></tr>
        {:else}
          {#each visible as s (s.id)}
            <tr class:picked={selected.has(s.id)}>
              {#if canBulk}
                <td class="sel">
                  <input type="checkbox" aria-label="Chọn switch {s.name}" checked={selected.has(s.id)} onchange={() => toggleOne(s.id)} />
                </td>
              {/if}
              <td>
                <a class="mono name" href="#/switch/{s.id}" title="Xem lỗ cắm">{s.name}</a>
                {#if s.nameIsTemp}<span class="badge warn" title="Tên tạm, cần cập nhật">Tên tạm</span>{/if}
              </td>
              <td>{s.cluster ?? ''}</td>
              <td>{s.kind}</td>
              <td>{s.model}</td>
              <td class="mono">
                {loc(s)}
                {#if s.memberCount > 1}<span class="badge" title="Số member">{s.memberCount} member</span>{/if}
              </td>
              <td>
                <div class="usage">
                  <div class="bar" aria-hidden="true">
                    <div class="fill" class:full={usage(s) >= 0.9} style:width="{Math.round(usage(s) * 100)}%"></div>
                  </div>
                  <span class="num">{s.portsUsed} / {s.portsTotal - s.portsUnusable}</span>
                </div>
              </td>
              <td class="num"><a href="#/switch/{s.id}" class="free">{s.portsTotal - s.portsUsed - s.portsUnusable}</a></td>
              <td class="num">{s.portsUnusable || ''}</td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{/if}

<style>
  a.name,
  a.free {
    color: var(--accent);
    text-decoration: none;
  }

  a.name:hover,
  a.free:hover {
    text-decoration: underline;
  }

  .usage {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .bar {
    width: 90px;
    height: 6px;
    border-radius: 3px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    overflow: hidden;
  }

  .fill {
    height: 100%;
    background: var(--accent);
  }

  .fill.full {
    background: var(--warn);
  }

  .num {
    font-variant-numeric: tabular-nums;
  }

  tr.picked td {
    background: var(--accent-soft);
  }

  th.sel,
  td.sel {
    width: 1%;
    padding-right: 0;
  }

  .sel input,
  .bf input[type='checkbox'] {
    min-height: auto;
    cursor: pointer;
  }

  .ok {
    color: var(--ok);
  }

  .bf {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 200px;
  }

  .bf .tick {
    font-weight: 600;
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .small {
    font-size: 12px;
  }
</style>
