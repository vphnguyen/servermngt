<script>
  import { onMount } from 'svelte';
  import { api } from './api.js';
  import Modal from './Modal.svelte';
  import { fitStarts, unitSpan } from './placement.js';
  import { naturalCompare } from './text.js';
  import { inClusterLocation, rackGroups } from './rackgroups.js';

  /**
   * Thêm switch: tên, cụm, model + vị trí (rack, U) cho từng member của model.
   * Model ≥ 2 member: mỗi member thành một switch riêng, tên = tên nhập + hậu tố theo chỉ số (-01, -02)
   * hoặc theo U bắt đầu (-U12).
   * Có `switchId`: sửa tên + vị trí switch đó (cụm, model đổi ở khung sửa khi tick chọn switch), kèm nút xóa.
   * Luôn "Xem tác động" trước (kiểm tra trùng tên, chồng U), rồi mới lưu.
   */
  let { onClose, onDone, switchId = null, onDeleted } = $props();
  const isEdit = $derived(switchId != null);
  let portsUsed = $state(0);
  let confirmDelete = $state(false);


  let racks = $state([]);
  let models = $state([]);
  let clusters = $state([]);
  let loadError = $state('');
  let form = $state({ name: '', clusterId: '', modelId: '', nameBy: 'index', members: [{ rackId: '', uStart: '' }] });
  let impact = $state(null);
  let busy = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      let [r, m, c, sw] = await Promise.all([
        api('/api/racks'),
        api('/api/models/switches'),
        api('/api/clusters'),
        isEdit ? api(`/api/switches/${switchId}`) : null,
      ]);
      if (sw) {
        // Bỏ chính switch này khỏi rack để chọn được U hiện tại hoặc U chồng lên chỗ cũ.
        r = r.map((x) => ({ ...x, items: (x.items ?? []).filter((it) => !(it.type === 'switch' && it.id === switchId)) }));
        portsUsed = sw.portsUsed;
        form = {
          name: sw.name,
          clusterId: sw.clusterId != null ? String(sw.clusterId) : '',
          modelId: String(sw.modelId),
          nameBy: 'index',
          members: sw.members.map((p) => ({ rackId: String(p.rackId), uStart: String(p.uStart) })),
        };
      }
      racks = r.sort((a, b) => naturalCompare(a.room, b.room) || naturalCompare(a.code, b.code));
      models = m.sort((a, b) => naturalCompare(a.name, b.name));
      clusters = c;
    } catch (err) {
      loadError = err.message;
    }
  });

  const model = $derived(models.find((m) => m.id === Number(form.modelId)) ?? null);
  const height = $derived(model?.uHeight ?? 0);
  // Rack theo phân bậc Site › Building › DC/Hall, chỉ trong vị trí khai báo của cụm đã chọn.
  const cluster = $derived(clusters.find((c) => String(c.id) === form.clusterId) ?? null);
  const groups = $derived(rackGroups(racks, (r) => inClusterLocation(cluster, r)));

  // Số dòng vị trí = số member của model.
  $effect(() => {
    const n = Math.max(1, model?.memberCount ?? 1);
    if (form.members.length !== n) {
      form.members = Array.from({ length: n }, (_, i) => form.members[i] ?? { rackId: '', uStart: '' });
    }
  });

  // Thêm model nhiều member: tách thành nhiều switch, tên giống SplitSwitchNames ở backend.
  const split = $derived(!isEdit && form.members.length > 1);
  function splitName(m, i) {
    const base = form.name.trim() || '…';
    return form.nameBy === 'unit' ? `${base}-U${m.uStart || '?'}` : `${base}-${String(i + 1).padStart(2, '0')}`;
  }

  function startsFor(m) {
    const rack = racks.find((r) => r.id === Number(m.rackId));
    return rack && height ? fitStarts(rack, height, null) : [];
  }

  // Chọn rack / model khác: gợi ý U trống đầu tiên.
  $effect(() => {
    for (const m of form.members) {
      const s = startsFor(m);
      if (s.length && !s.includes(Number(m.uStart))) m.uStart = String(s[0]);
    }
  });

  // Đổi bất kỳ trường nào → kết quả xem trước không còn đúng.
  $effect(() => {
    void JSON.stringify(form);
    impact = null;
    error = '';
  });

  function body() {
    if (isEdit) {
      return { name: form.name, members: form.members.map((m) => ({ rackId: Number(m.rackId), uStart: Number(m.uStart) })) };
    }
    return {
      name: form.name,
      clusterId: form.clusterId ? Number(form.clusterId) : null,
      modelId: Number(form.modelId),
      nameBy: form.nameBy,
      members: form.members.map((m) => ({ rackId: Number(m.rackId), uStart: Number(m.uStart) })),
    };
  }

  const ready = $derived(form.name.trim() && form.modelId && form.members.every((m) => m.rackId && Number(m.uStart) >= 1));

  async function remove() {
    busy = true;
    error = '';
    try {
      await api(`/api/switches/${switchId}`, { method: 'DELETE' });
      onDeleted?.(form.name);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function send(preview) {
    busy = true;
    error = '';
    try {
      const url = isEdit ? `/api/switches/${switchId}` : '/api/switches';
      const method = preview || !isEdit ? 'POST' : 'PUT';
      const res = await api(preview ? `${url}/preview` : url, { method, body: body() });
      if (preview) impact = res;
      else onDone?.(res);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={isEdit ? 'Sửa switch' : 'Thêm switch'} {onClose}>
  {#if loadError}
    <div class="error-box" role="alert">{loadError}</div>
  {:else}
    <div class="form">
      <label>
        Tên
        <!-- svelte-ignore a11y_autofocus -->
        <input bind:value={form.name} maxlength="100" placeholder="Chưa có tên thật: TMP-…" autofocus />
      </label>
      <label>
        Cụm
        <select bind:value={form.clusterId} disabled={isEdit} title={isEdit ? 'Đổi cụm: tick chọn switch ở chế độ Chỉnh sửa' : ''}>
          <option value="">(không thuộc cụm)</option>
          {#each clusters as c (c.id)}<option value={String(c.id)}>{c.name}</option>{/each}
        </select>
      </label>
      <label class="wide">
        Model
        <select bind:value={form.modelId} disabled={isEdit} title={isEdit ? 'Đổi model: tick chọn switch ở chế độ Chỉnh sửa' : ''}>
          <option value="">— chọn model —</option>
          {#each models as m (m.id)}
            <option value={String(m.id)}>{m.name} ({m.ports} port × {m.memberCount} member, {m.uHeight}U{m.portType ? `, ${m.portType}` : ''})</option>
          {/each}
        </select>
      </label>

      {#if split}
        <div class="wide nameby">
          <span>Đặt tên {form.members.length} switch:</span>
          <label class="inline"><input type="radio" bind:group={form.nameBy} value="index" /> Theo chỉ số (-01, -02)</label>
          <label class="inline"><input type="radio" bind:group={form.nameBy} value="unit" /> Theo Unit (-U{form.members[0].uStart || 'n'})</label>
        </div>
      {/if}

      <div class="wide members">
        {#each form.members as m, i (i)}
          {@const starts = startsFor(m)}
          <div class="member">
            {#if split}
              <span class="mono who" title="Tên switch sẽ tạo, lỗ cắm {i}/0/n">{splitName(m, i)} <span class="muted">({i}/0/n)</span></span>
            {:else if form.members.length > 1}
              <span class="who">Member {i}</span>
            {/if}
            <label>
              Rack
              <select bind:value={m.rackId}>
                <option value="">— chọn rack —</option>
                {#each groups as g (g.key)}
                  <optgroup label={g.label}>
                    {#each g.racks as r (r.id)}<option value={String(r.id)}>{r.code}</option>{/each}
                  </optgroup>
                {/each}
              </select>
            </label>
            <label>
              U bắt đầu
              {#if m.rackId && height}
                {#if starts.length}
                  <select bind:value={m.uStart}>
                    {#each starts as u (u)}<option value={String(u)}>{unitSpan(u, u + height - 1)}</option>{/each}
                  </select>
                {:else}
                  <span class="err">Rack không còn {height}U trống liên tiếp</span>
                {/if}
              {:else}
                <span class="muted">{form.modelId ? 'Chọn rack' : 'Chọn model trước'}</span>
              {/if}
            </label>
          </div>
        {/each}
      </div>
    </div>

    {#if impact}
      <div class="impact">
        {#if isEdit && impact.from !== impact.to}<div>Vị trí cũ: <span class="mono">{impact.from}</span></div>{/if}
        <div>Vị trí: <span class="mono">{impact.to}</span></div>
        {#each impact.blocks as b, i (i)}<div class="err">⛔ {b}</div>{/each}
        {#if !impact.blocks.length}<div class="ok">Có thể lưu.</div>{/if}
      </div>
    {/if}
    {#if isEdit && confirmDelete}
      <div class="impact">
        {#if portsUsed > 0}
          <div class="err">⛔ Switch còn {portsUsed} dây đang cắm: gỡ dây trước khi xóa.</div>
        {:else}
          <div class="err">Xóa switch {form.name} cùng mọi member và lỗ cắm. Không hoàn tác được (lịch sử vẫn ghi lại).</div>
        {/if}
      </div>
    {/if}
    {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  {/if}

  {#snippet footer()}
    {#if isEdit && !loadError}
      {#if !confirmDelete}
        <button class="danger left" onclick={() => (confirmDelete = true)} disabled={busy}>Xóa switch</button>
      {:else if portsUsed === 0}
        <button class="danger left" onclick={remove} disabled={busy}>Xác nhận xóa</button>
      {/if}
    {/if}
    <button onclick={onClose} disabled={busy}>Hủy</button>
    {#if impact && !impact.blocks.length}
      <button class="primary" onclick={() => send(false)} disabled={busy}>{busy ? 'Đang lưu…' : isEdit ? 'Lưu' : 'Thêm switch'}</button>
    {:else}
      <button class="primary" onclick={() => send(true)} disabled={busy || !ready}>{busy ? 'Đang kiểm tra…' : 'Xem tác động'}</button>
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

  .wide {
    grid-column: 1 / -1;
  }

  .nameby {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 16px;
    font-size: 13px;
    color: var(--text-muted);
  }

  label.inline {
    flex-direction: row;
    align-items: center;
    gap: 6px;
    color: var(--text);
  }

  .members {
    display: grid;
    gap: 8px;
  }

  .member {
    display: grid;
    grid-template-columns: auto 1fr 1fr;
    gap: 12px;
    align-items: end;
  }

  .member .who {
    min-width: 9em;
    padding-bottom: 8px;
    font-size: 13px;
  }

  .member:not(:has(.who)) {
    grid-template-columns: 1fr 1fr;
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

  .err {
    color: var(--danger);
  }

  button.danger {
    color: var(--danger);
    border-color: var(--danger);
  }

  button.left {
    margin-right: auto;
  }

  .ok {
    color: var(--ok);
  }
</style>
