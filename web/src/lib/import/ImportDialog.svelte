<script>
  import { api } from '../api.js';
  import { formatPower } from '../text.js';
  import Modal from '../Modal.svelte';

  /**
   * Nhập file Excel (template) đã điền: chọn file → xem trước từng dòng → lưu (tất cả hoặc không).
   * `isAdmin`: Range, vị trí, rack, cụm, model, switch, lỗ switch chỉ Quản trị nhập được (server vẫn kiểm lại).
   */
  let { isAdmin, onClose, onSaved } = $props();

  let file = $state(null); // { name, data }
  let result = $state(null);
  let busy = $state(false);
  let error = $state('');
  let saved = $state(null);
  let onlyProblems = $state(false);
  // Tick: server trùng serial → cập nhật (kể cả chuyển vị trí / khôi phục); serial mới trùng đúng vị trí → đổi serial.
  let allowUpdate = $state(false);

  function payload() {
    return { fileName: file.name, data: file.data, allowUpdate };
  }

  async function preview() {
    busy = true;
    error = '';
    saved = null;
    try {
      result = await api('/api/import/preview', { method: 'POST', body: payload() });
      onlyProblems = sum(result, 'errors') > 0;
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  /** Cộng một trường tổng kết qua mọi sheet. */
  function sum(res, key) {
    return (res?.sheets ?? []).reduce((n, s) => n + s[key], 0);
  }

  const ACTION_CLASS = { Thêm: 'accent', 'Cập nhật': 'warn', Lỗi: 'danger' };
  const totalErrors = $derived(sum(result, 'errors'));
  const totalChanges = $derived(sum(result, 'created') + sum(result, 'updated'));
  const shownRows = $derived(result ? result.rows.filter((r) => !onlyProblems || r.action === 'Lỗi') : []);

  function readBase64(f) {
    return new Promise((resolve, reject) => {
      const r = new FileReader();
      r.onload = () => resolve(String(r.result).split(',', 2)[1] ?? '');
      r.onerror = () => reject(new Error('Không đọc được file'));
      r.readAsDataURL(f);
    });
  }

  async function pick(e) {
    const f = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (!f) return;
    result = null;
    saved = null;
    error = '';
    if (!/\.xlsx$/i.test(f.name)) {
      error = 'Chỉ nhận file Excel .xlsx (dùng template tải ở trên)';
      return;
    }
    if (f.size > 10 * 1024 * 1024) {
      error = 'File quá lớn (tối đa 10 MB)';
      return;
    }
    busy = true;
    try {
      file = { name: f.name, data: await readBase64(f) };
      result = await api('/api/import/preview', { method: 'POST', body: payload() });
      onlyProblems = sum(result, 'errors') > 0;
    } catch (err) {
      error = err.message;
      file = null;
    } finally {
      busy = false;
    }
  }

  async function save() {
    busy = true;
    error = '';
    try {
      saved = await api('/api/import', { method: 'POST', body: payload() });
      result = saved;
      onSaved?.(saved);
    } catch (err) {
      error = err.message;
      if (err.data?.result) result = err.data.result; // dữ liệu vừa đổi trên server → kết quả mới
    } finally {
      busy = false;
    }
  }

  function summary(s) {
    const parts = [];
    if (s.created) parts.push(`${s.created} thêm`);
    if (s.updated) parts.push(`${s.updated} cập nhật`);
    if (s.unchanged) parts.push(`${s.unchanged} không đổi`);
    if (s.errors) parts.push(`${s.errors} lỗi`);
    return parts.length ? parts.join(' · ') : 'không có dòng nào';
  }
</script>

<Modal title="Nhập Excel" wide {onClose}>
  <ol class="steps">
    <li>
      Tải template:
      <a class="btn" href="/api/import/template" download>Template trắng</a>
      <a class="btn" href="/api/import/template?data=1" download>Kèm dữ liệu hiện có</a>
      <span class="muted small">— sheet "Hướng dẫn" trong file giải thích cách điền.</span>
    </li>
    <li>
      Chọn file đã điền:
      <label class="btn primary">
        {busy && !result ? 'Đang kiểm tra…' : 'Chọn file .xlsx'}
        <input type="file" accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" onchange={pick} disabled={busy} hidden />
      </label>
      {#if file}<span class="mono small">{file.name}</span>{/if}
    </li>
    <li>Xem trước kết quả bên dưới rồi bấm Lưu. Còn dòng lỗi thì không lưu gì.</li>
  </ol>
  <label class="check allow">
    <input type="checkbox" bind:checked={allowUpdate} onchange={() => file && !saved && preview()} disabled={busy} />
    <span>
      <b>Cho phép cập nhật server đã có</b>
      <span class="muted small">
        — trùng serial: cập nhật nhóm / function / ghi chú, vị trí khác thì chuyển server (xóa mọi IP, gỡ mọi dây) hoặc khôi phục server thu hồi;
        serial mới nhưng trùng đúng DC/Hall + Rack + U bắt đầu: đổi serial server đang ở đó. Không tick thì các dòng này báo lỗi.
      </span>
    </span>
  </label>
  {#if !isAdmin}
    <p class="muted small">
      Bạn nhập được sheet Server, Đấu nối, IP, VLAN, Zone. Các sheet còn lại (Range, vị trí, rack, cụm, model, switch) cần quyền
      Quản trị: để trống các sheet đó.
    </p>
  {/if}

  {#if error}<div class="error-box" role="alert">{error}</div>{/if}

  {#if saved}
    <div class="ok-box" role="status">
      Đã lưu:
      {#each saved.sheets.filter((s) => s.created + s.updated) as s, i (s.sheet)}{i ? '; ' : ''}{s.sheet} {summary(s)}{/each}.
      Mọi thay đổi đã ghi lịch sử.
    </div>
  {/if}

  {#if result}
    <div class="sum">
      {#each result.sheets as s (s.sheet)}
        <div><b>{s.sheet}:</b> {summary(s)}</div>
      {/each}
      {#if result.zonesNew.length}<div><b>Zone mới:</b> {result.zonesNew.join(', ')}</div>{/if}
    </div>
    {#if result.racksOver.length}
      <div class="warn-box">
        Rack sẽ vượt ngưỡng công suất sau khi lưu:
        {#each result.racksOver as r, i (r.rack)}{i ? ', ' : ''}<b>{r.rack}</b> {formatPower(r.afterW)} / {formatPower(r.limitW)}{/each}
      </div>
    {/if}

    {#if result.rows.length}
      <label class="check">
        <input type="checkbox" bind:checked={onlyProblems} /> Chỉ hiện dòng lỗi ({totalErrors})
      </label>
      <div class="table-wrap rows">
        <table>
          <thead>
            <tr><th>Sheet</th><th class="num">Dòng</th><th>Đối tượng</th><th>Kết quả</th><th>Chi tiết</th></tr>
          </thead>
          <tbody>
            {#each shownRows as r (r.sheet + r.row)}
              <tr>
                <td>{r.sheet}</td>
                <td class="num">{r.row}</td>
                <td class="mono">{r.key || '—'}</td>
                <td><span class="badge {ACTION_CLASS[r.action] ?? ''}">{r.action}</span></td>
                <td class="wrap detail">
                  {#each r.errors as e, i (i)}<div class="err">{e}</div>{/each}
                  {#each r.changes as c, i (i)}<div>{c}</div>{/each}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="muted">File khớp hoàn toàn với dữ liệu hiện tại, không có gì để lưu.</p>
    {/if}
  {/if}

  {#snippet footer()}
    {#if result && !saved}
      <span class="muted small">
        {#if totalErrors}Sửa {totalErrors} dòng lỗi trong file rồi chọn lại file{:else if totalChanges}{totalChanges} thay đổi sẽ được lưu{/if}
      </span>
    {/if}
    <button onclick={onClose}>{saved ? 'Đóng' : 'Hủy'}</button>
    {#if !saved}
      <button class="primary" disabled={busy || !result || totalErrors > 0 || totalChanges === 0} onclick={save}>
        {busy && result ? 'Đang lưu…' : `Lưu ${totalChanges || ''} thay đổi`}
      </button>
    {/if}
  {/snippet}
</Modal>

<style>
  .steps {
    margin: 0 0 12px;
    padding-left: 20px;
    display: grid;
    gap: 10px;
  }

  .steps li {
    display: list-item;
  }

  .btn {
    display: inline-flex;
    align-items: center;
    min-height: 32px;
    padding: 4px 12px;
    margin: 0 4px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    color: var(--text);
    text-decoration: none;
    cursor: pointer;
  }

  .btn:hover {
    background: var(--surface-2);
  }

  .btn.primary {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
    font-weight: 600;
  }

  .small {
    font-size: 12px;
  }

  .check.allow {
    display: flex;
    align-items: flex-start;
    margin: 0 0 12px;
  }

  .check.allow input {
    margin-top: 3px;
  }

  .sum {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 24px;
    margin: 12px 0;
  }

  .ok-box,
  .warn-box {
    border-radius: var(--radius);
    padding: 10px 12px;
    margin: 8px 0;
  }

  .ok-box {
    background: var(--accent-soft);
  }

  .warn-box {
    background: var(--warn-soft);
    color: var(--warn);
  }

  .check {
    display: inline-flex;
    gap: 6px;
    align-items: center;
    margin: 4px 0 8px;
  }

  .rows {
    max-height: 46vh;
  }

  .detail {
    max-width: 560px;
    font-size: 13px;
  }

  .err {
    color: var(--danger);
  }
</style>
