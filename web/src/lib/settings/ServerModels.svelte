<script>
  import { onMount, tick } from 'svelte';
  import { api } from '../api.js';
  import { formatPower, matches, naturalCompare } from '../text.js';
  import ColorPicker from '../ColorPicker.svelte';
  import { LINK_DEFAULTS, colorName } from '../colors.js';
  import ImpactBox from './ImpactBox.svelte';
  import { portSummary, toModelRequest } from './models.js';

  let { isAdmin } = $props();

  let models = $state([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  let notice = $state('');

  let form = $state(null); // bản nháp đang sửa
  let impact = $state(null); // kết quả xem trước; có → đang chờ xác nhận
  let busy = $state(false);
  let formError = $state('');
  let editorEl = $state();

  // Loại port chỉ chọn trong các loại đã khai báo ở model switch (không nhập tay).
  let portTypes = $state([]);

  async function load() {
    try {
      const [list, switchModels] = await Promise.all([api('/api/models/servers'), api('/api/models/switches')]);
      models = list;
      const byKey = new Map();
      for (const m of switchModels) if (m.portType) byKey.set(m.portType.toLowerCase(), m.portType);
      portTypes = [...byKey.values()].sort(naturalCompare);
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const rows = $derived(
    models.filter((m) => matches(m, query, ['name', 'description'])).sort((a, b) => naturalCompare(a.name, b.name)),
  );

  async function edit(m) {
    form = {
      id: m.id,
      name: m.name,
      description: m.description ?? '',
      color: m.color ?? '',
      uHeight: m.uHeight,
      psuCount: m.psuCount ?? '',
      psuWatt: m.psuWatt ?? '',
      loadPct: m.loadFactor != null ? Math.round(m.loadFactor * 1000) / 10 : '',
      ports: m.ports.map((p) => ({ ...p, portType: p.portType ?? '', color: p.color ?? '' })),
      serverCount: m.serverCount,
    };
    impact = null;
    formError = '';
    notice = '';
    await tick();
    editorEl?.scrollIntoView({ block: 'nearest' });
  }

  async function startNew() {
    form = {
      id: 0,
      name: '',
      description: '',
      color: '',
      uHeight: 1,
      psuCount: '',
      psuWatt: '',
      loadPct: '',
      ports: [
        { id: 0, name: 'port0', kind: 'Data', speed: '25G', portType: '', color: '', cables: 0 },
        { id: 0, name: 'port1', kind: 'Data', speed: '25G', portType: '', color: '', cables: 0 },
        { id: 0, name: 'mgmt', kind: 'Mgmt', speed: '1G', portType: '', color: '', cables: 0 },
      ],
      serverCount: 0,
    };
    impact = null;
    formError = '';
    notice = '';
    await tick();
    editorEl?.scrollIntoView({ block: 'nearest' });
  }

  async function create() {
    busy = true;
    formError = '';
    try {
      await api('/api/models/servers', { method: 'POST', body: toModelRequest(form) });
      notice = `Đã thêm model ${form.name.trim()}`;
      close();
      await load();
    } catch (err) {
      formError = err.message;
    } finally {
      busy = false;
    }
  }

  let confirming = $state(null); // id model chờ xác nhận xóa
  let deleteError = $state('');
  async function remove(m) {
    busy = true;
    deleteError = '';
    try {
      await api(`/api/models/servers/${m.id}`, { method: 'DELETE' });
      notice = `Đã xóa model ${m.name}`;
      confirming = null;
      await load();
    } catch (err) {
      deleteError = err.message;
    } finally {
      busy = false;
    }
  }

  function close() {
    form = null;
    impact = null;
    formError = '';
  }

  function addPort() {
    const used = new Set(form.ports.map((p) => p.name.toLowerCase()));
    let n = 0;
    while (used.has(`port${n}`)) n++;
    const data = form.ports.filter((p) => p.kind === 'Data');
    const speed = data[data.length - 1]?.speed ?? '25G';
    const portType = data[data.length - 1]?.portType ?? '';
    const color = data[data.length - 1]?.color ?? '';
    const at = form.ports.findIndex((p) => p.kind === 'Mgmt');
    const port = { id: 0, name: `port${n}`, kind: 'Data', speed, portType, color, cables: 0 };
    if (at < 0) form.ports.push(port);
    else form.ports.splice(at, 0, port);
    impact = null;
  }

  function removePort(i) {
    form.ports.splice(i, 1);
    impact = null;
  }

  async function preview() {
    busy = true;
    formError = '';
    try {
      impact = await api(`/api/models/servers/${form.id}/preview`, { method: 'POST', body: toModelRequest(form) });
    } catch (err) {
      formError = err.message;
      impact = null;
    } finally {
      busy = false;
    }
  }

  async function save() {
    busy = true;
    formError = '';
    try {
      await api(`/api/models/servers/${form.id}`, { method: 'PUT', body: toModelRequest(form) });
      notice = `Đã lưu model ${form.name.trim()}`;
      close();
      await load();
    } catch (err) {
      formError = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm model…" aria-label="Tìm model server" bind:value={query} />
  {#if isAdmin}<button class="primary" disabled={form != null} onclick={startNew}>+ Thêm model</button>{/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {rows.length} / {models.length} model
    {#if !isAdmin}<span class="badge" title="Chỉ role Quản trị được sửa">chỉ xem</span>{/if}
  </span>
</div>

{#if form}
  <section class="editor" bind:this={editorEl} aria-label={form.id ? `Sửa model ${form.name}` : 'Thêm model server'}>
    {#if form.id}
      <h3>Sửa model <span class="mono">{form.name}</span></h3>
      <p class="muted small">
        Thay đổi áp dụng cho mọi server dùng model này ({form.serverCount} server). Hệ thống hiện tác động trước khi lưu.
      </p>
    {:else}
      <h3>Thêm model server</h3>
      <p class="muted small">Tối đa 1 port Mgmt. Để trống PSU / W / hệ số tải nếu chưa có thông số.</p>
    {/if}
    <div class="grid">
      <label>Tên<input bind:value={form.name} maxlength="100" oninput={() => (impact = null)} /></label>
      <label>Số U<input type="number" min="1" max="60" bind:value={form.uHeight} oninput={() => (impact = null)} /></label>
      <label>Số PSU<input type="number" min="0" max="16" placeholder="chưa có" bind:value={form.psuCount} oninput={() => (impact = null)} /></label>
      <label>W / PSU<input type="number" min="0" step="1" placeholder="chưa có" bind:value={form.psuWatt} oninput={() => (impact = null)} /></label>
      <label>Hệ số tải (%)<input type="number" min="0" max="100" step="0.1" placeholder="chưa có" bind:value={form.loadPct} oninput={() => (impact = null)} /></label>
      <label class="desc">Mô tả<input maxlength="500" placeholder="không bắt buộc" bind:value={form.description} oninput={() => (impact = null)} /></label>
      <div class="field">
        <span>Màu ở Rack view</span>
        <ColorPicker label="Màu server" value={form.color} onchange={(c) => ((form.color = c), (impact = null))} />
      </div>
    </div>

    <table class="ports">
      <thead>
        <tr><th>Port</th><th>Loại</th><th>Tốc độ</th><th>Loại port</th><th title="Màu dây khi rê chuột lên server ở Rack view">Màu dây</th><th class="num">Dây đang cắm</th><th></th></tr>
      </thead>
      <tbody>
        {#each form.ports as p, i (p.id || `new-${i}`)}
          <tr>
            <td><input class="w-port" aria-label="Tên port" bind:value={p.name} oninput={() => (impact = null)} /></td>
            <td>
              <select aria-label="Loại port" bind:value={p.kind} onchange={() => (impact = null)}>
                <option value="Data">Data</option>
                <option value="Mgmt">Mgmt</option>
              </select>
            </td>
            <td><input class="w-speed" aria-label="Tốc độ" placeholder="25G" bind:value={p.speed} oninput={() => (impact = null)} /></td>
            <td>
              <select aria-label="Loại port {p.name}" bind:value={p.portType} onchange={() => (impact = null)}>
                <option value="">— chưa chọn —</option>
                {#each portTypes as t (t)}<option value={t}>{t}</option>{/each}
                {#if p.portType && !portTypes.some((t) => t.toLowerCase() === p.portType.toLowerCase())}
                  <option value={p.portType}>{p.portType} (không còn ở model switch)</option>
                {/if}
              </select>
            </td>
            <td>
              <ColorPicker
                label="Màu dây {p.name}"
                value={p.color}
                defaultColor={LINK_DEFAULTS[p.kind]}
                onchange={(c) => ((p.color = c), (impact = null))}
              />
            </td>
            <td class="num">
              {#if p.id === 0}<span class="badge accent">mới</span>{:else if p.cables > 0}<span class="warn">{p.cables}</span>{:else}<span class="muted">0</span>{/if}
            </td>
            <td>
              <button
                class="icon"
                aria-label="Xóa port {p.name}"
                title={p.cables > 0 ? `Xóa port sẽ gỡ ${p.cables} dây` : 'Xóa port'}
                onclick={() => removePort(i)}>✕</button
              >
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    <button onclick={addPort}>+ Thêm port</button>
    {#if portTypes.length === 0}
      <p class="muted small">Chưa có loại port nào: khai báo loại (quang, đồng…) ở tab Model switch trước.</p>
    {/if}

    {#if formError}<div class="error-box" role="alert">{formError}</div>{/if}
    {#if impact}<ImpactBox {impact} />{/if}

    <div class="actions">
      {#if !form.id}
        <button class="primary" disabled={busy} onclick={create}>{busy ? 'Đang lưu…' : 'Thêm model'}</button>
      {:else if impact && impact.changed && impact.blocks.length === 0}
        <button class="primary" disabled={busy} onclick={save}>
          {busy ? 'Đang lưu…' : `Xác nhận lưu (${impact.servers} server)`}
        </button>
        <button disabled={busy} onclick={() => (impact = null)}>Sửa tiếp</button>
      {:else}
        <button class="primary" disabled={busy} onclick={preview}>{busy ? 'Đang kiểm tra…' : 'Xem tác động'}</button>
      {/if}
      <button disabled={busy} onclick={close}>Hủy</button>
    </div>
  </section>
{/if}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Tên model</th>
          <th>Mô tả</th>
          <th class="num">U</th>
          <th class="num">PSU</th>
          <th class="num">W/PSU</th>
          <th class="num">Hệ số tải</th>
          <th class="num">Công suất / server</th>
          <th>Port data</th>
          <th>Port MGMT</th>
          <th class="num">Server</th>
          {#if isAdmin}<th></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan="11" class="empty">Đang tải…</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="11" class="empty">Không có model nào khớp</td></tr>
        {:else}
          {#each rows as m (m.id)}
            {@const ps = portSummary(m.ports)}
            <tr class:selected={form?.id === m.id}>
              <td>
                <span class="mname">
                  <i class="msw" class:none={!m.color} style:background={m.color || null} title="Màu: {colorName(m.color)}"></i>{m.name}
                </span>
              </td>
              <td class="desc-cell" title={m.description ?? ''}>{m.description ?? ''}</td>
              <td class="num">{m.uHeight}U</td>
              <td class="num">{m.psuCount ?? '—'}</td>
              <td class="num">{m.psuWatt != null ? `${m.psuWatt} W` : '—'}</td>
              <td class="num">{m.loadFactor != null ? `${Math.round(m.loadFactor * 1000) / 10}%` : '—'}</td>
              <td class="num">
                {#if m.powerW != null}{formatPower(m.powerW)}{:else}<span class="muted" title="Thiếu số PSU / W / hệ số tải">chưa có</span>{/if}
              </td>
              <td>{ps.data || '—'}</td>
              <td>{ps.mgmt || '—'}</td>
              <td class="num" title="{m.activeCount} đang lắp / {m.serverCount} tổng">{m.activeCount}<span class="muted"> / {m.serverCount}</span></td>
              {#if isAdmin}
                <td class="actions">
                  {#if confirming === m.id}
                    <button class="danger" disabled={busy} onclick={() => remove(m)}>{busy ? 'Đang xóa…' : 'Xác nhận xóa'}</button>
                    <button disabled={busy} onclick={() => ((confirming = null), (deleteError = ''))}>Hủy</button>
                  {:else}
                    <button onclick={() => edit(m)} disabled={form != null || confirming != null}>Sửa</button>
                    <button
                      onclick={() => ((confirming = m.id), (deleteError = ''), (notice = ''))}
                      disabled={form != null || confirming != null || m.serverCount > 0}
                      title={m.serverCount > 0 ? `Còn ${m.serverCount} server dùng model này, đổi model cho chúng trước` : 'Xóa model'}
                      >Xóa</button
                    >
                  {/if}
                </td>
              {/if}
            </tr>
            {#if confirming === m.id}
              <tr class="confirm-row">
                <td colspan="11">
                  Xóa model <b>{m.name}</b>? Không có server nào dùng model này.
                  {#if deleteError}<div class="err" role="alert">{deleteError}</div>{/if}
                </td>
              </tr>
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    Công suất server = số PSU × W/PSU × hệ số tải. Model thiếu một trong ba thông số thì server không được tính công suất.
  </p>
{/if}

<style>
  tr.confirm-row td {
    background: var(--danger-soft);
    white-space: normal;
  }

  .err {
    color: var(--danger);
    margin-top: 4px;
    font-weight: 600;
  }

  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }

  td.actions button + button {
    margin-left: 6px;
  }

  .editor {
    display: flex;
    flex-direction: column;
    gap: 10px;
    align-items: flex-start;
    margin-bottom: 14px;
    padding: 14px 16px;
    background: var(--surface);
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
  }

  h3 {
    margin: 0;
    font-size: 15px;
  }

  .editor p {
    margin: 0;
  }

  .grid {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 14px;
  }

  .grid label {
    display: flex;
    flex-direction: column;
    gap: 3px;
    font-size: 12px;
    color: var(--text-muted);
  }

  .grid label:first-child input {
    width: 220px;
  }

  .grid input[type='number'] {
    width: 110px;
  }

  table.ports {
    width: auto;
  }

  table.ports td,
  table.ports th {
    padding: 4px 8px;
  }

  .w-port {
    width: 120px;
  }

  .w-speed {
    width: 80px;
  }

  button.icon {
    min-height: 28px;
    padding: 0 8px;
  }

  .actions {
    display: flex;
    gap: 8px;
  }

  td.actions {
    width: 1%;
  }

  tr.selected td {
    background: var(--accent-soft);
  }

  .small {
    font-size: 12px;
  }

  .hint {
    margin: 8px 2px 0;
  }

  .ok {
    color: var(--ok);
  }

  .warn {
    color: var(--warn);
    font-weight: 600;
  }
  .desc-cell {
    max-width: 260px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .grid label.desc input {
    width: 320px;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 3px;
    font-size: 12px;
    color: var(--text-muted);
  }

  .mname {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .msw {
    display: inline-block;
    width: 12px;
    height: 12px;
    border-radius: 3px;
    border: 1px solid color-mix(in srgb, var(--text) 25%, transparent);
  }

  .msw.none {
    background: var(--accent-soft);
  }
</style>
