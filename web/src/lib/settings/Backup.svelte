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

  async function doRestore() {
    busy = 'restore';
    restoreError = '';
    try {
      restoreDone = await api('/api/backup/restore', {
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
              <tr><td colspan="7" class="empty">Đang tải…</td></tr>
            {:else if list.length === 0}
              <tr><td colspan="7" class="empty">Chưa có bản backup nào</td></tr>
            {:else}
              {#each list as b (b.key)}
                <tr>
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
{/if}

{#if restoring}
  <Modal title="Restore từ bản backup" onClose={() => (restoreDone ? location.reload() : (restoring = null))}>
    {#if restoreDone}
      <p class="ok">Đã restore xong từ <b class="mono">{restoringName(restoreDone.key)}</b>.</p>
      <ul class="small">
        <li>Dữ liệu ngay trước restore đã được backup thành <span class="mono">{restoringName(restoreDone.preRestoreKey)}</span> — restore bản đó nếu cần quay lại.</li>
        <li>File DB cũ còn giữ cạnh file DB: <span class="mono">{restoreDone.keptFile}</span>.</li>
        {#if restoreDone.migrated.length}<li>Đã nâng cấp schema: {restoreDone.migrated.join(', ')}.</li>{/if}
      </ul>
      <p class="muted small">Phiên đăng nhập có thể không còn trong bản backup: trang sẽ tải lại, đăng nhập lại nếu được hỏi.</p>
    {:else}
      <p>
        Thay <b>toàn bộ dữ liệu</b> hiện tại bằng bản backup lúc <b>{fmtAt(restoring.at)}</b>
        (<span class="mono">{restoring.name}</span>).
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
