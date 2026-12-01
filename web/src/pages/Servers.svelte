<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { formatPower, matches, naturalCompare } from '../lib/text.js';

  const SEARCH_FIELDS = ['serial', 'group', 'model', 'location', 'note', 'ipText', 'switchText'];

  let rows = $state([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let group = $state('');
  let status = $state('active'); // active | retired | all

  onMount(async () => {
    try {
      const data = await api('/api/servers');
      rows = data.map((r) => ({
        ...r,
        dataPorts: r.ports.filter((p) => p.kind !== 'Mgmt'),
        mgmtPorts: r.ports.filter((p) => p.kind === 'Mgmt'),
        dataIPs: r.ips.filter((i) => i.kind === 'Data'),
        mgmtIPs: r.ips.filter((i) => i.kind === 'Mgmt'),
        ipText: r.ips.map((i) => i.address).join(' '),
        switchText: r.ports.map((p) => `${p.switch} ${p.switchPort}`).join(' '),
      }));
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  });

  const groups = $derived([...new Set(rows.map((r) => r.group).filter(Boolean))].sort(naturalCompare));
  const retiredCount = $derived(rows.filter((r) => r.retired).length);

  const visible = $derived(
    rows
      .filter((r) => status === 'all' || (status === 'retired') === r.retired)
      .filter((r) => !group || r.group === group)
      .filter((r) => matches(r, query, SEARCH_FIELDS))
      .sort((a, b) => naturalCompare(a.location, b.location) || naturalCompare(a.serial, b.serial)),
  );

  const COL_COUNT = 11;

  const totalPower = $derived(visible.reduce((sum, r) => sum + (r.powerW ?? 0), 0));
  const missingPower = $derived(visible.filter((r) => !r.retired && r.powerW == null).length);

  function open(id) {
    location.hash = `#/server/${id}`;
  }
</script>

<div class="toolbar">
  <input
    class="search"
    type="search"
    placeholder="Tìm serial, nhóm, vị trí, IP, switch, ghi chú…"
    aria-label="Tìm server"
    bind:value={query}
  />
  <select bind:value={group} aria-label="Lọc theo nhóm">
    <option value="">Tất cả nhóm</option>
    {#each groups as g (g)}
      <option value={g}>{g}</option>
    {/each}
  </select>
  <select bind:value={status} aria-label="Lọc theo trạng thái">
    <option value="active">Đang lắp đặt</option>
    <option value="retired">Server thu hồi ({retiredCount})</option>
    <option value="all">Tất cả</option>
  </select>
  <span class="count">
    {visible.length} / {rows.length} server
    {#if totalPower > 0}
      · {formatPower(totalPower)}{missingPower > 0 ? ` (${missingPower} chưa có thông số)` : ''}
    {/if}
  </span>
</div>

{#snippet ipList(list)}
  {#each list as ip (ip.id)}
    <div class="ip">
      <span class="mono">{ip.address}</span>
      {#if ip.warning}<span class="badge warn" title={ip.warning}>⚠</span>{/if}
    </div>
  {/each}
{/snippet}

{#snippet portList(list, showName)}
  {#each list as p (p.modelPortId)}
    <div class="port-line">
      {#if showName}<span class="pname">{p.name}</span><span class="sep">—</span>{/if}
      {#if p.switchPort}
        <span class="sub">{p.switch}</span>
        <span class="mono">{p.switchPort}</span>
      {:else}
        <span class="muted" title="Chưa cắm dây">—</span>
      {/if}
    </div>
  {/each}
{/snippet}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th class="num">STT</th>
          <th>Nhóm</th>
          <th>Vị trí</th>
          <th>Serial</th>
          <th>Model</th>
          <th>Port data</th>
          <th>Port MGMT</th>
          <th>IP</th>
          <th>IP MGMT</th>
          <th class="num">Công suất</th>
          <th>Ghi chú</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan={COL_COUNT} class="empty">Đang tải…</td></tr>
        {:else if visible.length === 0}
          <tr><td colspan={COL_COUNT} class="empty">Không có server nào khớp bộ lọc</td></tr>
        {:else}
          {#each visible as s, i (s.id)}
            <tr class="clickable" onclick={() => open(s.id)}>
              <td class="num muted">{i + 1}</td>
              <td>{s.group ?? ''}</td>
              <td class="mono">
                {#if s.retired}<span class="badge danger">Thu hồi</span>{:else}{s.location}{/if}
              </td>
              <td>
                <a class="mono" href="#/server/{s.id}" onclick={(e) => e.stopPropagation()}>{s.serial}</a>
                {#if s.serialIsTemp}<span class="badge warn" title="Serial tạm, cần cập nhật serial thật">tạm</span>{/if}
              </td>
              <td>{s.model}</td>
              <td class="ports">{@render portList(s.dataPorts, true)}</td>
              <td class="ports">{@render portList(s.mgmtPorts, false)}</td>
              <td>{@render ipList(s.dataIPs)}</td>
              <td>{@render ipList(s.mgmtIPs)}</td>
              <td class="num">
                {#if s.powerW != null}{formatPower(s.powerW)}{:else}<span class="muted" title="Model chưa có số PSU / W / hệ số tải">chưa có</span>{/if}
              </td>
              <td class="wrap">{s.note ?? ''}</td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{/if}

<style>
  tr.clickable {
    cursor: pointer;
  }

  a {
    color: var(--accent);
    text-decoration: none;
  }

  a:hover {
    text-decoration: underline;
  }

  .port-line {
    display: flex;
    align-items: baseline;
    gap: 6px;
    line-height: 1.5;
  }

  .pname {
    min-width: 42px;
    font-weight: 600;
    font-size: 12px;
  }

  .sep {
    color: var(--text-muted);
  }

  .sub {
    font-size: 12px;
    color: var(--text-muted);
  }

  .ip {
    display: flex;
    align-items: center;
    gap: 4px;
    line-height: 1.5;
  }
</style>
