<script>
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api.js';
  import { cable, loc } from '../lib/settings.svelte.js';
  import { clusterMates, portRows } from '../lib/switches.js';

  /**
   * Sơ đồ lỗ cắm của mọi switch cùng cụm với switch `id` (switch chưa có cụm: chỉ nó), theo member:
   * trống / đã cắm / không dùng. Port xếp thành "hàng port" của model (mặc định 2), xếp ngang trái → phải rồi xuống hàng.
   */
  let { id, user } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');

  const STATES = [
    { id: 'all', label: 'Tất cả' },
    { id: 'free', label: 'Trống' },
    { id: 'used', label: 'Đã cắm' },
    { id: 'unusable', label: 'Không dùng' },
  ];

  let list = $state([]); // switch trong cụm
  let portsBy = $state({}); // switch id → port
  let loading = $state(true);
  let error = $state('');
  let show = $state('all');
  let picked = $state(null); // { sw, port }
  let reason = $state('');
  let busy = $state(false);
  let actionError = $state('');
  let notice = $state('');

  async function load() {
    try {
      const all = await api('/api/switches');
      const mates = clusterMates(all, id);
      const ports = await Promise.all(mates.map((s) => api(`/api/switches/${s.id}/ports`)));
      list = mates;
      portsBy = Object.fromEntries(mates.map((s, i) => [s.id, ports[i]]));
      if (picked) {
        const p = portsBy[picked.sw.id]?.find((x) => x.id === picked.port.id);
        picked = p ? { sw: picked.sw, port: p } : null;
      }
      error = mates.length ? '' : 'Không tìm thấy switch';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(async () => {
    await load();
    if (list.length > 1) {
      await tick();
      document.getElementById(`sw-${id}`)?.scrollIntoView({ block: 'start' });
    }
  });

  const sw = $derived(list.find((s) => s.id === id) ?? null);
  const allPorts = $derived(list.flatMap((s) => portsBy[s.id] ?? []));
  const stateOf = (p) => (p.serverId ? 'used' : p.unusable ? 'unusable' : 'free');
  const countOf = (ports, st) => ports.filter((p) => stateOf(p) === st).length;
  const counts = $derived({
    all: allPorts.length,
    free: countOf(allPorts, 'free'),
    used: countOf(allPorts, 'used'),
    unusable: countOf(allPorts, 'unusable'),
  });
  const membersOf = (ports) => [...new Set(ports.map((p) => p.member))].sort((a, b) => a - b);

  // Dây đang cắm vào lỗ p của switch s (định dạng dây theo Settings).
  const cableOf = (s, p) =>
    cable(
      { serial: p.server, room: p.serverRoom, buildingName: p.serverBuildingName, location: p.serverLocation, locationShort: p.serverLocationShort },
      { ...p, name: p.serverPort, switch: s.name, switchPort: p.name },
    );

  function title(s, p) {
    if (p.serverId) return `${s.name} ${p.name} — server ${p.server}
${cableOf(s, p)}`;
    if (p.unusable) return `${s.name} ${p.name} — không dùng${p.unusableReason ? `: ${p.unusableReason}` : ''}`;
    return `${s.name} ${p.name} — trống`;
  }

  function pick(s, p) {
    if (p.serverId && !isAdmin) {
      location.hash = `#/server/${p.serverId}`;
      return;
    }
    picked = picked?.port.id === p.id ? null : { sw: s, port: p };
    reason = p.unusableReason ?? '';
    actionError = '';
  }

  async function setUnusable(on) {
    busy = true;
    actionError = '';
    const { sw: s, port } = picked;
    try {
      await api(`/api/switches/${s.id}/ports/${port.id}`, { method: 'PUT', body: { unusable: on, reason: on ? reason : '' } });
      notice = on ? `Đã đánh dấu ${s.name} ${port.name} không dùng` : `${s.name} ${port.name} trở lại trống`;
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
    {#if sw?.cluster}
      <h1>Cụm {sw.cluster}</h1>
      <span class="muted">{list.length} switch · mở từ <span class="mono">{sw.name}</span></span>
    {:else}
      <h1 class="mono">{sw.name}</h1>
      <span class="muted">chưa thuộc cụm</span>
    {/if}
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
      <b class="mono">{picked.sw.name} {picked.port.name}</b>
      {#if picked.port.serverId}
        — đang cắm <a class="mono" href="#/server/{picked.port.serverId}">{picked.port.server}</a>: <span class="mono">{cableOf(picked.sw, picked.port)}</span>.
        <span class="muted">Lỗ đang có dây không đặt "Không dùng" được.</span>
      {:else if picked.port.unusable}
        — không dùng{#if picked.port.unusableReason}: {picked.port.unusableReason}{/if}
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

  {#each list as s (s.id)}
    {@const ports = portsBy[s.id] ?? []}
    {@const rowsN = portRows(s)}
    <section class="switch" class:current={s.id === id && list.length > 1} id="sw-{s.id}" aria-label="Switch {s.name}">
      <div class="sw-head">
        <h2 class="mono">{s.name}</h2>
        {#if s.nameIsTemp}<span class="badge warn">Tên tạm</span>{/if}
        {#if s.portType}<span class="badge">{s.portType}</span>{/if}
        <span class="muted">
          {s.model} · <span class="mono">{loc(s)}</span> ·
          {countOf(ports, 'free')} trống · {countOf(ports, 'used')} đã cắm · {countOf(ports, 'unusable')} không dùng
        </span>
      </div>
      {#each membersOf(ports) as m (m)}
        {@const mp = ports.filter((p) => p.member === m).sort((a, b) => a.portNo - b.portNo)}
        <div class="card">
          {#if s.memberCount > 1}<h3>Member {m}</h3>{/if}
          <div class="face">
            <div class="grid" style:grid-template-columns="repeat({Math.max(1, Math.ceil(mp.length / rowsN))}, 64px)">
              {#each mp as p (p.id)}
                {@const st = stateOf(p)}
                <button
                  class="port {st}"
                  class:dim={show !== 'all' && show !== st}
                  class:sel={picked?.port.id === p.id}
                  title={title(s, p)}
                  aria-label={title(s, p)}
                  onclick={() => pick(s, p)}
                >
                  <span class="no">{p.portNo}</span>
                  {#if p.serverId}<span class="who">{p.server}</span>{:else if p.unusable}<span class="who">✕</span>{/if}
                </button>
              {/each}
            </div>
          </div>
        </div>
      {/each}
    </section>
  {/each}

  <p class="muted small">
    Tên lỗ dạng <code>member/0/số</code>; tiền tố <code>xe-</code>/<code>et-</code>/<code>ge-</code> hiển thị theo tốc độ port server đang cắm.
    Số hàng port đặt ở Settings → Model switch.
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
    margin: 0;
    font-size: 15px;
  }

  h3 {
    margin: 0 0 8px;
    font-size: 13px;
  }

  .switch {
    margin-bottom: 18px;
    scroll-margin-top: 12px;
  }

  .sw-head {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: 8px;
  }

  .switch.current .sw-head h2 {
    color: var(--accent);
  }

  .switch.current > .card {
    border-color: var(--accent);
  }

  /* Mặt switch: luôn <hàng port> hàng; port xếp ngang trái → phải rồi xuống hàng
     (48 port, 2 hàng: 0…23 trên, 24…47 dưới). Rộng thì cuộn ngang. */
  .face {
    overflow-x: auto;
  }

  .grid {
    display: grid;
    grid-auto-flow: row;
    gap: 4px;
    width: max-content;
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
