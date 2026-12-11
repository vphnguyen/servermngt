<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { matches, naturalCompare } from '../text.js';
  import ImpactBox from './ImpactBox.svelte';
  import ColorPicker from '../ColorPicker.svelte';
  import { colorName } from '../colors.js';

  let { isAdmin } = $props();

  let models = $state([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  let notice = $state('');

  let editing = $state(null); // { id, name, portType, ports, uHeight }
  let impact = $state(null);
  let busy = $state(false);
  let editError = $state('');

  async function load() {
    try {
      models = await api('/api/models/switches');
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const rows = $derived(
    models.filter((m) => matches(m, query, ['name', 'portType'])).sort((a, b) => naturalCompare(a.name, b.name)),
  );

  // Loại switch đã có → gợi ý khi nhập (vẫn gõ được loại mới).
  const portTypes = $derived(
    [...new Map(models.filter((m) => m.portType).map((m) => [m.portType.toLowerCase(), m.portType])).values()].sort(naturalCompare),
  );

  function edit(m) {
    editing = {
      id: m.id,
      name: m.name,
      portType: m.portType ?? '',
      color: m.color ?? '',
      portRows: m.portRows ?? 2,
      ports: m.ports,
      uHeight: m.uHeight,
    };
    impact = null;
    editError = '';
    notice = '';
  }

  function cancel() {
    editing = null;
    impact = null;
    editError = '';
  }

  const body = () => ({
    name: editing.name,
    portType: editing.portType.trim() || null,
    color: editing.color || null,
    ports: Number(editing.ports),
    portRows: Number(editing.portRows),
    uHeight: Number(editing.uHeight),
  });

  async function preview() {
    busy = true;
    editError = '';
    try {
      impact = await api(`/api/models/switches/${editing.id}/preview`, { method: 'POST', body: body() });
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  async function save() {
    busy = true;
    editError = '';
    try {
      await api(`/api/models/switches/${editing.id}`, { method: 'PUT', body: body() });
      notice = `Đã lưu model ${editing.name.trim()}`;
      cancel();
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  function onKey(e) {
    if (e.key === 'Escape') cancel();
    if (e.key === 'Enter') (editing.id === 0 ? create : preview)();
  }

  function startNew() {
    editing = { id: 0, name: '', portType: '', color: '', portRows: 2, ports: 48, memberCount: 1, uHeight: 1 };
    impact = null;
    editError = '';
    notice = '';
  }

  async function create() {
    busy = true;
    editError = '';
    try {
      await api('/api/models/switches', {
        method: 'POST',
        body: { ...body(), memberCount: Number(editing.memberCount) },
      });
      notice = `Đã thêm model ${editing.name.trim()}`;
      cancel();
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  let confirming = $state(null);
  async function remove(m) {
    busy = true;
    editError = '';
    try {
      await api(`/api/models/switches/${m.id}`, { method: 'DELETE' });
      notice = `Đã xóa model ${m.name}`;
      confirming = null;
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm model…" aria-label="Tìm model switch" bind:value={query} />
  {#if isAdmin}<button class="primary" disabled={editing != null} onclick={startNew}>+ Thêm model</button>{/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {rows.length} / {models.length} model
    {#if !isAdmin}<span class="badge" title="Chỉ role Quản trị được sửa">chỉ xem</span>{/if}
  </span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Tên model</th>
          <th>Loại</th>
          <th title="Màu switch ở Rack view">Màu</th>
          <th class="num">Port / member</th>
          <th class="num" title="Số hàng port khi vẽ mặt switch">Hàng port</th>
          <th class="num">Member</th>
          <th class="num">U / member</th>
          <th class="num">Switch</th>
          <th class="num">Port có dây</th>
          {#if isAdmin}<th></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#if editing?.id === 0}
          <tr class="editing">
            <td>
              <!-- svelte-ignore a11y_autofocus -->
              <input class="w-name" aria-label="Tên model mới" placeholder="Tên model" maxlength="100" bind:value={editing.name} onkeydown={onKey} autofocus />
            </td>
            <td>
              <input class="w-type" list="switch-port-types" aria-label="Loại switch" placeholder="Quang, Đồng…" maxlength="40" bind:value={editing.portType} onkeydown={onKey} />
            </td>
            <td><ColorPicker label="Màu switch" value={editing.color} onchange={(c) => (editing.color = c)} /></td>
            <td class="num"><input class="w-num" type="number" min="1" max="256" aria-label="Số port mỗi member" bind:value={editing.ports} onkeydown={onKey} /></td>
            <td class="num"><input class="w-num" type="number" min="1" max="8" aria-label="Số hàng port" bind:value={editing.portRows} onkeydown={onKey} /></td>
            <td class="num"><input class="w-num" type="number" min="1" max="8" aria-label="Số member" bind:value={editing.memberCount} onkeydown={onKey} /></td>
            <td class="num"><input class="w-num" type="number" min="1" max="10" aria-label="Số U mỗi member" bind:value={editing.uHeight} onkeydown={onKey} /></td>
            <td colspan="2" class="muted">Model mới</td>
            <td class="actions">
              <button class="primary" disabled={busy} onclick={create}>{busy ? 'Đang lưu…' : 'Thêm'}</button>
              <button disabled={busy} onclick={cancel}>Hủy</button>
            </td>
          </tr>
          {#if editError}<tr class="editing-info"><td colspan="10"><div class="error-box" role="alert">{editError}</div></td></tr>{/if}
        {/if}
        {#if loading}
          <tr><td colspan="10" class="empty">Đang tải…</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="10" class="empty">Không có model nào khớp</td></tr>
        {:else}
          {#each rows as m (m.id)}
            {#if editing?.id === m.id}
              <tr class="editing">
                <td>
                  <input class="w-name" aria-label="Tên model" maxlength="100" bind:value={editing.name} oninput={() => (impact = null)} onkeydown={onKey} />
                </td>
                <td>
                  <input class="w-type" list="switch-port-types" aria-label="Loại switch" placeholder="Quang, Đồng…" maxlength="40" bind:value={editing.portType} oninput={() => (impact = null)} onkeydown={onKey} />
                </td>
                <td><ColorPicker label="Màu switch" value={editing.color} onchange={(c) => ((editing.color = c), (impact = null))} /></td>
                <td class="num">
                  <input class="w-num" type="number" min="1" max="256" aria-label="Số port mỗi member" bind:value={editing.ports} oninput={() => (impact = null)} onkeydown={onKey} />
                </td>
                <td class="num">
                  <input class="w-num" type="number" min="1" max="8" aria-label="Số hàng port" bind:value={editing.portRows} oninput={() => (impact = null)} onkeydown={onKey} />
                </td>
                <td class="num" title="Số member không sửa ở đây (cần khai báo vị trí member trên rack)">{m.memberCount}</td>
                <td class="num">
                  <input class="w-num" type="number" min="1" max="10" aria-label="Số U mỗi member" bind:value={editing.uHeight} oninput={() => (impact = null)} onkeydown={onKey} />
                </td>
                <td class="num">{m.switchCount}</td>
                <td class="num">{m.portsUsed}</td>
                <td class="actions">
                  {#if impact && impact.changed && impact.blocks.length === 0}
                    <button class="primary" disabled={busy} onclick={save}>{busy ? 'Đang lưu…' : 'Xác nhận lưu'}</button>
                  {:else}
                    <button class="primary" disabled={busy} onclick={preview}>{busy ? 'Đang kiểm tra…' : 'Lưu…'}</button>
                  {/if}
                  <button disabled={busy} onclick={cancel}>Hủy</button>
                </td>
              </tr>
              {#if editError || impact}
                <tr class="editing-info">
                  <td colspan="10">
                    {#if editError}<div class="error-box" role="alert">{editError}</div>{/if}
                    {#if impact}<ImpactBox {impact} kind="switch" />{/if}
                  </td>
                </tr>
              {/if}
            {:else}
              <tr>
                <td>{m.name}</td>
                <td>{#if m.portType}<span class="badge">{m.portType}</span>{:else}<span class="muted">—</span>{/if}</td>
                <td>
                  <span class="mcolor"><i class="msw" class:none={!m.color} style:background={m.color || null}></i>{colorName(m.color)}</span>
                </td>
                <td class="num">{m.ports}</td>
                <td class="num">{m.portRows}</td>
                <td class="num">{m.memberCount}</td>
                <td class="num">{m.uHeight}U</td>
                <td class="num">{m.switchCount}</td>
                <td class="num">{m.portsUsed}</td>
                {#if isAdmin}
                  <td class="actions">
                    {#if confirming === m.id}
                      <button class="danger" disabled={busy} onclick={() => remove(m)}>{busy ? 'Đang xóa…' : 'Xác nhận xóa'}</button>
                      <button disabled={busy} onclick={() => ((confirming = null), (editError = ''))}>Hủy</button>
                    {:else}
                      <button onclick={() => edit(m)} disabled={editing != null || confirming != null}>Sửa</button>
                      <button
                        onclick={() => ((confirming = m.id), (editError = ''), (notice = ''))}
                        disabled={editing != null || confirming != null || m.switchCount > 0}
                        title={m.switchCount > 0 ? `Còn ${m.switchCount} switch dùng model này, đổi model cho chúng trước` : 'Xóa model'}
                        >Xóa</button
                      >
                    {/if}
                  </td>
                {/if}
              </tr>
              {#if confirming === m.id}
                <tr class="confirm-row">
                  <td colspan="10">
                    Xóa model <b>{m.name}</b>? Không có switch nào dùng model này.
                    {#if editError}<div class="err" role="alert">{editError}</div>{/if}
                  </td>
                </tr>
              {/if}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <datalist id="switch-port-types">
    {#each portTypes as t (t)}<option value={t}></option>{/each}
  </datalist>
  <p class="muted small hint">
    Loại switch (quang, đồng…) nhập tay hoặc chọn loại có sẵn; port của model server chọn trong các loại này, và khi cắm dây chỉ hiện switch cùng loại.
    Giảm số port bị chặn nếu port bị bỏ đang có dây; đổi số U bị chặn nếu làm chồng U trong rack. Mọi thay đổi được ghi lịch sử.
  </p>
{/if}

<style>
  td.actions {
    width: 1%;
    text-align: right;
  }

  td.actions button + button {
    margin-left: 6px;
  }

  tr.editing td,
  tr.editing-info td {
    background: var(--accent-soft);
    padding-top: 5px;
    padding-bottom: 5px;
  }

  tr.editing-info td {
    white-space: normal;
  }

  .w-name {
    width: 220px;
  }

  .w-type {
    width: 130px;
  }

  .w-num {
    width: 80px;
    text-align: right;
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

  .mcolor {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
  }

  .msw {
    display: inline-block;
    width: 12px;
    height: 12px;
    border-radius: 3px;
    border: 1px solid color-mix(in srgb, var(--text) 25%, transparent);
  }

  .msw.none {
    background: color-mix(in srgb, var(--text-muted) 22%, var(--surface));
  }
</style>
