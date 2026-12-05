<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import Modal from '../Modal.svelte';

  /** Backup DB lên S3 (MinIO): cấu hình, lịch tự động, danh sách, tải về, restore từng bản. Chỉ Quản trị. */

  const KIND = { auto: 'Tự động', manual: 'Thủ công', 'pre-restore': 'Trước restore', cli: 'Dòng lệnh' };

  let status = $state(null);
  let form = $state(null);
  let list = $state([]);
  let listError = $state('');
  let listLoading = $state(false);
  let error = $state('');
  let notice = $state('');
  let busy = $state(''); // '' | save | test | run | delete:<key>
  let confirmDelete = $state('');
  let restoring = $state(null); // bản đang chuẩn bị restore
  let restoreText = $state('');
  let restoreError = $state('');
  let restoreDone = $state(null);

  const fromEnv = $derived(new Set(status?.config.fromEnv ?? []));

  async function loadStatus() {
    try {
      status = await api('/api/backup');
      const c = status.config;
      form = {
        endpoint: c.endpoint,
        useSSL: c.useSSL,
        bucket: c.bucket,
        prefix: c.prefix,
        region: c.region,
        accessKey: c.accessKey,
        secretKey: '',
        clearSecret: false,
        scheduleEnabled: c.scheduleEnabled,
        scheduleTime: c.scheduleTime,
        retention: c.retention,
      };
      error = '';
    } catch (err) {
      error = err.message;
    }
  }

  async function loadList() {
    if (!status?.config.ready) {
      list = [];
      return;
    }
    listLoading = true;
    try {
      list = await api('/api/backup/list');
      listError = '';
    } catch (err) {
      listError = err.message;
    } finally {
      listLoading = false;
    }
  }

  onMount(async () => {
    await loadStatus();
    await loadList();
  });

  async function run(kind, fn) {
    busy = kind;
    error = '';
    notice = '';
    try {
      await fn();
    } catch (err) {
      error = err.message;
    } finally {
      busy = '';
    }
  }

  const save = () =>
    run('save', async () => {
      await api('/api/backup/config', { method: 'PUT', body: { ...form, retention: Number(form.retention) } });
      await loadStatus();
      await loadList();
      notice = 'Đã lưu cấu hình backup';
    });

  const test = () =>
    run('test', async () => {
      const r = await api('/api/backup/test', { method: 'POST' });
      notice = r.message;
    });

  const backupNow = () =>
    run('run', async () => {
      const b = await api('/api/backup/run', { method: 'POST' });
      notice = `Đã backup: ${b.name}`;
      await loadStatus();
      await loadList();
    });

  const remove = (b) =>
    run('delete:' + b.key, async () => {
      await api('/api/backup/delete', { method: 'POST', body: { key: b.key } });
      confirmDelete = '';
      notice = `Đã xóa ${b.name}`;
      await loadList();
    });


  // Tick chọn bản backup để tải về nhiều file một lần.
  let picked = $state([]); // key đã chọn
  $effect(() => {
    const keys = new Set(list.map((b) => b.key));
    if (picked.some((k) => !keys.has(k))) picked = picked.filter((k) => keys.has(k));
  });
  const allPicked = $derived(list.length > 0 && picked.length === list.length);
  function togglePick(key) {
    picked = picked.includes(key) ? picked.filter((k) => k !== key) : [...picked, key];
  }
  function togglePickAll() {
    picked = allPicked ? [] : list.map((b) => b.key);
  }

  /** Tải lần lượt các bản đã chọn (trình duyệt có thể hỏi cho phép tải nhiều file). */
  async function downloadPicked() {
    const keys = [...picked];
    for (const k of keys) {
      const a = document.createElement('a');
      a.href = `/api/backup/download?key=${encodeURIComponent(k)}`;
      a.download = '';
      document.body.appendChild(a);
      a.click();
      a.remove();
      await new Promise((r) => setTimeout(r, 600));
    }
    notice = `Đã gửi lệnh tải ${keys.length} bản backup`;
  }

  // Restore từ file DB trên máy (VD bản đã tải về từ S3).
  let uploadFile = $state(null);
  let uploadSum = $state('');
  function pickUpload(e) {
    uploadFile = e.currentTarget.files?.[0] ?? null;
  }
  function openUploadRestore() {
    restoring = { upload: true, name: uploadFile.name, size: uploadFile.size, file: uploadFile, sha256: uploadSum.trim() };
    restoreText = '';
    restoreError = '';
    restoreDone = null;
  }

  async function restoreUpload() {
    const res = await fetch('/api/backup/restore-upload', {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        'Content-Type': 'application/octet-stream',
        'X-Servermngt-Confirm': restoreText.trim(),
        'X-File-Name': encodeURIComponent(restoring.name),
        ...(restoring.sha256 ? { 'X-Checksum-SHA256': restoring.sha256 } : {}),
      },
      body: restoring.file,
    });
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new Error(data?.error ?? `Lỗi ${res.status}`);
    return data;
  }
  async function doRestore() {
    busy = 'restore';
    restoreError = '';
    try {
      restoreDone = restoring.upload
        ? await restoreUpload()
        : await api('/api/backup/restore', {
            method: 'POST',
            body: { key: restoring.key, confirm: restoreText.trim() },
            silent401: true,
          });
    } catch (err) {
      restoreError = err.message;
    } finally {
      busy = '';
    }
  }

  function openRestore(b) {
    restoring = b;
    restoreText = '';
    restoreError = '';
    restoreDone = null;
  }

  function fmtSize(n) {
    if (n >= 1 << 20) return (n / (1 << 20)).toLocaleString('vi-VN', { maximumFractionDigits: 1 }) + ' MB';
    return Math.max(1, Math.round(n / 1024)).toLocaleString('vi-VN') + ' KB';
  }

  function fmtAt(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    const p = (n) => String(n).padStart(2, '0');
    return `${p(d.getDate())}/${p(d.getMonth() + 1)}/${d.getFullYear()} ${p(d.getHours())}:${p(d.getMinutes())}`;
  }
