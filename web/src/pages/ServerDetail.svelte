<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import AssignIpForm from '../lib/AssignIpForm.svelte';
  import ConnectForm from '../lib/ConnectForm.svelte';
  import PlaceDialog from '../lib/PlaceDialog.svelte';
  import { canOperate, formatChange, formatPower, formatTime } from '../lib/text.js';
  import { cable, loc, switchHover } from '../lib/settings.svelte.js';
  import BulkPanel from '../lib/bulk/BulkPanel.svelte';
  import VlanTag from '../lib/ranges/VlanTag.svelte';
  import ServerEditFields from '../lib/bulk/ServerEditFields.svelte';
  import { autoTick, SERVER_PAIRS, serverEditForm, toServerBulkRequest } from '../lib/bulk.js';
  import { naturalCompare } from '../lib/text.js';
  import NetDot from '../lib/NetDot.svelte';
  import { pingOf, watchPing } from '../lib/ping.svelte.js';

  let { id, user } = $props();

  let srv = $state(null);
  let loading = $state(true);
  let error = $state('');
  let actionError = $state('');
  let notice = $state('');
  let busy = $state(false);
  let connecting = $state(null); // modelPortId đang mở form cắm dây
  let assigning = $state(false);
  let placing = $state(null); // null | move | restore

  // Sửa server ngay trong trang chi tiết: ô điền sẵn, không tick, chỉ ô đổi giá trị mới được lưu.
  let editing = $state(false);
  let editForm = $state(null);
  let editInit = null;
  let models = $state([]);
  let groups = $state([]);
  let functions = $state([]);

  async function startEdit() {
    editInit = serverEditForm(srv);
    editForm = serverEditForm(srv);
    editing = true;
    notice = '';
    if (!models.length) {
      api('/api/models/servers').then((m) => (models = m.sort((a, b) => naturalCompare(a.name, b.name)))).catch(() => {});
      api('/api/servers')
        .then((all) => {
          groups = [...new Set(all.map((x) => x.group).filter(Boolean))].sort(naturalCompare);
          functions = [...new Set(all.map((x) => x.function).filter(Boolean))].sort(naturalCompare);
        })
        .catch(() => {});
    }
  }

  function edited(res) {
    editing = false;
    done(`Đã lưu server ${srv.serial}${res?.changed === 0 ? ' (không có thay đổi)' : ''}`);
  }

  function placed(imp) {
    const mode = placing;
    placing = null;
    done(mode === 'move' ? `Đã chuyển server tới ${imp.to}${imp.ipsDeleted.length ? `, xóa ${imp.ipsDeleted.length} IP` : ''}${imp.cablesRemoved.length ? `, gỡ ${imp.cablesRemoved.length} dây` : ''}` : `Đã khôi phục server về ${imp.to}`);
  }

  const canEdit = $derived(canOperate(user) && srv && !srv.retired);

  async function load() {
    try {
      srv = await api(`/api/servers/${id}`);
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  onMount(load);
  onMount(() => watchPing());

  const pingResult = $derived(pingOf(id));

  // Ghi chú: ô bên phải phần thông tin, điền sẵn, sửa trực tiếp (Vận hành trở lên), lưu bằng nút "Cập nhật ghi chú".
  // Chỉ điền lại khi ghi chú trên server đổi, để không xóa chữ đang gõ khi trang tải lại vì thao tác khác.
  const serverNote = $derived(srv?.note ?? '');
  let noteDraft = $state('');
  $effect(() => {
    noteDraft = serverNote;
  });

  function saveNote() {
    run(
      () => api('/api/servers/bulk', { method: 'POST', body: { ids: [srv.id], setNote: true, note: noteDraft.trim(), noteAppend: false } }),
      'Đã cập nhật ghi chú',
    );
  }

  function done(msg) {
    connecting = null;
    assigning = false;
    actionError = '';
    notice = msg;
    load();
  }

  async function run(fn, msg) {
    actionError = '';
    notice = '';
    busy = true;
    try {
      await fn();
      notice = msg;
      await load();
    } catch (err) {
      actionError = err.message;
    } finally {
      busy = false;
    }
  }

  // Đổi serial (Vận hành) / xóa hẳn server (Quản trị): khung ngay dưới tiêu đề, xác nhận trong trang.
  let headPanel = $state(null); // null | serial | delete
  let serialDraft = $state('');
  const isAdmin = $derived(user?.role === 'Quản trị');

  function openSerial() {
    serialDraft = srv.serial;
    headPanel = headPanel === 'serial' ? null : 'serial';
  }

  async function saveSerial() {
    const next = serialDraft.trim();
    await run(() => api(`/api/servers/${srv.id}/serial`, { method: 'PUT', body: { serial: next } }), `Đã đổi serial thành ${next}`);
    if (!actionError) headPanel = null;
  }

  async function deleteServer() {
    actionError = '';
    busy = true;
    try {
      await api(`/api/servers/${srv.id}`, { method: 'DELETE' });
      location.hash = '#/server';
    } catch (err) {
      actionError = err.message;
    } finally {
      busy = false;
    }
  }

  function disconnect(p) {
    const ok = confirm(
      `Rút dây ${cable(srv, p)}?\n\n` +
        'IP của server được giữ lại. Nếu server không còn cắm vào cụm của range, IP sẽ bị gắn cờ cảnh báo.',
    );
    if (!ok) return;
    run(() => api(`/api/servers/${id}/connections/${p.modelPortId}`, { method: 'DELETE' }), `Đã rút dây ${p.name}`);
  }

  // Đánh dấu dây lỗi: ghi chú + giao việc (mục cần chuẩn hóa tự tạo). Bỏ đánh dấu → mục đó đã xử lý.
  const ALL = 'all';
  let faulting = $state(null); // modelPortId đang mở form đánh dấu lỗi
  let faultNote = $state('');
  let faultAssignee = $state(''); // '' chưa giao | ALL mọi người | id
  let users = $state([]);

  function openFault(p) {
    faulting = p.modelPortId;
    faultNote = '';
    faultAssignee = '';
    connecting = null;
    if (!users.length) api('/api/users/names').then((u) => (users = u)).catch(() => {});
  }

  async function saveFault(p) {
    const body = { faulty: true, note: faultNote, assignAll: faultAssignee === ALL, assigneeId: faultAssignee && faultAssignee !== ALL ? Number(faultAssignee) : null };
    await run(() => api(`/api/servers/${id}/connections/${p.modelPortId}/fault`, { method: 'PUT', body }),
      `Đã đánh dấu dây ${p.name} lỗi, đã tạo việc cần chuẩn hóa`);
    if (!actionError) faulting = null;
  }

  function clearFault(p) {
    if (!confirm(`Bỏ đánh dấu lỗi dây ${p.name}? Việc cần chuẩn hóa của dây này sẽ được đánh dấu đã xử lý.`)) return;
    run(() => api(`/api/servers/${id}/connections/${p.modelPortId}/fault`, { method: 'PUT', body: { faulty: false } }), `Đã bỏ đánh dấu lỗi dây ${p.name}`);
  }

  function release(ip) {
    if (!confirm(`Gỡ IP ${ip.address} khỏi server?`)) return;
    run(() => api(`/api/servers/${id}/ips/${ip.id}`, { method: 'DELETE' }), `Đã gỡ IP ${ip.address}`);
  }

  // Link sang tab Subnet / Switch, ô tìm điền "giá trị" trong ngoặc kép = khớp chính xác.
  const exactQ = (v) => encodeURIComponent(`"${v}"`);
  const rangeHref = (ip) => `#/range?tab=${ip.kind === 'Mgmt' ? 'Mgmt' : 'Data'}&q=${exactQ(ip.cidr)}`;
  const switchHref = (p) => `#/switch?q=${exactQ(p.switch)}`;

  // Menu ⋯ ở đầu trang: Chuyển / Khôi phục, Đổi serial, Xóa (thao tác ít dùng, tránh bấm nhầm Xóa).
  let menuOpen = $state(false);
  let menuRoot;
  function menuAct(fn) {
    menuOpen = false;
    fn();
  }
  function onWindowClick(e) {
    if (menuOpen && menuRoot && !menuRoot.contains(e.target)) menuOpen = false;
  }
  function onWindowKey(e) {
    if (e.key === 'Escape') menuOpen = false;
  }

  // Lịch sử: mặc định 5 dòng gần nhất.
  const HISTORY_SHOWN = 5;
  let historyAll = $state(false);
  const history = $derived(srv ? (historyAll ? srv.history : srv.history.slice(0, HISTORY_SHOWN)) : []);
</script>

<svelte:window onclick={onWindowClick} onkeydown={onWindowKey} />

<a class="back" href="#/server">← Danh sách server</a>

{#if loading}
  <div class="muted">Đang tải…</div>
{:else if error}
  <div class="error-box" role="alert">{error}</div>
{:else if srv}
  <div class="head">
    <h1>
      <span class="mono">{srv.serial}</span>
      {#if srv.serialIsTemp}<span class="badge warn" title="Serial tạm, cần cập nhật serial thật">Serial tạm</span>{/if}
      {#if srv.retired}<span class="badge danger">Thu hồi</span>{/if}
    </h1>
    {#if canOperate(user)}
      <div class="head-actions">
        {#if !srv.retired}<button class="primary" aria-pressed={editing} onclick={() => (editing ? (editing = false) : startEdit())}>{editing ? 'Đóng sửa' : 'Sửa'}</button>{/if}
        {#if srv.retired}<button class="primary" onclick={() => (placing = 'restore')}>Khôi phục…</button>{/if}
        <!-- Thao tác ít dùng gom vào menu ⋯; Xóa ở cuối, chữ đỏ. -->
        <div class="menu" bind:this={menuRoot}>
          <button aria-haspopup="true" aria-expanded={menuOpen} aria-label="Thao tác khác" title="Thao tác khác" onclick={() => (menuOpen = !menuOpen)}>⋯</button>
          {#if menuOpen}
            <div class="menu-panel" role="menu">
              {#if !srv.retired}
                <button role="menuitem" onclick={() => menuAct(() => (placing = 'move'))}>
                  <b>Chuyển server…</b><span class="muted">sang vị trí khác: xóa toàn bộ IP, gỡ mọi dây</span>
                </button>
              {/if}
              <button role="menuitem" onclick={() => menuAct(openSerial)}>
                <b>Đổi serial…</b><span class="muted">thay serial tạm bằng serial thật</span>
              </button>
              {#if isAdmin}
                <hr />
                <button role="menuitem" class="danger-item" onclick={() => menuAct(() => (headPanel = 'delete'))}>
                  <b>Xóa server…</b><span class="muted">chỉ cho server khai báo nhầm; không dùng nữa thì Thu hồi</span>
                </button>
              {/if}
            </div>
          {/if}
        </div>
      </div>
    {/if}
  </div>

  {#if headPanel === 'serial'}
    <div class="head-panel">
      <label>
        Serial mới
        <input bind:value={serialDraft} maxlength="100" placeholder="Chưa có serial thật: TMP-…" />
      </label>
      <button class="primary" disabled={busy || !serialDraft.trim() || serialDraft.trim() === srv.serial} onclick={saveSerial}>Lưu serial</button>
      <button disabled={busy} onclick={() => (headPanel = null)}>Hủy</button>
    </div>
  {:else if headPanel === 'delete'}
    <div class="head-panel danger-panel">
      <div>
        Xóa hẳn server <b class="mono">{srv.serial}</b>: xóa {srv.ipCount} IP, gỡ {srv.portsConnected} dây, giải phóng U.
        Không khôi phục được (lịch sử vẫn ghi lại danh sách IP và dây).
        {#if !srv.retired}<br />Server không còn dùng nhưng có thể dùng lại thì chọn <b>Sửa → Trạng thái: Thu hồi</b> thay vì xóa.{/if}
      </div>
      <button class="danger" disabled={busy} onclick={deleteServer}>Xác nhận xóa</button>
      <button disabled={busy} onclick={() => (headPanel = null)}>Hủy</button>
    </div>
  {/if}

  {#snippet editFields()}
    <ServerEditFields bind:form={editForm} single {groups} {functions} {models} />
  {/snippet}

  {#if editing && editForm}
    <BulkPanel
      count={1}
      noun="server"
      endpoint="/api/servers/bulk"
      single
      title={srv.serial}
      clearLabel="Đóng"
      buildRequest={() => toServerBulkRequest([srv.id], autoTick(editForm, editInit, SERVER_PAIRS))}
      onDone={edited}
      onClear={() => (editing = false)}
      fields={editFields}
    />
  {/if}

  {#if placing}
    <PlaceDialog mode={placing} server={srv} onClose={() => (placing = null)} onDone={placed} />
  {/if}

  <div class="overview">
    <!-- Tổng quan: mỗi dòng một nhãn → giá trị (ghi chú chỉ ở khung bên phải, không lặp lại). -->
    <dl class="summary card">
      <dt>Trạng thái</dt>
      <dd>
        {#if srv.retired}<span class="status off">Thu hồi</span>{:else}<span class="status on">Đang chạy</span>{/if}
        <NetDot result={pingResult} hasDataIp={srv.ips.some((x) => x.kind !== 'Mgmt')} withText />
      </dd>
      <dt>Vị trí</dt>
      <dd class="mono big">{loc(srv) || '—'}</dd>
      <dt>Model</dt>
      <dd>
        <b>{srv.model}</b> · {srv.uHeight}U ·
        {srv.powerW != null ? formatPower(srv.powerW) : 'chưa có thông số công suất'}
      </dd>
      <dt>Function · Nhóm</dt>
      <dd>{srv.function ?? '—'} · {srv.group ?? '—'}</dd>
    </dl>
    <div class="note-box">
      <div class="note-head">
        <label for="srv-note">Ghi chú</label>
        {#if canEdit}
          <button class="primary" disabled={busy || noteDraft.trim() === (srv.note ?? '')} onclick={saveNote}>Cập nhật ghi chú</button>
          {#if noteDraft !== (srv.note ?? '')}<button disabled={busy} onclick={() => (noteDraft = srv.note ?? '')}>Hoàn tác</button>{/if}
        {/if}
      </div>
      <textarea
        id="srv-note"
        bind:value={noteDraft}
        readonly={!canEdit}
        placeholder={canEdit ? 'Nhập ghi chú rồi bấm "Cập nhật ghi chú"' : 'Chưa có ghi chú'}
        maxlength="2000"
      ></textarea>
    </div>
  </div>

  {#if notice}<div class="notice" role="status">{notice}</div>{/if}
  {#if actionError}<div class="error-box" role="alert">{actionError}</div>{/if}

  <section class="card">
    <h2>
      Địa chỉ IP <span class="muted">{srv.ipCount} IP</span>
      {#if canEdit && !assigning}
        <button class="primary right" onclick={() => (assigning = true)} disabled={busy}>Gán IP</button>
      {/if}
    </h2>
    {#if assigning}
      <AssignIpForm serverId={id} onDone={done} onCancel={() => (assigning = false)} />
    {/if}
    {#if srv.ips.length === 0}
      <div class="empty-small muted">Chưa có IP</div>
    {:else}
      <table>
        <thead>
          <tr>
            <th>Địa chỉ</th>
            <th>Loại</th>
            <th>Range</th>
            <th>VLAN</th>
            <th>Cụm</th>
            <th>Cảnh báo</th>
            {#if canEdit}<th></th>{/if}
          </tr>
        </thead>
        <tbody>
          {#each srv.ips as ip (ip.id)}
            <tr>
              <td class="mono"><strong>{ip.address}</strong></td>
              <td>{ip.kind === 'Mgmt' ? 'MGMT' : 'Data'}</td>
              <td class="mono"><a href={rangeHref(ip)} title="Mở range {ip.cidr} ở tab {ip.kind === 'Mgmt' ? 'Subnet MGMT' : 'Subnet Data'}">{ip.cidr}</a></td>
              <td>{#if ip.vlan}<VlanTag r={{ vlan: ip.vlan }} />{/if}</td>
              <td>{ip.cluster}</td>
              <td>{#if ip.warning}<span class="badge warn">⚠ {ip.warning}</span>{/if}</td>
              {#if canEdit}
                <td class="act"><button onclick={() => release(ip)} disabled={busy}>Gỡ</button></td>
              {/if}
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>

  <section class="card">
    <h2>
      Đấu nối <span class="muted">{srv.portsConnected}/{srv.portsTotal} port đã cắm</span>
      {#if srv.cablesFaulty}<span class="badge danger">{srv.cablesFaulty} dây lỗi</span>{/if}
    </h2>
    <table>
      <thead>
        <tr>
          <th>Port server</th>
          <th>Dây</th>
          <th>Switch</th>
          <th>Cụm</th>
          <th>Loại</th>
          <th>Tốc độ</th>
          {#if canEdit}<th></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#each srv.ports as p (p.modelPortId)}
          <tr class:faulty={p.faulty}>
            <td class="mono"><strong>{p.name}</strong></td>
            {#if p.switchPort}
              <td class="mono">
                {cable(srv, p)}
                {#if p.faulty}
                  <span class="badge danger" title="Đánh dấu bởi {p.faultBy} lúc {formatTime(p.faultAt)}">Dây lỗi</span>
                  {#if p.faultNote}<div class="small fault-note">{p.faultNote}</div>{/if}
                {/if}
              </td>
              <td class="mono"><a href={switchHref(p)} title={`${switchHover(p)}
Bấm để mở ở tab Switch`}>{p.switch}</a></td>
              <td>{p.cluster}</td>
            {:else}
              <td colspan="3" class="muted">Chưa cắm dây</td>
            {/if}
            <td>{p.kind}</td>
            <td>{p.speed}</td>
            {#if canEdit}
              <td class="act">
                {#if p.switchPort}
                  {#if p.faulty}
                    <button onclick={() => clearFault(p)} disabled={busy}>Bỏ lỗi</button>
                  {:else if faulting !== p.modelPortId}
                    <button onclick={() => openFault(p)} disabled={busy}>Đánh dấu lỗi</button>
                  {/if}
                  <button onclick={() => disconnect(p)} disabled={busy}>Rút dây</button>
                {:else if connecting !== p.modelPortId}
                  <button onclick={() => (connecting = p.modelPortId)} disabled={busy}>Cắm dây</button>
                {/if}
              </td>
            {/if}
          </tr>
          {#if faulting === p.modelPortId}
            <tr class="form-row">
              <td colspan="7">
                <form class="fault-form" onsubmit={(e) => { e.preventDefault(); saveFault(p); }}>
                  <strong>Đánh dấu dây {cable(srv, p)} là lỗi</strong>
                  <label>Ghi chú <input bind:value={faultNote} maxlength="1000" placeholder="Ví dụ: đèn link chập chờn, đầu quang bẩn…" /></label>
                  <label>
                    Giao việc cho
                    <select bind:value={faultAssignee}>
                      <option value="">(Chưa giao)</option>
                      <option value={ALL}>(Mọi người)</option>
                      {#each users as u (u.id)}<option value={String(u.id)}>{u.username}</option>{/each}
                    </select>
                  </label>
                  <div class="fault-actions">
                    <button type="submit" class="primary" disabled={busy}>Đánh dấu lỗi</button>
                    <button type="button" onclick={() => (faulting = null)} disabled={busy}>Hủy</button>
                  </div>
                  <span class="muted small">Tự tạo một mục ở Settings → Cần chuẩn hóa (loại "Dây lỗi"); bỏ đánh dấu thì mục đó được đánh dấu đã xử lý.</span>
                </form>
              </td>
            </tr>
          {/if}
          {#if connecting === p.modelPortId}
            <tr class="form-row">
              <td colspan="7">
                <ConnectForm serverId={id} buildingId={srv.buildingId} port={p} onDone={done} onCancel={() => (connecting = null)} />
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </section>

  <section class="card">
    <h2>
      Lịch sử thay đổi <span class="muted">{srv.history.length} thao tác</span>
      {#if srv.history.length > HISTORY_SHOWN}
        <button class="right" onclick={() => (historyAll = !historyAll)}>{historyAll ? `Chỉ ${HISTORY_SHOWN} gần nhất` : `Xem tất cả (${srv.history.length})`}</button>
      {/if}
    </h2>
    {#if srv.history.length === 0}
      <div class="empty-small muted">Chưa có thay đổi nào</div>
    {:else}
      <table>
        <thead>
          <tr>
            <th>Thời gian</th>
            <th>Người làm</th>
            <th>Thao tác</th>
            <th>Trước</th>
            <th>Sau</th>
          </tr>
        </thead>
        <tbody>
          {#each history as h (h.id)}
            <tr>
              <td>{formatTime(h.at)}</td>
              <td>{h.actor}</td>
              <td><strong>{h.action}</strong></td>
              <td class="wrap muted">{formatChange(h.old)}</td>
              <td class="wrap">{formatChange(h.new)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>
{/if}

<style>
  .head {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .head-actions {
    margin-left: auto;
    display: flex;
    gap: 8px;
  }

  .head-panel {
    display: flex;
    align-items: flex-end;
    flex-wrap: wrap;
    gap: 8px;
    margin: 8px 0 12px;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface-2);
  }

  .head-panel label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--text-muted);
  }

  .head-panel > div {
    flex: 1 1 300px;
  }

  .danger-panel {
    border-color: var(--danger);
    background: var(--danger-soft);
  }

  button.danger {
    color: var(--danger);
    border-color: var(--danger);
  }

  .back {
    display: inline-block;
    margin-bottom: 10px;
    color: var(--accent);
    text-decoration: none;
  }

  .back:hover {
    text-decoration: underline;
  }

  .head h1 {
    margin: 0;
    font-size: 20px;
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .overview {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
    gap: 16px 24px;
    margin: 16px 0;
    align-items: stretch;
  }

  /* Tổng quan: nhãn │ giá trị, chữ đủ lớn để đọc nhanh */
  .summary {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 10px 20px;
    align-content: start;
    margin: 0;
    padding: 14px 16px;
  }

  .summary dt {
    font-size: 13px;
    padding-top: 2px;
  }

  .summary dd {
    margin: 0;
    display: flex;
    gap: 12px;
    align-items: center;
    flex-wrap: wrap;
    font-size: 15px;
    font-weight: 400;
  }

  .summary dd.big {
    font-size: 16px;
    font-weight: 600;
  }

  .note-box {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }

  .note-box label {
    font-size: 12px;
    color: var(--text-muted);
  }

  .note-box textarea {
    flex: 1;
    min-height: 110px;
    resize: vertical;
    font: inherit;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    color: var(--text);
  }

  .note-box textarea[readonly] {
    background: var(--surface-2, var(--bg));
  }

  .note-head {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
  }

  .note-head label {
    margin-right: auto;
  }

  .status {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 1px 10px;
    border-radius: 999px;
    font-size: 13px;
    font-weight: 600;
  }

  .status::before {
    content: '';
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: currentColor;
  }

  .status.on {
    color: var(--ok);
    background: color-mix(in srgb, var(--ok) 14%, transparent);
  }

  .status.off {
    color: var(--danger);
    background: var(--danger-soft);
  }

  dt {
    font-size: 12px;
    color: var(--text-muted);
  }

  dd {
    margin: 2px 0 0;
    font-weight: 500;
  }

  .card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    margin-bottom: 16px;
    overflow-x: auto;
  }

  h2 {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0;
    padding: 12px 14px;
    font-size: 15px;
    border-bottom: 1px solid var(--border);
  }

  h2 .muted {
    font-weight: 400;
    font-size: 13px;
  }

  h2 .right {
    margin-left: auto;
  }

  th {
    position: static;
  }

  .menu {
    position: relative;
  }

  .menu-panel {
    position: absolute;
    right: 0;
    top: calc(100% + 4px);
    z-index: 20;
    width: 300px;
    padding: 6px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 8px 24px rgb(0 0 0 / 18%);
  }

  .menu-panel button {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    width: 100%;
    padding: 8px 10px;
    border: none;
    border-radius: 6px;
    background: none;
    color: var(--text);
    text-align: left;
    font: inherit;
  }

  .menu-panel button:hover {
    background: var(--surface-2);
  }

  .menu-panel .muted {
    font-size: 12px;
  }

  .menu-panel .danger-item b {
    color: var(--danger);
  }

  .menu-panel hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 4px 0;
  }

  /* link trong bảng: màu chủ đạo, không gạch chân (giống các trang khác) */
  .card a {
    color: var(--accent);
    text-decoration: none;
  }

  .card a:hover {
    text-decoration: underline;
  }

  td.act {
    text-align: right;
    width: 1%;
  }

  tr.form-row:hover {
    background: none;
  }

  .notice {
    background: var(--accent-soft);
    color: var(--accent);
    border-radius: var(--radius);
    padding: 10px 12px;
    margin-bottom: 12px;
  }

  .error-box {
    margin-bottom: 12px;
  }

  .empty-small {
    padding: 14px;
  }

  :global(.inline-form) {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px 14px;
    background: var(--surface-2);
    border-radius: var(--radius);
    margin: 6px 0;
    white-space: normal;
  }

  :global(.inline-form .fields) {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    align-items: flex-end;
  }

  :global(.inline-form label) {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 12px;
    color: var(--text-muted);
    min-width: 160px;
  }

  :global(.inline-form label.grow) {
    flex: 1 1 320px;
  }

  :global(.inline-form label.small) {
    min-width: 0;
    width: 90px;
  }

  :global(.inline-form .actions) {
    display: flex;
    gap: 8px;
  }

  :global(.inline-form .hint) {
    font-size: 13px;
  }

  :global(.inline-form .error-box) {
    margin: 0;
  }

  /* Dây lỗi: chữ đỏ cả dòng */
  tr.faulty td {
    color: var(--danger);
  }

  .fault-note {
    font-weight: 400;
    white-space: normal;
  }

  .fault-form {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
    gap: 8px 12px;
    align-items: end;
  }

  .fault-form strong,
  .fault-form .muted {
    grid-column: 1 / -1;
  }

  .fault-form label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--text-muted);
  }

  .fault-actions {
    display: flex;
    gap: 8px;
  }
</style>
