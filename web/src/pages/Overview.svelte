<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { formatChange, formatPower, formatTime } from '../lib/text.js';
  import IssuesPopup from '../lib/IssuesPopup.svelte';

  let { user } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');

  let ov = $state(null);
  let backup = $state(null);
  let error = $state('');

  onMount(async () => {
    try {
      ov = await api('/api/overview');
    } catch (err) {
      error = err.message;
    }
    if (isAdmin) {
      api('/api/backup')
        .then((b) => (backup = b))
        .catch(() => {});
    }
  });

  const pct = (n, total) => (total > 0 ? Math.round((n / total) * 100) : 0);
  const fmtA = (a) => a.toLocaleString('vi-VN', { maximumFractionDigits: 1 }) + ' A';

  // Ô thống kê server: số 0 ở ô cảnh báo hiện màu bình thường.
  const tiles = $derived(
    ov
      ? [
          { label: 'Đang lắp đặt', n: ov.servers.installed, tone: 'accent', hint: 'Server có vị trí trong rack' },
          { label: 'Thu hồi', n: ov.servers.retired, tone: '', hint: 'Không chiếm U, không tính công suất' },
          { label: 'Có IP cảnh báo', n: ov.servers.ipWarning, tone: 'warn', hint: 'IP bị gắn cờ sau khi rút dây / đổi cụm' },
          { label: 'Chưa cắm đủ dây', n: ov.servers.notCabled, tone: 'warn', hint: 'Số dây ít hơn số port của model' },
          { label: 'Chưa có IP', n: ov.servers.noIp, tone: 'warn', hint: 'Đang lắp đặt nhưng chưa gán IP nào' },
          { label: 'Serial tạm', n: ov.servers.tempSerial, tone: 'warn', hint: 'Serial bắt đầu bằng TMP-' },
          { label: 'Model thiếu công suất', n: ov.servers.missingPower, tone: 'warn', hint: 'Model chưa có PSU / W / hệ số tải' },
          { label: 'Cần chuẩn hóa', n: ov.issues, tone: 'warn', hint: 'Mục còn tồn từ lần chuyển Excel', href: '#/settings/issues' },
        ]
      : [],
  );

  function backupLine(b) {
    if (!b.config.ready) return { tone: 'warn', text: 'Chưa cấu hình S3 — chưa có backup tự động' };
    if (!b.last) return { tone: 'warn', text: 'Chưa có bản backup nào' };
    const when = formatTime(b.last.at.replace('T', ' ').replace('Z', ''));
    if (!b.last.ok) return { tone: 'danger', text: `Backup lỗi lúc ${when}: ${b.last.error}` };
    return { tone: 'ok', text: `Backup gần nhất ${when}` + (b.config.scheduleEnabled ? '' : ' · lịch tự động đang tắt') };
  }
</script>

