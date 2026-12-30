<script>
  import { api } from '../lib/api.js';
  import { setRackSolid, setShortLocation, setWithBuilding, settings } from '../lib/settings.svelte.js';
  import { canOperate, matches, naturalCompare } from '../lib/text.js';
  import ServerModels from '../lib/settings/ServerModels.svelte';
  import SwitchModels from '../lib/settings/SwitchModels.svelte';
  import Users from '../lib/settings/Users.svelte';
  import Backup from '../lib/settings/Backup.svelte';
  import Issues from '../lib/settings/Issues.svelte';
  import Rooms from '../lib/settings/Rooms.svelte';
  import Racks from '../lib/settings/Racks.svelte';
  import PalettePicker from '../lib/settings/PalettePicker.svelte';
  import AppName from '../lib/settings/AppName.svelte';
  import GatewayDefault from '../lib/settings/GatewayDefault.svelte';
  import PingSettings from '../lib/settings/Ping.svelte';
  import MultiSelect from '../lib/MultiSelect.svelte';

  /** @type {{ user: object, section: 'general' | 'sites' | 'buildings' | 'rooms' | 'racks' | 'server-models' | 'switch-models' | 'users' | 'backup' | 'issues' }} */
  let { user, section = 'general' } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');

  const SECTIONS = [
    { id: 'general', label: 'Chung', hash: '#/settings' },
    { id: 'sites', label: 'Sites', hash: '#/settings/sites' },
    { id: 'buildings', label: 'Buildings', hash: '#/settings/buildings' },
    { id: 'rooms', label: 'DC/Hall', hash: '#/settings/rooms' },
    { id: 'racks', label: 'Rack', hash: '#/settings/racks' },
    { id: 'server-models', label: 'Model server', hash: '#/settings/server-models' },
    { id: 'switch-models', label: 'Model switch', hash: '#/settings/switch-models' },
    { id: 'issues', label: 'Cần chuẩn hóa', hash: '#/settings/issues' },
    { id: 'ping', label: 'Ping', hash: '#/settings/ping' },
    { id: 'users', label: 'Người dùng', hash: '#/settings/users', admin: true },
    { id: 'backup', label: 'Backup', hash: '#/settings/backup', admin: true },
  ];

  let sites = $state([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  let siteFilter = $state([]); // id site đang chọn, rỗng = tất cả

  // Dòng đang sửa: { key: "site:1" | "building:3", name, voltageV }
  let editing = $state(null);
  let saving = $state(false);
  let editError = $state('');
  let notice = $state('');

  async function load() {
    try {
      sites = await api('/api/sites');
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  // Tải lại khi vào Sites/Buildings: số DC/Hall, rack có thể vừa đổi ở mục DC/Hall, Rack.
  $effect(() => {
    if (section === 'sites' || section === 'buildings') load();
  });

  const siteRows = $derived(
    sites
      .map((s) => ({
        ...s,
        buildingCount: s.buildings.length,
        roomCount: s.buildings.reduce((n, b) => n + b.roomCount, 0),
        rackCount: s.buildings.reduce((n, b) => n + b.rackCount, 0),
      }))
      .filter((s) => matches(s, query, ['name']))
      .sort((a, b) => naturalCompare(a.name, b.name)),
  );

  const buildingRows = $derived(
    sites
      .flatMap((s) => s.buildings.map((b) => ({ ...b, siteId: s.id, site: s.name })))
      .filter((b) => siteFilter.length === 0 || siteFilter.includes(b.siteId))
      .filter((b) => matches(b, query, ['name', 'site', 'address', 'description']))
      .sort((a, b) => naturalCompare(a.site, b.site) || naturalCompare(a.name, b.name)),
  );
  const buildingTotal = $derived(sites.reduce((n, s) => n + s.buildings.length, 0));

  // Đổi mục thì bỏ tìm kiếm / dòng đang sửa.
  $effect(() => {
    section;
    query = '';
    editing = null;
    confirming = null;
    notice = '';
  });

  function startEdit(key, row) {
    editing = {
      key,
      name: row.name,
      voltageV: row.voltageV,
      siteId: String(row.siteId ?? ''),
      address: row.address ?? '',
      description: row.description ?? '',
    };
    editError = '';
    notice = '';
  }

  function cancelEdit() {
    editing = null;
    editError = '';
  }

  async function saveEdit(path, body, label, method = 'PUT') {
    saving = true;
    editError = '';
    try {
      await api(path, { method, body });
      await load();
      editing = null;
      notice = `Đã ${method === 'POST' ? 'thêm' : 'lưu'} ${label}`;
    } catch (err) {
      editError = err.message;
    } finally {
      saving = false;
    }
  }

  // Thêm mới: một dòng nhập ở đầu bảng.
  function startNew(kind) {
    const firstSite = sites.find((s) => !s.isDefault) ?? sites[0];
    editing =
      kind === 'site'
        ? { key: 'new-site', name: '', voltageV: 230 }
        : { key: 'new-building', name: '', siteId: siteFilter.length === 1 ? String(siteFilter[0]) : String(firstSite?.id ?? ''), address: '', description: '' };
    editError = '';
    notice = '';
  }

  // Xóa: hỏi xác nhận ngay trên dòng.
  let confirming = $state(null); // key đang chờ xác nhận xóa
  function askDelete(key) {
    confirming = key;
    editError = '';
    notice = '';
  }
  async function doDelete(path, label) {
    saving = true;
    editError = '';
    try {
      await api(path, { method: 'DELETE' });
      await load();
      notice = `Đã xóa ${label}`;
      confirming = null;
    } catch (err) {
      editError = err.message;
    } finally {
      saving = false;
    }
  }

  function onKey(e) {
    if (e.key === 'Escape') cancelEdit();
  }
</script>

{#snippet defaultBadge(what)}
  <span class="badge" title="{what === 'site' ? 'Site' : 'Building'} mặc định: nhận dữ liệu khi xóa {what} khác, không xóa được"
    >Mặc định</span
  >
{/snippet}

{#snippet buildingInfoInputs()}
  <td>
    <input class="w-desc" aria-label="Mô tả building" maxlength="100" placeholder="VD: Tòa A (không bắt buộc)" bind:value={editing.description} onkeydown={onKey} />
  </td>
  <td>
    <input class="w-addr" aria-label="Địa chỉ building" maxlength="300" placeholder="Không bắt buộc" bind:value={editing.address} onkeydown={onKey} />
  </td>
{/snippet}

{#snippet rowActions(key, row, isDefault, onDelete)}
  {#if confirming === key}
    <button class="danger" disabled={saving} onclick={onDelete}>{saving ? 'Đang xóa…' : 'Xác nhận xóa'}</button>
    <button disabled={saving} onclick={() => (confirming = null)}>Hủy</button>
  {:else}
    <button onclick={() => startEdit(key, row)} disabled={editing != null || confirming != null}>Sửa</button>
    {#if !isDefault}
      <button onclick={() => askDelete(key)} disabled={editing != null || confirming != null}>Xóa</button>
    {/if}
  {/if}
{/snippet}

<div class="layout">
  <nav class="side" aria-label="Mục cài đặt">
    {#each SECTIONS.filter((s) => !s.admin || isAdmin) as s (s.id)}
      <a href={s.hash} class:active={section === s.id} aria-current={section === s.id ? 'page' : undefined}>{s.label}</a>
    {/each}
  </nav>

  <div class="content">
    {#if section === 'general'}
      <section class="card">
        <h2>Hiển thị</h2>
        <p class="muted small">Cài đặt này chỉ áp dụng cho trình duyệt bạn đang dùng.</p>
        <label class="check">
          <input
            type="checkbox"
            checked={settings.shortLocation}
            onchange={(e) => setShortLocation(e.currentTarget.checked)}
          />
          <span>
            Tọa độ rút gọn
            <span class="muted small">
              — hiện <code>L03_01.F12.U4(4)</code> (U bắt đầu + số U) thay cho <code>L03_01.F12.U4_7</code>
            </span>
          </span>
        </label>
        <label class="check">
          <input
            type="checkbox"
            checked={settings.withBuilding}
            onchange={(e) => setWithBuilding(e.currentTarget.checked)}
          />
          <span>
            Tọa độ kèm Building
            <span class="muted small">
              — ghép tên building liền trước tọa độ: <code>HN01.DL06.L01.U3(4)</code>
            </span>
          </span>
        </label>
        <label class="check">
          <input type="checkbox" checked={settings.rackSolid} onchange={(e) => setRackSolid(e.currentTarget.checked)} />
          <span>
            Tô đậm màu thiết bị
            <span class="muted small"> — Hiển thị màu Server / Switch dạng solid thay vì transparent background.</span>
          </span>
        </label>
      </section>
      <PalettePicker />
      {#if isAdmin}<AppName /><GatewayDefault />{/if}
    {:else if section === 'ping'}
      <PingSettings {isAdmin} canRun={canOperate(user)} />
    {:else if section === 'issues'}
      <Issues canEdit={canOperate(user)} />
    {:else if section === 'users' || section === 'backup'}
      {#if !isAdmin}
        <div class="error-box" role="alert">Chỉ role Quản trị xem được mục này</div>
      {:else if section === 'users'}
        <Users me={user} />
      {:else}
        <Backup />
      {/if}
    {:else if section === 'rooms'}
      <Rooms {isAdmin} />
    {:else if section === 'racks'}
      <Racks {isAdmin} />
    {:else if section === 'server-models'}
      <ServerModels {isAdmin} />
    {:else if section === 'switch-models'}
      <SwitchModels {isAdmin} />
    {:else}
      <div class="toolbar">
        <input
          class="search"
          type="search"
          placeholder={section === 'sites' ? 'Tìm site…' : 'Tìm building, site…'}
          aria-label="Tìm"
          bind:value={query}
        />
        {#if section === 'buildings'}
          <MultiSelect
            options={sites.map((s) => ({ value: s.id, label: s.name }))}
            value={siteFilter}
            allLabel="Tất cả site"
            noun="site"
            ariaLabel="Lọc theo site"
            onchange={(v) => (siteFilter = v)}
          />
        {/if}
        {#if isAdmin}
          <button class="primary" disabled={editing != null} onclick={() => startNew(section === 'sites' ? 'site' : 'building')}>
            + Thêm {section === 'sites' ? 'site' : 'building'}
          </button>
        {/if}
        {#if notice}<span class="ok" role="status">{notice}</span>{/if}
        <span class="count">
          {#if section === 'sites'}{siteRows.length} / {sites.length} site{:else}{buildingRows.length} / {buildingTotal} building{/if}
          {#if !isAdmin}<span class="badge" title="Chỉ role Quản trị được sửa">chỉ xem</span>{/if}
        </span>
      </div>

      {#if error}
        <div class="error-box" role="alert">{error}</div>
      {:else if section === 'sites'}
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Tên site</th>
                <th class="num">Điện áp</th>
                <th class="num">Building</th>
                <th class="num">DC/Hall</th>
                <th class="num">Rack</th>
                {#if isAdmin}<th></th>{/if}
              </tr>
            </thead>
            <tbody>
              {#if editing?.key === 'new-site'}
                <tr class="editing">
                  <td>
                    <!-- svelte-ignore a11y_autofocus -->
                    <input class="w-name" aria-label="Tên site mới" maxlength="100" placeholder="Tên site" bind:value={editing.name} onkeydown={onKey} autofocus />
                  </td>
                  <td class="num">
                    <input class="w-volt" type="number" min="100" max="480" step="1" aria-label="Điện áp (V)" bind:value={editing.voltageV} onkeydown={onKey} /> V
                  </td>
                  <td colspan="3" class="muted">Site mới</td>
                  <td class="actions">
                    <button
                      class="primary"
                      disabled={saving}
                      onclick={() => saveEdit('/api/sites', { name: editing.name, voltageV: Number(editing.voltageV) }, `site ${editing.name.trim()}`, 'POST')}
                      >{saving ? 'Đang lưu…' : 'Thêm'}</button
                    >
                    <button disabled={saving} onclick={cancelEdit}>Hủy</button>
                  </td>
                </tr>
                {#if editError}<tr><td colspan="6" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
              {/if}
              {#if loading}
                <tr><td colspan="6" class="empty">Đang tải…</td></tr>
              {:else if siteRows.length === 0}
                <tr><td colspan="6" class="empty">Không có site nào khớp</td></tr>
              {:else}
                {#each siteRows as s (s.id)}
                  {@const key = `site:${s.id}`}
                  {#if editing?.key === key}
                    <tr class="editing">
                      <td>
                        <!-- svelte-ignore a11y_autofocus -->
                        <input class="w-name" aria-label="Tên site" maxlength="100" bind:value={editing.name} onkeydown={onKey} autofocus />
                      </td>
                      <td class="num">
                        <input
                          class="w-volt"
                          type="number"
                          min="100"
                          max="480"
                          step="1"
                          aria-label="Điện áp (V)"
                          bind:value={editing.voltageV}
                          onkeydown={onKey}
                        /> V
                      </td>
                      <td class="num">{s.buildingCount}</td>
                      <td class="num">{s.roomCount}</td>
                      <td class="num">{s.rackCount}</td>
                      <td class="actions">
                        <button
                          class="primary"
                          disabled={saving}
                          onclick={() =>
                            saveEdit(`/api/sites/${s.id}`, { name: editing.name, voltageV: Number(editing.voltageV) }, `site ${editing.name.trim()}`)}
                          >{saving ? 'Đang lưu…' : 'Lưu'}</button
                        >
                        <button disabled={saving} onclick={cancelEdit}>Hủy</button>
                      </td>
                    </tr>
                    {#if editError}<tr><td colspan="6" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
                  {:else}
                    <tr class:confirming={confirming === key}>
                      <td>{s.name}{#if s.isDefault}{@render defaultBadge('site')}{/if}</td>
                      <td class="num">{s.voltageV} V</td>
                      <td class="num">{s.buildingCount}</td>
                      <td class="num">{s.roomCount}</td>
                      <td class="num">{s.rackCount}</td>
                      {#if isAdmin}
                        <td class="actions">
                          {@render rowActions(key, s, s.isDefault, () => doDelete(`/api/sites/${s.id}`, `site ${s.name}`))}
                        </td>
                      {/if}
                    </tr>
                    {#if confirming === key}
                      <tr class="confirm-row">
                        <td colspan="6">
                          Xóa site <b>{s.name}</b>?
                          {#if s.buildingCount > 0}{s.buildingCount} building ({s.rackCount} rack) sẽ chuyển sang site mặc định "Chưa rõ".{/if}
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
        <p class="muted small hint">Điện áp site dùng để tính dòng điện của rack (A = W / V). Mọi thay đổi được ghi lịch sử.</p>
      {:else}
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Tên building</th>
                <th>Mô tả</th>
                <th>Địa chỉ</th>
                <th>Site</th>
                <th class="num">DC/Hall</th>
                <th class="num">Rack</th>
                {#if isAdmin}<th></th>{/if}
              </tr>
            </thead>
            <tbody>
              {#if editing?.key === 'new-building'}
                <tr class="editing">
                  <td>
                    <!-- svelte-ignore a11y_autofocus -->
                    <input class="w-name" aria-label="Tên building mới" maxlength="100" placeholder="Tên building" bind:value={editing.name} onkeydown={onKey} autofocus />
                  </td>
                  {@render buildingInfoInputs()}
                  <td>
                    <select bind:value={editing.siteId} aria-label="Site của building mới">
                      {#each sites as s (s.id)}<option value={String(s.id)}>{s.name}</option>{/each}
                    </select>
                  </td>
                  <td colspan="2" class="muted">Building mới</td>
                  <td class="actions">
                    <button
                      class="primary"
                      disabled={saving}
                      onclick={() => saveEdit('/api/buildings', { siteId: Number(editing.siteId), name: editing.name, address: editing.address, description: editing.description }, `building ${editing.name.trim()}`, 'POST')}
                      >{saving ? 'Đang lưu…' : 'Thêm'}</button
                    >
                    <button disabled={saving} onclick={cancelEdit}>Hủy</button>
                  </td>
                </tr>
                {#if editError}<tr><td colspan="7" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
              {/if}
              {#if loading}
                <tr><td colspan="7" class="empty">Đang tải…</td></tr>
              {:else if buildingRows.length === 0}
                <tr><td colspan="7" class="empty">Không có building nào khớp</td></tr>
              {:else}
                {#each buildingRows as b (b.id)}
                  {@const key = `building:${b.id}`}
                  {#if editing?.key === key}
                    <tr class="editing">
                      <td>
                        <!-- svelte-ignore a11y_autofocus -->
                        <input class="w-name" aria-label="Tên building" maxlength="100" bind:value={editing.name} onkeydown={onKey} autofocus />
                      </td>
                      {@render buildingInfoInputs()}
                      <td>
                        {#if b.isDefault}{b.site}{:else}
                          <select bind:value={editing.siteId} aria-label="Site của building">
                            {#each sites as s (s.id)}<option value={String(s.id)}>{s.name}</option>{/each}
                          </select>
                        {/if}
                      </td>
                      <td class="num">{b.roomCount}</td>
                      <td class="num">{b.rackCount}</td>
                      <td class="actions">
                        <button
                          class="primary"
                          disabled={saving}
                          onclick={() => saveEdit(`/api/buildings/${b.id}`, { name: editing.name, siteId: Number(editing.siteId) || 0, address: editing.address, description: editing.description }, `building ${editing.name.trim()}`)}
                          >{saving ? 'Đang lưu…' : 'Lưu'}</button
                        >
                        <button disabled={saving} onclick={cancelEdit}>Hủy</button>
                      </td>
                    </tr>
                    {#if editError}<tr><td colspan="7" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
                  {:else}
                    <tr class:confirming={confirming === key}>
                      <td>{b.name}{#if b.isDefault}{@render defaultBadge('building')}{/if}</td>
                      <td>{b.description ?? ''}</td>
                      <td class="wrap">{b.address ?? ''}</td>
                      <td>{b.site}</td>
                      <td class="num">{b.roomCount}</td>
                      <td class="num">{b.rackCount}</td>
                      {#if isAdmin}
                        <td class="actions">
                          {@render rowActions(key, b, b.isDefault, () => doDelete(`/api/buildings/${b.id}`, `building ${b.name}`))}
                        </td>
                      {/if}
                    </tr>
                    {#if confirming === key}
                      <tr class="confirm-row">
                        <td colspan="7">
                          Xóa building <b>{b.name}</b>?
                          {#if b.roomCount > 0}{b.roomCount} DC/Hall ({b.rackCount} rack) sẽ chuyển sang building mặc định "Chưa rõ".{/if}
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
        <p class="muted small hint">Tên building không được trùng trong cùng một site. Đổi site của building thì DC/Hall và rack đi theo (dòng A tính theo điện áp site mới); building mặc định không đổi site được. Mọi thay đổi được ghi lịch sử.</p>
      {/if}
    {/if}
  </div>
</div>

<style>
  .layout {
    display: grid;
    grid-template-columns: 190px minmax(0, 1fr);
    gap: 20px;
    align-items: start;
  }

  .side {
    display: flex;
    flex-direction: column;
    gap: 2px;
    position: sticky;
    top: 72px;
    padding: 6px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .side a {
    padding: 8px 12px;
    border-radius: 6px;
    color: var(--text-muted);
    text-decoration: none;
    font-weight: 500;
  }

  .side a:hover {
    background: var(--surface-2);
    color: var(--text);
  }

  .side a.active {
    background: var(--accent-soft);
    color: var(--accent);
  }

  .card {
    max-width: 760px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    padding: 16px 18px;
  }

  h2 {
    margin: 0 0 4px;
    font-size: 16px;
  }

  .card p {
    margin: 0 0 12px;
  }

  .small {
    font-size: 12px;
  }

  .hint {
    margin: 8px 2px 0;
  }

  .check + .check {
    margin-top: 14px;
  }

  .check {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    cursor: pointer;
  }

  .check input {
    min-height: auto;
    width: 16px;
    height: 16px;
    flex: none;
    margin: 0;
    /* căn giữa dòng chữ đầu tiên (line-height 1.45 ở app.css) */
    margin-top: calc((1.45em - 16px) / 2);
  }

  .count {
    display: inline-flex;
    gap: 8px;
    align-items: center;
  }

  td.actions {
    width: 1%;
    text-align: right;
  }

  td.actions button + button {
    margin-left: 6px;
  }

  tr.editing td {
    background: var(--accent-soft);
    padding-top: 5px;
    padding-bottom: 5px;
  }

  .w-name {
    width: 260px;
  }

  .w-desc {
    width: 180px;
  }

  .w-addr {
    width: 260px;
  }

  td.wrap {
    white-space: normal;
    max-width: 320px;
  }

  .w-volt {
    width: 90px;
    text-align: right;
  }

  .err-row {
    color: var(--danger);
    background: var(--danger-soft);
  }

  .ok {
    color: var(--ok);
  }

  .badge {
    margin-left: 8px;
  }

  tr.confirming td,
  tr.confirm-row td {
    background: var(--danger-soft);
  }

  tr.confirm-row td {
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
</style>
