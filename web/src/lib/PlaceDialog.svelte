<script>
  import { onMount, untrack } from 'svelte';
  import { api } from './api.js';
  import Modal from './Modal.svelte';
  import { fitStarts, freeRuns, unitSpan } from './placement.js';
  import { formatPower, naturalCompare } from './text.js';
  import { rackGroups } from './rackgroups.js';

  /**
   * Đặt server vào rack. mode:
   *  - create: thêm server mới (serial, model, nhóm, ghi chú + vị trí)
   *  - move: chuyển server (quy tắc 6: xóa toàn bộ IP, gỡ mọi dây)
   *  - restore: khôi phục server thu hồi (quy tắc 7: khai báo lại vị trí; dây, IP khai báo sau)
   * Luôn "Xem tác động" trước, rồi mới "Xác nhận".
   */
  // presetRackId / presetU: mở từ Rack view (nhấp đúp ô U trống) — điền sẵn rack và U thấp nhất của server.
  let { mode, server = null, presetRackId = null, presetU = null, onClose, onDone } = $props();

  const TITLE = { create: 'Thêm server', move: 'Chuyển server', restore: 'Khôi phục server' };
  const CONFIRM = { create: 'Thêm server', move: 'Xác nhận chuyển', restore: 'Xác nhận khôi phục' };

  let racks = $state([]);
  let models = $state([]);
  let loadError = $state('');
  let form = $state({
    serial: '',
    modelId: '',
    group: '',
    function: '',
    note: '',
    rackId: presetRackId != null ? String(presetRackId) : '',
    uStart: presetU != null ? String(presetU) : '',
  });
  let impact = $state(null);
  let busy = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      const [r, m] = await Promise.all([api('/api/racks'), mode === 'create' ? api('/api/models/servers') : Promise.resolve([])]);
      racks = r.sort((a, b) => naturalCompare(a.room, b.room) || naturalCompare(a.code, b.code));
      models = m.sort((a, b) => naturalCompare(a.name, b.name));
      // Chuyển server: mặc định chọn rack hiện tại.
      if (server?.rack && !server.retired) {
        const cur = racks.find((x) => x.room === server.room && x.code === server.rack);
        if (cur) form.rackId = String(cur.id);
      }
    } catch (err) {
      loadError = err.message;
    }
  });

  const height = $derived(
    mode === 'create' ? (models.find((m) => m.id === Number(form.modelId))?.uHeight ?? 0) : (server?.uHeight ?? 0),
  );
  const rack = $derived(racks.find((r) => r.id === Number(form.rackId)) ?? null);
  const selfId = $derived(mode === 'move' ? server.id : null);
  const starts = $derived(rack && height ? fitStarts(rack, height, selfId) : []);
  const runs = $derived(rack ? freeRuns(rack, selfId) : []);
  const groups = $derived(rackGroups(racks)); // Site › Building › DC/Hall

  // Chọn rack khác / model khác: gợi ý U trống đầu tiên (từ dưới lên).
  // U nhấp đúp trong Rack view không đủ chỗ cho model → báo và chọn U trống gần nhất.
  let presetNote = $state('');
  $effect(() => {
    const list = starts; // chỉ chạy lại khi rack / model đổi, không chạy khi người dùng tự chọn U
    untrack(() => {
      presetNote = '';
      if (!list.length) return;
      const want = presetU != null && Number(form.rackId) === presetRackId ? presetU : null;
      if (want != null) {
        if (list.includes(want)) {
          form.uStart = String(want);
        } else {
          const near = [...list].sort((a, b) => Math.abs(a - want) - Math.abs(b - want) || a - b)[0];
          presetNote = `Từ U${want} không đủ ${height}U trống liên tiếp, đã chọn U${near}.`;
          form.uStart = String(near);
        }
      } else if (!list.includes(Number(form.uStart))) {
        form.uStart = String(list[0]);
      }
    });
  });

  // Model không vừa U đã chọn sẵn → ghi chú trong danh sách model.
  function fitsPreset(m) {
    return !rack || presetU == null || Number(form.rackId) !== presetRackId || fitStarts(rack, m.uHeight, null).includes(presetU);
  }

  // Đổi bất kỳ trường nào → kết quả xem trước không còn đúng.
  $effect(() => {
    void [form.serial, form.modelId, form.group, form.function, form.note, form.rackId, form.uStart];
    impact = null;
    error = '';
  });

  function body() {
    const p = { rackId: Number(form.rackId), uStart: Number(form.uStart) };
    return mode === 'create' ? { ...p, serial: form.serial, modelId: Number(form.modelId), group: form.group, function: form.function, note: form.note } : p;
  }

  function endpoint(preview) {
    const base = mode === 'create' ? '/api/servers' : `/api/servers/${server.id}/${mode}`;
    return preview ? (mode === 'create' ? '/api/servers/preview' : `${base}/preview`) : base;
  }

  const ready = $derived(
    form.rackId && Number(form.uStart) >= 1 && (mode !== 'create' || (form.serial.trim() && form.modelId)),
  );

  async function preview() {
    busy = true;
    error = '';
    try {
      impact = await api(endpoint(true), { method: 'POST', body: body() });
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function confirmPlace() {
    busy = true;
    error = '';
    try {
      const res = await api(endpoint(false), { method: 'POST', body: body() });
      onDone?.(res);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  function rackLabel(r) {
    const free = freeRuns(r, selfId).reduce((n, x) => n + x.size, 0);
    return `${r.code} — trống ${free}/${r.uCount}U${r.over ? ' · VƯỢT NGƯỠNG' : ''}`;
  }
</script>

<Modal title="{TITLE[mode]}{server ? ` ${server.serial}` : ''}" {onClose}>
  {#if loadError}
    <div class="error-box" role="alert">{loadError}</div>
  {:else}
    {#if mode === 'move'}
      <p class="warn-box">
        Chuyển server sẽ <b>xóa toàn bộ IP</b> (kể cả MGMT) và <b>gỡ mọi dây</b> của server. Sau khi chuyển cần cắm dây và gán IP lại.
      </p>
    {:else if mode === 'restore'}
      <p class="muted">Khai báo lại vị trí để đưa server về danh sách đang lắp đặt. Dây và IP khai báo lại sau ở trang chi tiết.</p>
    {/if}

    <div class="form">
      {#if mode === 'create'}
        <label>
          Serial
          <!-- svelte-ignore a11y_autofocus -->
          <input bind:value={form.serial} maxlength="100" placeholder="Chưa có serial thật: TMP-…" autofocus />
        </label>
        <label>
          Model
          <select bind:value={form.modelId}>
            <option value="">— chọn model —</option>
            {#each models as m (m.id)}
              <option value={String(m.id)}>{m.name} ({m.uHeight}U){fitsPreset(m) ? '' : ` — không vừa từ U${presetU}`}</option>
            {/each}
          </select>
        </label>
        <label>Nhóm <input bind:value={form.group} maxlength="100" /></label>
        <label>Function <input bind:value={form.function} maxlength="100" placeholder="web, db, k8s-worker…" /></label>
        <label>Ghi chú <input bind:value={form.note} maxlength="500" /></label>
      {:else}
        <p class="muted full">Server cao <b>{server.uHeight}U</b>{#if server.location} · đang ở <span class="mono">{server.location}</span>{/if}</p>
      {/if}

      <label>
        Rack
        <select bind:value={form.rackId}>
          <option value="">— chọn rack —</option>
          {#each groups as g (g.key)}
            <optgroup label={g.label}>
              {#each g.racks as r (r.id)}<option value={String(r.id)}>{rackLabel(r)}</option>{/each}
            </optgroup>
          {/each}
        </select>
      </label>
      <label>
        U bắt đầu
        {#if rack && height}
          {#if starts.length}
            <select bind:value={form.uStart}>
              {#each starts as u (u)}<option value={String(u)}>{unitSpan(u, u + height - 1)}</option>{/each}
            </select>
          {:else}
            <span class="err">Rack không còn {height}U trống liên tiếp</span>
          {/if}
        {:else}
          <span class="muted">{mode === 'create' && !form.modelId ? 'Chọn model trước' : 'Chọn rack'}</span>
        {/if}
      </label>
      {#if presetNote}<p class="warn small full">{presetNote}</p>{/if}
      {#if rack}
        <p class="muted small full">
          U trống: {runs.length ? runs.map((x) => unitSpan(x.from, x.to)).join(', ') : 'không còn'} ·
          công suất rack {formatPower(rack.powerW)} / {formatPower(rack.powerLimitW)}
        </p>
      {/if}
    </div>

    {#if impact}
      <div class="impact">
        {#if impact.from}<div>Từ <span class="mono">{impact.from}</span> → <span class="mono">{impact.to}</span></div>
        {:else}<div>Vị trí: <span class="mono">{impact.to}</span></div>{/if}
        {#if impact.ipsDeleted.length}<div class="warn">Xóa {impact.ipsDeleted.length} IP: <span class="mono">{impact.ipsDeleted.join(', ')}</span></div>{/if}
        {#if impact.cablesRemoved.length}<div class="warn">Gỡ {impact.cablesRemoved.length} dây: {impact.cablesRemoved.join('; ')}</div>{/if}
        {#each impact.racksOver as r (r.rack)}
          <div class="warn">Rack {r.rack} sẽ vượt ngưỡng: {formatPower(r.afterW)} / {formatPower(r.limitW)}</div>
        {/each}
        {#each impact.blocks as b, i (i)}<div class="err">⛔ {b}</div>{/each}
        {#if !impact.blocks.length}<div class="ok">Có thể lưu.</div>{/if}
      </div>
    {/if}
    {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  {/if}

  {#snippet footer()}
    <button onclick={onClose} disabled={busy}>Hủy</button>
    {#if impact && !impact.blocks.length}
      <button class="primary" onclick={confirmPlace} disabled={busy}>{busy ? 'Đang lưu…' : CONFIRM[mode]}</button>
    {:else}
      <button class="primary" onclick={preview} disabled={busy || !ready}>{busy ? 'Đang kiểm tra…' : 'Xem tác động'}</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    margin: 8px 0 12px;
  }

  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--text-muted);
  }

  label select,
  label input {
    color: var(--text);
  }

  .full {
    grid-column: 1 / -1;
    margin: 0;
  }

  .small {
    font-size: 12px;
  }

  .warn-box {
    background: var(--warn-soft);
    color: var(--warn);
    border-radius: var(--radius);
    padding: 10px 12px;
    margin: 0 0 8px;
  }

  .impact {
    display: grid;
    gap: 4px;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface-2);
    margin-bottom: 8px;
    font-size: 13px;
  }

  .warn {
    color: var(--warn);
  }

  .err {
    color: var(--danger);
  }

  .ok {
    color: var(--ok);
  }
</style>