<IssuesPopup {user} />

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else if !ov}
  <div class="muted pad">Đang tải…</div>
{:else}
  <section aria-labelledby="h-server">
    <div class="head">
      <h2 id="h-server">Server <span class="muted">{ov.servers.total} tổng</span></h2>
      <a href="#/server">Mở danh sách →</a>
    </div>
    <div class="tiles">
      {#each tiles as t (t.label)}
        <a class="tile {t.n > 0 ? t.tone : ''}" href={t.href ?? '#/server'} title={t.hint}>
          <span class="n">{t.n.toLocaleString('vi-VN')}</span>
          <span class="l">{t.label}</span>
        </a>
      {/each}
    </div>
  </section>

  <div class="grid">
    <section class="card" aria-labelledby="h-rack">
      <div class="head">
        <h2 id="h-rack">Rack & công suất</h2>
        <a href="#/rack">Layout →</a>
      </div>
      <dl class="facts">
        <div><dt>Rack</dt><dd>{ov.racks.total}</dd></div>
        <div><dt>Tổng công suất</dt><dd>{formatPower(ov.racks.powerW)}</dd></div>
        <div><dt>U đã dùng</dt><dd>{ov.racks.uUsed} / {ov.racks.uCount} ({pct(ov.racks.uUsed, ov.racks.uCount)}%)</dd></div>
        <div>
          <dt>Vượt ngưỡng</dt>
          <dd class:danger={ov.racks.over > 0}>{ov.racks.over}</dd>
        </div>
        <div>
          <dt>Sắp vượt (≥ 90%)</dt>
          <dd class:warn={ov.racks.near > 0}>{ov.racks.near}</dd>
        </div>
      </dl>

      {#if ov.watch.length === 0}
        <p class="muted">Không có rack nào vượt hoặc sắp vượt ngưỡng công suất.</p>
      {:else}
        <table class="watch">
          <thead>
            <tr><th>Rack</th><th>Site</th><th class="num">Công suất / ngưỡng</th><th class="num">Dòng</th><th>Mức dùng</th></tr>
          </thead>
          <tbody>
            {#each ov.watch as r (r.id)}
              <tr>
                <td><a href="#/rack/wide/{r.id}" class="mono">{r.label}</a></td>
                <td class="muted">{r.site}</td>
                <td class="num">{formatPower(r.powerW)} / {formatPower(r.powerLimitW)}</td>
                <td class="num">{fmtA(r.currentA)}</td>
                <td>
                  <div class="bar" class:over={r.over} role="img" aria-label="{Math.round(r.ratio * 100)}% ngưỡng">
                    <span style:width="{Math.min(100, r.ratio * 100)}%"></span>
                  </div>
                  <span class="pct" class:danger={r.over} class:warn={!r.over}>{Math.round(r.ratio * 100)}%</span>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </section>

    <section class="card" aria-labelledby="h-ip">
      <div class="head">
        <h2 id="h-ip">IP</h2>
        <a href="#/range">Subnet / Zone →</a>
      </div>
      <dl class="facts">
        <div><dt>Range</dt><dd>{ov.ranges.total}</dd></div>
        <div><dt>Range đang cấp IP</dt><dd>{ov.ranges.assignable}</dd></div>
        <div><dt>IP đã cấp</dt><dd>{ov.ranges.used.toLocaleString('vi-VN')} / {ov.ranges.usable.toLocaleString('vi-VN')}</dd></div>
        <div><dt>IP cảnh báo</dt><dd class:warn={ov.ranges.warnings > 0}>{ov.ranges.warnings}</dd></div>
      </dl>
      <div class="bar big" role="img" aria-label="{pct(ov.ranges.used, ov.ranges.usable)}% IP đã cấp">
        <span style:width="{pct(ov.ranges.used, ov.ranges.usable)}%"></span>
      </div>
      <p class="muted small">{pct(ov.ranges.used, ov.ranges.usable)}% địa chỉ cấp được trên các range gắn cụm switch đã dùng.</p>

      {#if isAdmin && backup}
        {@const b = backupLine(backup)}
        <div class="head sub">
          <h2>Backup</h2>
          <a href="#/settings/backup">Quản lý →</a>
        </div>
        <p class={b.tone}>{b.text}</p>
      {/if}
    </section>
  </div>

  <section class="card" aria-labelledby="h-recent">
    <div class="head">
      <h2 id="h-recent">Thao tác gần đây</h2>
      <a href="#/history">Toàn bộ lịch sử →</a>
    </div>
    {#if ov.recent.length === 0}
      <p class="muted">Chưa có thao tác nào.</p>
    {:else}
      <ul class="recent">
        {#each ov.recent as h (h.id)}
          <li>
            <span class="muted time">{formatTime(h.at)}</span>
            <b>{h.actor}</b>
            <span>{h.action}</span>
            {#if h.objectLabel}
              {#if h.objectType === 'server' && h.objectId}
                <a class="mono" href="#/server/{h.objectId}">{h.objectLabel}</a>
              {:else}
                <span class="mono">{h.objectLabel}</span>
              {/if}
            {/if}
            <span class="muted change">{formatChange(h.new)}</span>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
{/if}

<style>
  .pad {
    padding: 24px;
  }

  section {
    margin-bottom: 16px;
  }

  .card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    padding: 14px 16px;
  }

  .head {
    display: flex;
    align-items: baseline;
    gap: 12px;
    margin-bottom: 10px;
  }

  .head.sub {
    margin-top: 18px;
    padding-top: 12px;
    border-top: 1px solid var(--border);
  }

  .head a {
    margin-left: auto;
    font-size: 13px;
  }

  h2 {
    margin: 0;
    font-size: 15px;
  }

  h2 .muted {
    font-weight: 400;
    font-size: 13px;
  }

  a {
    color: var(--accent);
    text-decoration: none;
  }

  a:hover {
    text-decoration: underline;
  }

  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 10px;
  }

  .tile {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 12px 14px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    color: var(--text);
  }

  .tile:hover {
    text-decoration: none;
    border-color: var(--accent);
  }

  .tile .n {
    font-size: 26px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }

  .tile .l {
    font-size: 13px;
    color: var(--text-muted);
  }

  .tile.accent .n {
    color: var(--accent);
  }

  .tile.warn {
    background: var(--warn-soft);
    border-color: transparent;
  }

  .tile.warn .n,
  .tile.warn .l {
    color: var(--warn);
  }

  .grid {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    gap: 16px;
  }

  @media (max-width: 1100px) {
    .grid {
      grid-template-columns: 1fr;
    }
  }

  .grid .card {
    margin-bottom: 0;
  }

  .grid {
    margin-bottom: 16px;
  }

  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 28px;
    margin: 0 0 12px;
  }

  .facts dt {
    font-size: 12px;
    color: var(--text-muted);
  }

  .facts dd {
    margin: 0;
    font-size: 17px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .danger {
    color: var(--danger);
  }

  .warn {
    color: var(--warn);
  }

  .ok {
    color: var(--ok);
  }

  .watch {
    border: 1px solid var(--border);
    border-radius: 6px;
  }

  .watch th {
    position: static;
  }

  .bar {
    display: inline-block;
    vertical-align: middle;
    width: 120px;
    height: 8px;
    border-radius: 4px;
    background: var(--surface-2);
    overflow: hidden;
  }

  .bar span {
    display: block;
    height: 100%;
    background: var(--warn);
  }

  .bar.over span {
    background: var(--danger);
  }

  .bar.big {
    width: 100%;
    height: 10px;
  }

  .bar.big span {
    background: var(--accent);
  }

  .pct {
    margin-left: 8px;
    font-variant-numeric: tabular-nums;
    font-weight: 600;
  }

  .small {
    font-size: 12px;
  }

  .recent {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  .recent li {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 10px;
    padding: 7px 0;
    border-bottom: 1px solid var(--border);
  }

  .recent li:last-child {
    border-bottom: none;
  }

  .time {
    font-variant-numeric: tabular-nums;
    min-width: 140px;
  }

  .change {
    flex-basis: 100%;
    padding-left: 150px;
    font-size: 13px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
