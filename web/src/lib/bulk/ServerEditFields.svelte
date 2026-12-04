<script>
  /**
   * Các ô sửa server. `single`: sửa 1 server — ô điền sẵn, không có ô tick (trường đổi giá trị mới được lưu).
   * Nhiều server: tick trường cần áp dụng cho tất cả.
   */
  let { form = $bindable(), single = false, groups = [], functions = [], models = [] } = $props();
  const on = (flag) => single || form[flag];
</script>

{#snippet tick(flag, label)}
  {#if single}<span class="tick">{label}</span>{:else}<label class="tick"><input type="checkbox" bind:checked={form[flag]} /> {label}</label>{/if}
{/snippet}

<div class="bf">
  {@render tick('setGroup', 'Nhóm')}
  <input list="edit-groups" placeholder="để trống = bỏ nhóm" disabled={!on('setGroup')} bind:value={form.group} aria-label="Nhóm" />
  <datalist id="edit-groups">
    {#each groups as g (g)}<option value={g}></option>{/each}
  </datalist>
</div>
<div class="bf">
  {@render tick('setFunction', 'Function')}
  <input list="edit-functions" placeholder="để trống = bỏ function" disabled={!on('setFunction')} bind:value={form.function} aria-label="Function" />
  <datalist id="edit-functions">
    {#each functions as f (f)}<option value={f}></option>{/each}
  </datalist>
</div>
<div class="bf">
  {@render tick('setNote', 'Ghi chú')}
  <textarea rows="2" disabled={!on('setNote')} bind:value={form.note} aria-label="Ghi chú"></textarea>
  {#if !single}
    <div class="radios">
      <label><input type="radio" value="replace" bind:group={form.noteMode} disabled={!form.setNote} /> Ghi đè</label>
      <label><input type="radio" value="append" bind:group={form.noteMode} disabled={!form.setNote} /> Thêm vào cuối</label>
    </div>
  {/if}
</div>
<div class="bf">
  {@render tick('setStatus', 'Trạng thái')}
  <select disabled={!on('setStatus')} bind:value={form.status} aria-label="Trạng thái">
    {#if !single}<option value="">(để trống)</option>{/if}
    <option value="Đang chạy">Đang chạy</option>
    <option value="Thu hồi">Thu hồi — xóa IP, gỡ dây, giải phóng U</option>
  </select>
</div>
<div class="bf">
  {@render tick('setModel', 'Model')}
  <select disabled={!on('setModel')} bind:value={form.modelId} aria-label="Model">
    <option value="">— chọn model —</option>
    {#each models as m (m.id)}<option value={String(m.id)}>{m.name} ({m.uHeight}U)</option>{/each}
  </select>
  <span class="muted small">Chặn nếu port đang có dây không có trong model mới</span>
</div>
<fieldset class="bf ops">
  <legend>Thao tác</legend>
  <label><input type="checkbox" bind:checked={form.unplugData} /> Gỡ dây data</label>
  <label><input type="checkbox" bind:checked={form.unplugMgmt} /> Gỡ dây MGMT</label>
  <label><input type="checkbox" bind:checked={form.deleteDataIps} /> Xóa IP data</label>
  <label><input type="checkbox" bind:checked={form.deleteMgmtIps} /> Xóa IP MGMT</label>
  <span class="muted small">Gỡ dây: IP giữ lại, gắn cờ nếu không còn hợp lệ</span>
</fieldset>

<style>
  .bf {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 180px;
  }

  .bf .tick {
    font-weight: 600;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .bf input[type='checkbox'],
  .bf input[type='radio'] {
    min-height: auto;
  }

  .bf textarea {
    width: 240px;
    color: inherit;
    font: inherit;
  }

  .radios {
    display: flex;
    gap: 12px;
    font-size: 13px;
  }

  .ops {
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 4px 10px 8px;
    margin: 0;
  }

  .ops legend {
    font-weight: 600;
    padding: 0 4px;
  }

  .small {
    font-size: 12px;
  }

</style>
