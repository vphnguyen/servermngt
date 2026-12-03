<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { loc } from '../lib/settings.svelte.js';

  /** Sơ đồ lỗ cắm của một switch theo member: trống / đã cắm / không dùng. */
  let { id, user } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');

  const STATES = [
    { id: 'all', label: 'Tất cả' },
    { id: 'free', label: 'Trống' },
    { id: 'used', label: 'Đã cắm' },
    { id: 'unusable', label: 'Không dùng' },
  ];

  let sw = $state(null);
  let ports = $state([]);
  let loading = $state(true);
  let error = $state('');
  let show = $state('all');
  let picked = $state(null); // port đang chọn
  let reason = $state('');
  let busy = $state(false);
  let actionError = $state('');
  let notice = $state('');

  async function load() {
    try {
      const [all, p] = await Promise.all([api('/api/switches'), api(`/api/switches/${id}/ports`)]);
      sw = all.find((s) => s.id === id) ?? null;
      ports = p;
      if (picked) picked = ports.find((x) => x.id === picked.id) ?? null;
      error = sw ? '' : 'Không tìm thấy switch';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const stateOf = (p) => (p.serverId ? 'used' : p.unusable ? 'unusable' : 'free');
  const counts = $derived({
    all: ports.length,
    free: ports.filter((p) => stateOf(p) === 'free').length,
    used: ports.filter((p) => stateOf(p) === 'used').length,
    unusable: ports.filter((p) => stateOf(p) === 'unusable').length,
  });
  const members = $derived([...new Set(ports.map((p) => p.member))].sort((a, b) => a - b));

  function title(p) {
    if (p.serverId) return `${p.name} — ${p.server} (${p.serverPort})`;
    if (p.unusable) return `${p.name} — không dùng${p.unusableReason ? `: ${p.unusableReason}` : ''}`;
    return `${p.name} — trống`;
  }

  function pick(p) {
    if (p.serverId && !isAdmin) {
      location.hash = `#/server/${p.serverId}`;
      return;
    }
    picked = picked?.id === p.id ? null : p;
    reason = p.unusableReason ?? '';
    actionError = '';
  }

  async function setUnusable(on) {
    busy = true;
    actionError = '';
    try {
      await api(`/api/switches/${id}/ports/${picked.id}`, { method: 'PUT', body: { unusable: on, reason: on ? reason : '' } });
      notice = on ? `Đã đánh dấu ${picked.name} không dùng` : `${picked.name} trở lại trống`;
      await load();
    } catch (err) {
      actionError = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<a class="back" href="#/switch">← Danh sách switch</a>

{#if loading}
  <div class="muted">Đang tải…</div>
{:else if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="head">
    <h1 class="mono">{sw.name}</h1>
    {#if sw.nameIsTemp}<span class="badge warn">Tên tạm</span>{/if}
    <span class="muted">
      {sw.kind} · {sw.model}{#if sw.cluster} · cụm <b>{sw.cluster}</b>{/if} · <span class="mono">{loc(sw)}</span>
    </span>
  </div>

  <div class="toolbar">
    <div class="seg" role="radiogroup" aria-label="Lọc lỗ cắm">
      {#each STATES as s (s.id)}
        <button role="radio" aria-checked={show === s.id} class:active={show === s.id} onclick={() => (show = s.id)}>
          {#if s.id !== 'all'}<span class="dot {s.id}"></span>{/if}{s.label} <span class="badge">{counts[s.id]}</span>
        </button>
      {/each}
    </div>
    {#if notice}<span class="ok" role="status">{notice}</span>{/if}
    <span class="count">
      {isAdmin ? 'Bấm một lỗ để xem / đặt "Không dùng".' : 'Bấm lỗ đã cắm để mở server.'}
    </span>
  </div>

  {#if picked}
    <div class="card picked">
      <b class="mono">{picked.name}</b>
      {#if picked.serverId}
        — đang cắm <a class="mono" href="#/server/{picked.serverId}">{picked.server}</a> ({picked.serverPort}).
        <span class="muted">Lỗ đang có dây không đặt "Không dùng" được.</span>
      {:else if picked.unusable}
        — không dùng{#if picked.unusableReason}: {picked.unusableReason}{/if}
        <button disabled={busy} onclick={() => setUnusable(false)}>Bỏ đánh dấu (trở lại trống)</button>
      {:else}
        — trống.
        <input placeholder="Lý do (không bắt buộc), ví dụ: hỏng, dành cho uplink" maxlength="200" bind:value={reason} />
        <button disabled={busy} onclick={() => setUnusable(true)}>Đánh dấu không dùng</button>
      {/if}
      <button class="close" aria-label="Đóng" onclick={() => (picked = null)}>✕</button>
      {#if actionError}<div class="err" role="alert">{actionError}</div>{/if}
    </div>
  {/if}

  {#each members as m (m)}
    {@const list = ports.filter((p) => p.member === m)}
    <section class="card">
      <h2>
        Member {m}
        <span class="muted">
          {list.filter((p) => stateOf(p) === 'free').length} trống · {list.filter((p) => stateOf(p) === 'used').length} đã cắm ·
          {list.filter((p) => stateOf(p) === 'unusable').length} không dùng
        </span>
      </h2>
      <div class="grid">
        {#each list as p (p.id)}
          {@const st = stateOf(p)}
          <button
            class="port {st}"
            class:dim={show !== 'all' && show !== st}
            class:sel={picked?.id === p.id}
            title={title(p)}
            aria-label={title(p)}
            onclick={() => pick(p)}
          >
            <span class="no">{p.portNo}</span>
            {#if p.serverId}<span class="who">{p.server}</span>{:else if p.unusable}<span class="who">✕</span>{/if}
          </button>
        {/each}
      </div>
    </section>
  {/each}

  <p class="muted small">
    Tên lỗ dạng <code>member/0/số</code>; tiền tố <code>xe-</code>/<code>et-</code>/<code>ge-</code> hiển thị theo tốc độ port server đang cắm.
  </p>
{/if}

<style>
  .back {
    display: inline-block;
    margin-bottom: 10px;
    color: var(--accent);
    text-decoration: none;
  }

  .head {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 10px;
    margin-bottom: 12px;
  }

  h1 {
    margin: 0;
    font-size: 20px;
  }

  .seg {
    display: inline-flex;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
  }

  .seg button {
    border: none;
    border-radius: 0;
    display: inline-flex;
    gap: 6px;
    align-items: center;
  }

  .seg button + button {
    border-left: 1px solid var(--border);
  }

  .seg button.active {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }

  .dot {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    display: inline-block;
  }

  .card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    padding: 12px 14px;
    margin-bottom: 12px;
  }

  .picked {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    background: var(--accent-soft);
  }

  .picked input {
    flex: 1 1 260px;
  }

  .picked a {
    color: var(--accent);
  }

  .close {
    margin-left: auto;
    border: none;
    background: none;
  }

  h2 {
    margin: 0 0 10px;
    font-size: 15px;
  }

  h2 .muted {
    font-weight: 400;
    font-size: 13px;
    margin-left: 8px;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(78px, 1fr));
    gap: 6px;
  }

  .port {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    min-height: 46px;
    padding: 4px 6px;
    border-radius: 6px;
    text-align: left;
    overflow: hidden;
  }

  .port .no {
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }

  .port .who {
    font-size: 10.5px;
    font-family: ui-monospace, Consolas, monospace;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 100%;
  }

  .free,
  .dot.free {
    background: var(--surface);
    border: 1px dashed var(--ok);
    color: var(--ok);
  }

  .used,
  .dot.used {
    background: var(--accent-soft);
    border: 1px solid var(--accent);
    color: var(--text);
  }

  .unusable,
  .dot.unusable {
    background: var(--surface-2);
    border: 1px solid var(--border);
    color: var(--text-muted);
  }

  .port.unusable {
    background-image: repeating-linear-gradient(135deg, transparent 0 6px, var(--border) 6px 7px);
  }

  .port.dim {
    opacity: 0.25;
  }

  .port.sel {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }

  .ok {
    color: var(--ok);
  }

  .err {
    color: var(--danger);
    flex-basis: 100%;
  }

  .small {
    font-size: 12px;
  }
</style>