</script>

{#snippet envBadge(field)}
  {#if fromEnv.has(field)}<span class="badge accent" title="Lấy từ biến môi trường, không sửa được ở đây">env</span>{/if}
{/snippet}

{#if error}<div class="error-box" role="alert">{error}</div>{/if}
{#if notice}<div class="ok-box" role="status">{notice}</div>{/if}

{#if form}
  <section class="card">
    <h2>Kết nối S3 (MinIO)</h2>
    <p class="muted small">
      Bucket phải được tạo sẵn trên MinIO. Access key cần quyền đọc, ghi, liệt kê và xóa trong bucket.
      Secret key không bao giờ hiển thị lại.
    </p>
    <div class="form">
      <label>
        <span>Endpoint {@render envBadge('endpoint')}</span>
        <input bind:value={form.endpoint} placeholder="minio.noi-bo:9000" disabled={fromEnv.has('endpoint')} />
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={form.useSSL} disabled={fromEnv.has('useSSL')} /> Dùng HTTPS {@render envBadge('useSSL')}
      </label>
      <label>
        <span>Bucket {@render envBadge('bucket')}</span>
        <input bind:value={form.bucket} placeholder="servermngt-backup" disabled={fromEnv.has('bucket')} />
      </label>
      <label>
        <span>Thư mục trong bucket {@render envBadge('prefix')}</span>
        <input bind:value={form.prefix} placeholder="servermngt/" disabled={fromEnv.has('prefix')} />
      </label>
      <label>
        <span>Region {@render envBadge('region')}</span>
        <input bind:value={form.region} placeholder="(để trống với MinIO)" disabled={fromEnv.has('region')} />
      </label>
      <label>
        <span>Access key {@render envBadge('accessKey')}</span>
        <input bind:value={form.accessKey} autocomplete="off" disabled={fromEnv.has('accessKey')} />
      </label>
      <label>
        <span>Secret key {@render envBadge('secretKey')}</span>
        <input
          type="password"
          bind:value={form.secretKey}
          autocomplete="new-password"
          placeholder={status.config.hasSecret ? 'Đã lưu — để trống nếu giữ nguyên' : 'Chưa có'}
          disabled={fromEnv.has('secretKey') || form.clearSecret}
        />
      </label>
      {#if status.config.hasSecret && !fromEnv.has('secretKey')}
        <label class="check"><input type="checkbox" bind:checked={form.clearSecret} /> Xóa secret key đã lưu</label>
      {/if}
    </div>

    <h2 class="mt">Lịch tự động</h2>
    <div class="form">
      <label class="check"><input type="checkbox" bind:checked={form.scheduleEnabled} /> Backup tự động hằng ngày</label>
      <label>
        <span>Giờ chạy ({status.config.timezone}, giờ máy chủ)</span>
        <input type="time" bind:value={form.scheduleTime} disabled={!form.scheduleEnabled} />
      </label>
      <label>
        <span>Giữ lại bao nhiêu bản tự động</span>
        <input type="number" min="0" max="3650" bind:value={form.retention} />
      </label>
    </div>
    <p class="muted small">
      Bản cũ hơn số bản giữ lại sẽ bị xóa sau mỗi lần backup tự động (0 = không xóa). Bản thủ công và bản "trước restore" không bị xóa tự động.
      {#if status.nextRun}Lần chạy tới: <b>{fmtAt(status.nextRun)}</b>.{/if}
    </p>

    <div class="buttons">
      <button class="primary" disabled={busy !== ''} onclick={save}>{busy === 'save' ? 'Đang lưu…' : 'Lưu cấu hình'}</button>
      <button disabled={busy !== '' || !status.config.ready} onclick={test} title="Dùng cấu hình đã lưu">
        {busy === 'test' ? 'Đang kiểm tra…' : 'Kiểm tra kết nối'}
      </button>
    </div>
  </section>

  <section class="card">
    <div class="head">
      <h2>Bản backup</h2>
      <button class="primary" disabled={busy !== '' || !status.config.ready} onclick={backupNow}>
        {busy === 'run' ? 'Đang backup…' : 'Backup ngay'}
      </button>
      <button disabled={listLoading || !status.config.ready} onclick={loadList}>Tải lại</button>
      {#if picked.length}
        <button class="primary" onclick={downloadPicked}>Tải về {picked.length} bản đã chọn</button>
        <button onclick={() => (picked = [])}>Bỏ chọn</button>
      {/if}
    </div>
    {#if status.last}
      <p class:err={!status.last.ok} class="small">
        Lần gần nhất ({KIND[status.last.kind] ?? status.last.kind}) lúc {fmtAt(status.last.at)}:
        {status.last.ok ? 'thành công' : `LỖI — ${status.last.error}`}
      </p>
    {/if}

    {#if !status.config.ready}
      <p class="muted">Điền và lưu cấu hình S3 ở trên để bắt đầu backup.</p>
    {:else if listError}
      <div class="error-box" role="alert">{listError}</div>
    {:else}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th class="sel">
                <input type="checkbox" aria-label="Chọn tất cả bản backup" checked={allPicked} indeterminate={picked.length > 0 && !allPicked} onchange={togglePickAll} disabled={!list.length} />
              </th>
              <th>Thời gian</th>
              <th>Loại</th>
              <th>Người tạo</th>
              <th class="num">Dung lượng</th>
              <th>SHA-256</th>
              <th>File</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {#if listLoading}
              <tr><td colspan="8" class="empty">Đang tải…</td></tr>
            {:else if list.length === 0}
              <tr><td colspan="8" class="empty">Chưa có bản backup nào</td></tr>
            {:else}
              {#each list as b (b.key)}
                <tr class:picked={picked.includes(b.key)}>
                  <td class="sel">
                    <input type="checkbox" aria-label="Chọn {b.name}" checked={picked.includes(b.key)} onchange={() => togglePick(b.key)} />
                  </td>
                  <td>{fmtAt(b.at)}</td>
                  <td><span class="badge" class:accent={b.kind === 'manual'}>{KIND[b.kind] ?? (b.kind || '—')}</span></td>
                  <td>{b.actor || '—'}</td>
                  <td class="num">{fmtSize(b.size)}</td>
                  <td class="mono small" title={b.sha256}>{b.sha256 ? b.sha256.slice(0, 12) + '…' : '—'}</td>
                  <td class="mono small">{b.name}</td>
                  <td class="actions">
                    {#if confirmDelete === b.key}
                      <button class="danger" disabled={busy !== ''} onclick={() => remove(b)}>Xác nhận xóa</button>
                      <button onclick={() => (confirmDelete = '')}>Hủy</button>
                    {:else}
                      <a class="btn" href="/api/backup/download?key={encodeURIComponent(b.key)}" download>Tải về</a>
                      <button disabled={busy !== ''} onclick={() => openRestore(b)}>Restore…</button>
                      <button disabled={busy !== ''} onclick={() => (confirmDelete = b.key)}>Xóa</button>
                    {/if}
                  </td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      </div>
    {/if}
    <p class="muted small">
      Restore từ dòng lệnh (khi app không lên được, dừng app trước): <code>servermngt backups</code> rồi
      <code>servermngt restore -key &lt;file&gt;</code>.
    </p>
  </section>

  <section class="card">
    <h2>Restore từ file trên máy</h2>
    <p class="muted small">
      Chọn file DB đã tải về (từ danh sách trên hoặc bản backup cũ), tải lên và nạp vào hệ thống. File được kiểm tra tính toàn vẹn và
      phiên bản schema trước khi thay.
      {#if status.config.ready}DB hiện tại được backup lên S3 trước khi thay.{:else}Chưa cấu hình S3: DB hiện tại chỉ được giữ lại thành file cạnh file DB.{/if}
    </p>
    <div class="form">
      <label>
        <span>File DB (.db)</span>
        <input type="file" accept=".db,.sqlite,application/octet-stream" onchange={pickUpload} />
      </label>
      <label>
        <span>SHA-256 (không bắt buộc, có thì kiểm)</span>
        <input class="mono" bind:value={uploadSum} maxlength="64" placeholder="64 ký tự hex" />
      </label>
    </div>
    <div class="buttons">
      <button class="danger" disabled={busy !== '' || !uploadFile} onclick={openUploadRestore}>Restore từ file…</button>
      {#if uploadFile}<span class="muted small">{uploadFile.name} · {fmtSize(uploadFile.size)}</span>{/if}
    </div>
  </section>
{/if}

{#if restoring}
  <Modal title="Restore từ bản backup" onClose={() => (restoreDone ? location.reload() : (restoring = null))}>
    {#if restoreDone}
      <p class="ok">Đã restore xong từ <b class="mono">{restoringName(restoreDone.key)}</b>.</p>
      <ul class="small">
        {#if restoreDone.preRestoreKey}
          <li>Dữ liệu ngay trước restore đã được backup thành <span class="mono">{restoringName(restoreDone.preRestoreKey)}</span> — restore bản đó nếu cần quay lại.</li>
        {/if}
        <li>File DB cũ còn giữ cạnh file DB: <span class="mono">{restoreDone.keptFile}</span>.</li>
        {#if restoreDone.migrated.length}<li>Đã nâng cấp schema: {restoreDone.migrated.join(', ')}.</li>{/if}
      </ul>
      <p class="muted small">Phiên đăng nhập có thể không còn trong bản backup: trang sẽ tải lại, đăng nhập lại nếu được hỏi.</p>
    {:else}
      <p>
        {#if restoring.upload}
          Thay <b>toàn bộ dữ liệu</b> hiện tại bằng file tải lên <span class="mono">{restoring.name}</span> ({fmtSize(restoring.size)}).
        {:else}
          Thay <b>toàn bộ dữ liệu</b> hiện tại bằng bản backup lúc <b>{fmtAt(restoring.at)}</b>
          (<span class="mono">{restoring.name}</span>).
        {/if}
      </p>
      <ul class="small">
        <li>Mọi thay đổi sau thời điểm đó sẽ mất khỏi DB đang dùng (vẫn còn trong bản backup "trước restore" được tạo tự động).</li>
        <li>Hệ thống kiểm tra checksum SHA-256 và tính toàn vẹn của file trước khi thay.</li>
        <li>Người đang thao tác sẽ phải chờ vài giây; có thể phải đăng nhập lại.</li>
      </ul>
      <label class="confirm">
        Gõ <code>RESTORE</code> để xác nhận
        <!-- svelte-ignore a11y_autofocus -->
        <input bind:value={restoreText} autocomplete="off" autofocus />
      </label>
      {#if restoreError}<div class="error-box" role="alert">{restoreError}</div>{/if}
    {/if}
    {#snippet footer()}
      {#if restoreDone}
        <button class="primary" onclick={() => location.reload()}>Tải lại trang</button>
      {:else}
        <button onclick={() => (restoring = null)} disabled={busy === 'restore'}>Hủy</button>
        <button class="danger" disabled={busy === 'restore' || restoreText.trim() !== 'RESTORE'} onclick={doRestore}>
          {busy === 'restore' ? 'Đang restore…' : 'Restore'}
        </button>
      {/if}
    {/snippet}
  </Modal>
{/if}

<script module>
  function restoringName(key) {
    return key ? key.split('/').pop() : '';
  }
</script>

<style>
  th.sel,
  td.sel {
    width: 1%;
  }

  tr.picked td {
    background: var(--accent-soft);
  }

  .card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    padding: 14px 16px;
    margin-bottom: 16px;
  }

  h2 {
    margin: 0 0 6px;
    font-size: 15px;
  }

  h2.mt {
    margin-top: 18px;
  }

  .head {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-bottom: 8px;
  }

  .head h2 {
    margin: 0 auto 0 0;
  }

  .form {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
    gap: 12px 16px;
    align-items: end;
    margin: 10px 0;
  }

  .form label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--text-muted);
  }

  .form label.check,
  label.check {
    flex-direction: row;
    align-items: center;
    gap: 6px;
    color: var(--text);
    min-height: 34px;
  }

  .buttons {
    display: flex;
    gap: 8px;
  }

  .small {
    font-size: 12px;
  }

  .ok-box {
    background: var(--accent-soft);
    border-radius: var(--radius);
    padding: 10px 12px;
    margin-bottom: 12px;
  }

  .ok {
    color: var(--ok);
  }

  .err {
    color: var(--danger);
  }

  .error-box {
    margin-bottom: 12px;
  }

  td.actions {
    text-align: right;
  }

  .btn {
    display: inline-flex;
    align-items: center;
    min-height: 34px;
    padding: 6px 12px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
    color: var(--text);
    text-decoration: none;
  }

  .btn:hover {
    background: var(--surface-2);
  }

  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
    font-weight: 600;
  }

  .confirm {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 12px 0;
  }
</style>
