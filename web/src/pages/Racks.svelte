<script>
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api.js';
  import { loadPref, savePref } from '../lib/columns.js';
  import {
    fitLines,
    formatAmps,
    groupByRow,
    itemKey,
    locations,
    overlappingItems,
    powerLevel,
    rackLayout,
    racksOfRoom,
    RACK_FONTS,
    RACK_SIZES,
    SERVER_FIELDS,
    validFields,
    validFont,
    validSize,
    usedUnits,
  } from '../lib/racks.js';
  import { cable, loc as locText, settings } from '../lib/settings.svelte.js';
  import PlaceFilter from '../lib/PlaceFilter.svelte';
  import { focusRoom, loadLocations, selectedRooms } from '../lib/location.svelte.js';
  import { canOperate, formatPower } from '../lib/text.js';
  import PlaceDialog from '../lib/PlaceDialog.svelte';
  import { itemColorVars } from '../lib/colors.js';
  import { memberKey, wirePaths } from '../lib/wires.js';

  /** @type {{ user: object, mode: 'grid' | 'wide', focusId: number | null }} */
  let { user, mode, focusId = null } = $props();

  const isAdmin = $derived(user?.role === 'Quản trị');

  const PREF_FIELDS = 'servermngt.racks.fields';
  const PREF_HORIZONTAL = 'servermngt.racks.horizontal';
  const PREF_SIZE = 'servermngt.racks.size';
  const PREF_FONT = 'servermngt.racks.font';

  let fields = $state(validFields(loadPref(PREF_FIELDS, null)));
  // Rack view: mặc định mỗi dãy một hàng (xếp dọc); tick "chiều ngang" thì mọi dãy nằm trên một hàng ngang.
  let horizontal = $state(loadPref(PREF_HORIZONTAL, false) === true);
  $effect(() => savePref(PREF_HORIZONTAL, horizontal));

  // Cỡ Rack view: chiều cao 1U và bề rộng rack. Chữ trên server: Auto (theo cỡ) hoặc % chiều cao 1U.
  let size = $state(validSize(loadPref(PREF_SIZE, 'm')));
  let font = $state(validFont(loadPref(PREF_FONT, 'auto')));
  $effect(() => savePref(PREF_SIZE, size));
  $effect(() => savePref(PREF_FONT, font));
  const layout = $derived(rackLayout(size, font));
  const UNIT_PX = $derived(layout.unitPx);
  const LINE_PX = $derived(layout.linePx);

  function toggleField(id) {
    fields = validFields(fields.includes(id) ? fields.filter((f) => f !== id) : [...fields, id]);
    savePref(PREF_FIELDS, fields);
  }

  function fieldValue(it, id) {
    switch (id) {
      case 'location':
        return locText(it);
      case 'serial':
        return it.label;
      case 'group':
        return it.group ?? '';
      default:
        return it[id] ?? '';
    }
  }

  /** Các dòng chữ trên server, vừa với chiều cao của nó. Không chọn gì → hiện serial. */
  function serverLines(it) {
    const lines = fields.map((f) => fieldValue(it, f)).filter(Boolean);
    const max = Math.max(1, Math.floor((it.uHeight * UNIT_PX - 3) / LINE_PX));
    return fitLines(lines.length ? lines : [it.label], max);
  }

  let racks = $state.raw([]);
  let loading = $state(true);
  let error = $state('');

  // Overview: Quản trị ghi đè ngưỡng công suất (W) từng rack. Trống / 0 → về mặc định 4500W.
  let limitEdit = $state(false);
  let limitMsg = $state('');
  let limitErr = $state({}); // rackId → lỗi
  let limitBusy = $state(0);

  async function saveLimit(r, value) {
    const w = value === '' ? 0 : Number(value);
    if (w === r.powerLimitW) return;
    limitBusy = r.id;
    limitErr = { ...limitErr, [r.id]: '' };
    try {
      await api(`/api/racks/${r.id}/power-limit`, { method: 'PUT', body: { limitW: w } });
      racks = await api('/api/racks');
      limitMsg = `Đã đổi ngưỡng rack ${r.code}`;
    } catch (err) {
      limitErr = { ...limitErr, [r.id]: err.message };
    } finally {
      limitBusy = 0;
    }
  }

  onMount(async () => {
    try {
      racks = await api('/api/racks');
      // Mở rack từ Overview mà bộ lọc vị trí đang loại rack đó → chọn đúng DC/Hall của rack.
      const focus = racks.find((r) => r.id === focusId);
      const codes = selectedRooms();
      if (focus && codes && !codes.has(focus.room)) {
        await loadLocations();
        focusRoom(focus.roomId);
      }
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  });

  // Rack view: nhấp đúp ô U trống → thêm server, điền sẵn rack và U (U thấp nhất của server, ví dụ U4 → U4_7 cho model 4U).
  const canAdd = $derived(canOperate(user));
  let adding = $state(null); // { rackId, uStart }
  let addNotice = $state('');

  async function added(res) {
    adding = null;
    addNotice = res?.to ? `Đã thêm server tại ${res.to}` : 'Đã thêm server';
    try {
      racks = await api('/api/racks');
    } catch (err) {
      error = err.message;
    }
  }

  // DC/Hall đang hiện (bộ lọc vị trí dùng chung; Tất cả → lần lượt mọi DC/Hall), mỗi DC/Hall chia theo dãy.
  const roomSet = $derived(selectedRooms());
  const shownRooms = $derived(
    locations(racks)
      .rooms.filter((rm) => !roomSet || roomSet.has(rm.name))
      .map((rm) => ({ ...rm, rows: groupByRow(racksOfRoom(racks, rm.id)) })),
  );
  const roomRacks = $derived(shownRooms.flatMap((rm) => rm.rows.flatMap((g) => g.racks)));

  const overCount = $derived(roomRacks.filter((r) => r.over).length);
  const nearCount = $derived(roomRacks.filter((r) => powerLevel(r) === 'near').length);
  const roomPower = $derived(roomRacks.reduce((s, r) => s + r.powerW, 0));

  onMount(loadLocations);

  // Rack view: cuộn tới rack được chọn từ Overview.
  $effect(() => {
    if (mode !== 'wide' || !focusId || roomRacks.length === 0) return;
    tick().then(() => {
      document.getElementById(`rack-${focusId}`)?.scrollIntoView({ block: 'nearest', inline: 'center' });
    });
  });

  function pct(n, total) {
    return total > 0 ? Math.round((n / total) * 100) : 0;
  }

  const serverCount = (r) => r.items.filter((it) => it.type === 'server').length;

  // Nhãn từng dây của một nhóm dây (định dạng dây theo Settings).
  const linkCables = (it, l) => (l.cables ?? []).map((c) => cable(it, { ...c, switch: l.switch }));

  function itemTitle(it) {
    const lines = [
      it.type === 'server' ? `Server ${it.label}` : `Switch ${it.label}`,
      it.model,
      it.uHeight > 1 ? `U${it.uStart}–U${it.uStart + it.uHeight - 1}` : `U${it.uStart}`,
    ];
    if (it.location) lines.push(`Tọa độ: ${locText(it)}`);
    if (it.group) lines.push(`Nhóm: ${it.group}`);
    if (it.type === 'server') {
      lines.push(`IP: ${it.ip || '—'}`, `IP MGMT: ${it.ipMgmt || '—'}`);
      lines.push(it.powerW != null ? formatPower(it.powerW) : 'Chưa có thông số công suất');
      if (it.links?.length) lines.push('Dây:', ...it.links.flatMap((l) => linkCables(it, l).map((c) => `  ${c}`)));
    }
    return lines.join('\n');
  }

  // Rack view: rê chuột lên server → vẽ dây (gộp theo member switch, loại port, màu port) tới switch tương ứng.
  let wireWrap = $state();
  let hover = $state(null); // { id, wires, missing, w, h, targets: Set<memberKey> }

  function showWires(it, el) {
    if (!wireWrap || !it.links?.length) {
      hover = null;
      return;
    }
    const base = wireWrap.getBoundingClientRect();
    const rel = (r) => ({ x: r.left - base.left, y: r.top - base.top, w: r.width, h: r.height });
    const targets = new Map();
    for (const sw of wireWrap.querySelectorAll('[data-member]')) {
      targets.set(sw.dataset.member, rel(sw.getBoundingClientRect()));
    }
    const { wires, missing } = wirePaths(rel(el.getBoundingClientRect()), it.links, targets);
    hover = {
      id: it.id,
      item: it,
      wires,
      missing,
      w: wireWrap.scrollWidth,
      h: wireWrap.scrollHeight,
      targets: new Set(it.links.map((l) => memberKey(l.switchId, l.memberNo))),
    };
  }

  function hideWires(it) {
    if (hover?.id === it.id) hover = null;
  }

  // Cuộn làm lệch tọa độ đã tính → ẩn dây.
  onMount(() => {
    const off = () => (hover = null);
    window.addEventListener('scroll', off, true);
    window.addEventListener('resize', off);
    return () => {
      window.removeEventListener('scroll', off, true);
      window.removeEventListener('resize', off);
    };
  });
</script>

<div class="toolbar">
  <nav class="tabs" aria-label="Kiểu xem">
    <a href="#/rack" class:active={mode === 'grid'} aria-current={mode === 'grid' ? 'page' : undefined}>Overview</a>
    <a href="#/rack/wide" class:active={mode === 'wide'} aria-current={mode === 'wide' ? 'page' : undefined}>Rack view</a>
  </nav>

  <PlaceFilter />

  {#if mode === 'wide'}
    <fieldset class="fields">
      <legend>Hiện trên server:</legend>
      {#each SERVER_FIELDS as f (f.id)}
        <label><input type="checkbox" checked={fields.includes(f.id)} onchange={() => toggleField(f.id)} />{f.label}</label>
      {/each}
    </fieldset>
  {/if}

  <span class="count">
    {roomRacks.length} rack · {formatPower(roomPower)}
    {#if overCount > 0}<span class="badge danger">{overCount} vượt ngưỡng</span>{/if}
    {#if nearCount > 0}<span class="badge warn">{nearCount} gần ngưỡng</span>{/if}
  </span>

  {#if mode === 'grid' && isAdmin}
    <button class="right" aria-pressed={limitEdit} onclick={() => ((limitEdit = !limitEdit), (limitMsg = ''))} title="Ghi đè ngưỡng công suất (W) của từng rack">
      {limitEdit ? 'Xong' : 'Sửa ngưỡng công suất'}
    </button>
    {#if limitMsg}<span class="ok-msg" role="status">{limitMsg}</span>{/if}
  {/if}
  {#if mode === 'wide'}
    <label class="right compact">
      Cỡ
      <select bind:value={size} aria-label="Cỡ rack">{#each RACK_SIZES as s (s.id)}<option value={s.id}>{s.label}</option>{/each}</select>
    </label>
    <label class="compact" title="Auto: theo cỡ rack. %: cỡ chữ bằng % chiều cao 1U">
      Chữ
      <select bind:value={font} aria-label="Cỡ chữ trên server">{#each RACK_FONTS as f (f.id)}<option value={f.id}>{f.label}</option>{/each}</select>
    </label>
    <label class="stack-toggle" title="Mọi dãy rack nằm trên một hàng ngang, cuộn ngang để xem">
      <input type="checkbox" bind:checked={horizontal} /> Xếp dãy theo chiều ngang
    </label>
  {/if}
</div>

{#snippet powerBar(r)}
  <div class="pbar {powerLevel(r)}" title="{formatPower(r.powerW)} / ngưỡng {formatPower(r.powerLimitW)}">
    <div class="pfill" style:width="{Math.min(100, pct(r.powerW, r.powerLimitW))}%"></div>
  </div>
{/snippet}

{#snippet roomTitle(room)}
  {#if shownRooms.length > 1}
    {@const rr = room.rows.flatMap((g) => g.racks)}
    <h2 class="room-title">
      {room.kind} {room.name}
      <span class="muted small">{rr.length} rack · {formatPower(rr.reduce((s, r) => s + r.powerW, 0))}</span>
      {#if rr.some((r) => r.over)}<span class="badge danger">{rr.filter((r) => r.over).length} vượt ngưỡng</span>{/if}
    </h2>
  {/if}
{/snippet}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else if loading}
  <div class="empty">Đang tải…</div>
{:else if racks.length === 0}
  <div class="empty">Chưa có rack nào</div>
{:else if shownRooms.length === 0}
  <div class="empty">Không có rack nào trong vị trí đang chọn</div>
{:else if mode === 'grid'}
  {#each shownRooms as room (room.id)}
  {@render roomTitle(room)}
  {#each room.rows as g (g.row)}
    {@const over = g.racks.filter((r) => r.over).length}
    <section class="row-section" aria-label="Dãy {g.row || 'khác'}">
      <h2 class="row-title">
        {g.row ? `Dãy ${g.row}` : 'Khác'}
        <span class="muted small">
          {g.racks.length} rack · {formatPower(g.racks.reduce((s, r) => s + r.powerW, 0))}
        </span>
        {#if over > 0}<span class="badge danger">{over} vượt ngưỡng</span>{/if}
      </h2>
  <div class="grid">
    {#each g.racks as r (r.id)}
      {#if limitEdit}
        <div class="tile {powerLevel(r)} editing">
          <div class="tile-head"><span class="code">{r.code}</span></div>
          <div class="metric"><span>{formatPower(r.powerW)}</span></div>
          <label class="limit">
            Ngưỡng (W)
            <input
              type="number"
              min="100"
              max="100000"
              step="100"
              value={r.powerLimitW}
              disabled={limitBusy === r.id}
              placeholder="4500"
              aria-label="Ngưỡng công suất rack {r.code} (W)"
              onchange={(e) => saveLimit(r, e.currentTarget.value)}
            />
          </label>
          {@render powerBar(r)}
          {#if limitErr[r.id]}<div class="lerr" role="alert">{limitErr[r.id]}</div>{/if}
        </div>
      {:else}
      <a class="tile {powerLevel(r)}" href="#/rack/wide/{r.id}" title="Mở rack {r.code} trong Rack view">
        <div class="tile-head">
          <span class="code">{r.code}</span>
          {#if r.over}<span class="badge danger">vượt</span>{/if}
        </div>
        <div class="metric">
          <span class="big">{serverCount(r)}</span>
          <span class="muted">server · trống {Math.max(0, r.uCount - r.uUsed)}U</span>
        </div>
        <div class="metric">
          <span>{formatPower(r.powerW)}</span>
          <span class="muted">· {formatAmps(r.currentA)}</span>
        </div>
        {@render powerBar(r)}
        {#if r.missingPower > 0}
          <div class="muted small" title="Model chưa có thông số PSU, không tính vào công suất">
            {r.missingPower} server chưa có thông số
          </div>
        {/if}
        {#if r.powerLimitW !== 4500}<div class="muted small">ngưỡng {formatPower(r.powerLimitW)}</div>{/if}
      </a>
      {/if}
    {/each}
  </div>
    </section>
  {/each}
  {/each}
{:else}
  <div class="wire-wrap" class:solid={settings.rackSolid} bind:this={wireWrap}>
  {#each shownRooms as room (room.id)}
  {@render roomTitle(room)}
  <div
    class="wide"
    class:stacked={!horizontal}
    style:--u="{UNIT_PX}px"
    style:--rack-w="{layout.rackPx}px"
    style:--font="{layout.fontPx}px"
    style:--line="{LINE_PX}px"
  >
    {#each room.rows as g (g.row)}
    <div class="wide-row" role="group" aria-label="Dãy {g.row || 'khác'}">
      <div class="wide-row-title">{g.row ? `Dãy ${g.row}` : 'Khác'}</div>
      <div class="wide-row-racks">
    {#each g.racks as r (r.id)}
      {@const bad = overlappingItems(r.items)}
      {@const used = usedUnits(r)}
      <section class="rack {powerLevel(r)}" class:focus={r.id === focusId} id="rack-{r.id}" aria-label="Rack {r.code}">
        <header class="rack-head">
          <div class="code">{r.code}</div>
          <div class="small">{formatPower(r.powerW)} · {formatAmps(r.currentA)}</div>
          {@render powerBar(r)}
          <div class="muted small">{r.uUsed}/{r.uCount} U</div>
        </header>
        <div class="rack-body" style:height="{r.uCount * UNIT_PX}px">
          {#each { length: r.uCount } as _, k (k)}
            {@const u = r.uCount - k}
            {#if canAdd && !used.has(u)}
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div
                class="unit free"
                style:top="{k * UNIT_PX}px"
                title="Nhấp đúp để thêm server từ U{u}"
                ondblclick={() => ((adding = { rackId: r.id, uStart: u }), (addNotice = ''))}
              >
                <span>{u}</span>
              </div>
            {:else}
              <div class="unit" style:top="{k * UNIT_PX}px"><span>{u}</span></div>
            {/if}
          {/each}
          {#each r.items as it (itemKey(it))}
            {@const top = (r.uCount - (it.uStart + it.uHeight - 1)) * UNIT_PX}
            {#if it.type === 'server'}
              <a
                class="item server"
                class:bad={bad.has(itemKey(it))}
                class:nopower={it.powerW == null}
                class:colored={!!it.color}
                class:wired={hover?.id === it.id}
                href="#/server/{it.id}"
                style={itemColorVars(it.color)}
                style:top="{top}px"
                style:height="{it.uHeight * UNIT_PX - 1}px"
                title={itemTitle(it)}
                onmouseenter={(e) => showWires(it, e.currentTarget)}
                onmouseleave={() => hideWires(it)}
                onfocus={(e) => showWires(it, e.currentTarget)}
                onblur={() => hideWires(it)}
              >
                {#each serverLines(it) as line, n (n)}<span class="label">{line}</span>{/each}
              </a>
            {:else}
              <div
                class="item switch"
                class:bad={bad.has(itemKey(it))}
                class:colored={!!it.color}
                class:linked={hover?.targets.has(memberKey(it.id, it.memberNo))}
                data-member={memberKey(it.id, it.memberNo)}
                style={itemColorVars(it.color)}
                style:top="{top}px"
                style:height="{it.uHeight * UNIT_PX - 1}px"
                title={itemTitle(it)}
              >
                <span class="label">{it.label}</span>
              </div>
            {/if}
          {/each}
        </div>
        {#if r.noUnit > 0}
          <div class="muted small foot" title="Thiết bị thuộc rack nhưng chưa có vị trí U">{r.noUnit} chưa rõ U</div>
        {/if}
      </section>
    {/each}
      </div>
    </div>
    {/each}
  </div>
  {/each}
  {#if hover}
    <svg class="wires" width={hover.w} height={hover.h} aria-hidden="true">
      {#each hover.wires as w, i (i)}
        <path d={w.d} class="halo" />
        <path d={w.d} stroke={w.color} class="wire" />
        <circle cx={w.x1} cy={w.y1} r="3.5" fill={w.color} />
        <circle cx={w.x2} cy={w.y2} r="3.5" fill={w.color} />
      {/each}
    </svg>
    {#if hover.missing.length}
      <div class="wire-note" role="status">
        Dây tới switch không hiện trong vị trí đang chọn:
        {#each hover.missing.flatMap((l) => linkCables(hover.item, l)) as c, i (i)}<div class="mono">{c}</div>{/each}
      </div>
    {/if}
  {/if}
  </div>
  <div class="legend muted small" class:solid={settings.rackSolid}>
    <span><i class="sw server"></i>Server (bấm để mở)</span>
    <span><i class="sw switch"></i>Switch</span>
    <span><i class="sw bad"></i>Chồng U</span>
    <span><i class="sw glow"></i>Vượt ngưỡng công suất</span>
    <span>Rê chuột lên server để xem dây tới switch (màu theo port ở Model server)</span>
    {#if canAdd}<span>Nhấp đúp ô U trống để thêm server</span>{/if}
    {#if addNotice}<span class="ok" role="status">{addNotice}</span>{/if}
  </div>
{/if}
{#if adding}
  <PlaceDialog mode="create" presetRackId={adding.rackId} presetU={adding.uStart} onClose={() => (adding = null)} onDone={added} />
{/if}

<style>
  .tabs {
    display: inline-flex;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
  }

  .tabs a {
    padding: 6px 12px;
    color: var(--text-muted);
    text-decoration: none;
    background: var(--surface);
  }

  .tabs a + a {
    border-left: 1px solid var(--border);
  }

  .tabs a.active {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }

  .count {
    display: inline-flex;
    gap: 6px;
    align-items: center;
  }

  .small {
    font-size: 12px;
  }

  .empty {
    padding: 32px;
    text-align: center;
    color: var(--text-muted);
  }

  .fields {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 12px;
    margin: 0;
    padding: 4px 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
  }

  .fields legend {
    float: left;
    padding: 0;
    margin-right: 4px;
    color: var(--text-muted);
    font-size: 13px;
  }

  .fields label {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    cursor: pointer;
    font-size: 13px;
  }

  .fields input {
    min-height: auto;
  }

  /* Overview (lưới rack) */
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 10px;
  }

  .tile {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 10px 12px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    color: var(--text);
    text-decoration: none;
  }

  .tile:hover {
    border-color: var(--accent);
  }

  .tile-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .code {
    font-weight: 700;
    font-size: 15px;
  }

  .metric {
    display: flex;
    gap: 6px;
    align-items: baseline;
    font-variant-numeric: tabular-nums;
  }

  .big {
    font-size: 18px;
    font-weight: 600;
  }

  .tile.near,
  .rack.near {
    border-color: var(--warn);
  }

  .tile.over,
  .rack.over {
    border-color: var(--danger);
    box-shadow:
      0 0 0 1px var(--danger),
      0 0 14px 2px color-mix(in srgb, var(--danger) 55%, transparent);
  }

  /* Thanh công suất */
  .pbar {
    height: 6px;
    border-radius: 3px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    overflow: hidden;
  }

  .pfill {
    height: 100%;
    background: var(--ok);
  }

  .pbar.near .pfill {
    background: var(--warn);
  }

  .pbar.over .pfill {
    background: var(--danger);
  }

  .room-title {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 22px 0 10px;
    font-size: 18px;
  }

  .room-title:first-of-type {
    margin-top: 4px;
  }

  .room-title .small {
    font-weight: 400;
  }

  /* Dãy rack trong lưới */
  .row-section + .row-section {
    margin-top: 20px;
  }

  .row-section {
    padding: 10px 12px 12px;
    background: color-mix(in srgb, var(--surface-2) 60%, transparent);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .row-title {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0 0 10px;
    padding-left: 10px;
    font-size: 16px;
    border-left: 4px solid var(--accent);
  }

  .row-title .small {
    font-weight: 400;
  }

  /* Rack view: các dãy nằm cùng một hàng ngang, cách nhau một khoảng trống; tick "dọc" thì mỗi dãy một hàng */
  .wide {
    display: flex;
    align-items: stretch;
    overflow-x: auto;
    padding: 6px 6px 14px;
  }

  .wide-row {
    flex: 0 0 auto;
  }

  /* lối đi giữa hai dãy: khoảng trống + vạch đứt ở giữa */
  .wide-row + .wide-row {
    margin-left: 32px;
    padding-left: 32px;
    border-left: 2px dashed var(--text-muted);
  }

  .wide-row-title {
    font-size: 16px;
    font-weight: 700;
    margin-bottom: 8px;
    padding-left: 10px;
    border-left: 4px solid var(--accent);
  }

  .wide-row-racks {
    display: flex;
    gap: 14px;
    align-items: flex-start;
  }

  /* Xếp dọc: mỗi dãy một hàng như Overview; rack trong dãy tự xuống dòng */
  .wide.stacked {
    flex-direction: column;
    overflow-x: visible;
  }

  .wide.stacked .wide-row + .wide-row {
    margin-left: 0;
    padding-left: 0;
    border-left: none;
    margin-top: 24px;
    padding-top: 20px;
    border-top: 2px dashed var(--text-muted);
  }

  .wide.stacked .wide-row-racks {
    flex-wrap: wrap;
    row-gap: 18px;
  }

  .stack-toggle {
    display: flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    white-space: nowrap;
  }

  .stack-toggle input {
    min-height: auto;
  }

  .right {
    margin-left: auto;
  }

  .compact {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
    color: var(--text-muted);
  }

  .ok-msg {
    color: var(--ok);
  }

  .tile.editing {
    border-style: dashed;
  }

  .limit {
    display: grid;
    gap: 2px;
    font-size: 12px;
    color: var(--text-muted);
  }

  .limit input {
    width: 100%;
  }

  .lerr {
    font-size: 12px;
    color: var(--danger);
  }

  .rack {
    flex: 0 0 auto;
    width: var(--rack-w, 196px);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 8px;
  }

  .rack.focus {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }

  .rack-head {
    display: flex;
    flex-direction: column;
    gap: 3px;
    margin-bottom: 8px;
  }

  .rack-body {
    position: relative;
    margin-left: 22px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    border-radius: 3px;
  }

  .unit {
    position: absolute;
    left: -22px;
    right: 0;
    height: var(--u);
    border-bottom: 1px dashed color-mix(in srgb, var(--border) 60%, transparent);
  }

  .unit.free {
    cursor: copy;
  }

  .unit.free:hover {
    background: var(--accent-soft);
    outline: 1px dashed var(--accent);
    outline-offset: -1px;
  }

  .unit.free:hover::after {
    content: '+';
    position: absolute;
    right: 4px;
    top: 0;
    line-height: var(--u);
    font-size: 11px;
    font-weight: 600;
    color: var(--accent);
  }

  .unit.free:hover span {
    color: var(--accent);
    font-weight: 600;
  }

  .ok {
    color: var(--ok);
  }

  .unit span {
    display: inline-block;
    width: 18px;
    text-align: right;
    font-size: 9px;
    line-height: var(--u);
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
  }

  .item {
    position: absolute;
    left: 1px;
    right: 1px;
    display: flex;
    flex-direction: column;
    justify-content: center;
    align-items: stretch;
    padding: 0 5px;
    border-radius: 3px;
    font-size: var(--font, 10px);
    line-height: var(--line, 11px);
    overflow: hidden;
    text-decoration: none;
    border: 1px solid transparent;
  }

  .item .label {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .item.server {
    background: var(--accent-soft);
    border-color: color-mix(in srgb, var(--accent) 45%, transparent);
    color: var(--text);
  }

  .item.server:hover {
    background: var(--accent);
    color: var(--accent-text);
  }

  .item.server.nopower {
    border-style: dashed;
  }

  .item.switch {
    background: color-mix(in srgb, var(--text-muted) 22%, var(--surface));
    border-color: color-mix(in srgb, var(--text-muted) 50%, transparent);
    color: var(--text);
  }

  /* Màu theo model (Settings → Model server / Model switch) */
  .item.colored {
    background: color-mix(in srgb, var(--c) 30%, var(--surface));
    border-color: color-mix(in srgb, var(--c) 75%, transparent);
    color: var(--text);
  }

  .item.server.colored:hover,
  .item.server.colored.wired {
    background: var(--c);
    color: var(--c-text);
  }

  .item.server.wired {
    z-index: 2;
    box-shadow: 0 0 0 2px var(--text);
  }

  .item.switch.linked {
    z-index: 2;
    box-shadow:
      0 0 0 2px var(--text),
      0 0 10px 2px color-mix(in srgb, var(--accent) 60%, transparent);
  }

  /* Settings → Chung "tô thiết bị màu đậm": tô đặc như nút bấm */
  .solid .item.server {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }

  .solid .item.switch {
    background: #475569;
    border-color: #475569;
    color: #ffffff;
  }

  .solid .item.colored {
    background: var(--c);
    border-color: color-mix(in srgb, var(--c) 80%, #000);
    color: var(--c-text);
  }

  .solid .item.server:hover,
  .solid .item.server.wired {
    background: color-mix(in srgb, var(--c, var(--accent)) 80%, #000);
    color: #ffffff;
  }

  .wire-wrap.solid .item.bad {
    background: var(--danger);
    border-color: var(--danger);
    color: #ffffff;
  }

  .legend.solid .sw.server {
    background: var(--accent);
  }

  .legend.solid .sw.switch {
    background: #475569;
  }

  /* Dây khi rê chuột lên server */
  .wire-wrap {
    position: relative;
  }

  .wires {
    position: absolute;
    left: 0;
    top: 0;
    z-index: 20;
    pointer-events: none;
    overflow: hidden;
  }

  .wires path {
    fill: none;
    stroke-linecap: round;
  }

  .wires .halo {
    stroke: var(--surface);
    stroke-width: 6;
    opacity: 0.85;
  }

  .wires .wire {
    stroke-width: 3;
  }

  .wire-note {
    position: fixed;
    right: 16px;
    bottom: 16px;
    z-index: 40;
    max-width: 420px;
    padding: 8px 12px;
    font-size: 12px;
    background: var(--surface);
    border: 1px solid var(--warn);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    pointer-events: none;
  }

  .item.bad {
    border: 1px solid var(--danger);
    background: var(--danger-soft);
    color: var(--danger);
    opacity: 0.9;
  }

  .foot {
    margin-top: 6px;
  }

  .legend {
    display: flex;
    gap: 16px;
    margin-top: 6px;
  }

  .legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .sw {
    display: inline-block;
    width: 14px;
    height: 10px;
    border-radius: 2px;
  }

  .sw.server {
    background: var(--accent-soft);
    border: 1px solid var(--accent);
  }

  .sw.switch {
    background: color-mix(in srgb, var(--text-muted) 22%, var(--surface));
    border: 1px solid var(--text-muted);
  }

  .sw.bad {
    background: var(--danger-soft);
    border: 1px solid var(--danger);
  }

  .sw.glow {
    border: 1px solid var(--danger);
    box-shadow: 0 0 6px 1px var(--danger);
  }
</style>
