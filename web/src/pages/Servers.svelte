<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { formatPower, matches, naturalCompare } from '../lib/text.js';

  const SEARCH_FIELDS = ['serial', 'name', 'group', 'template', 'location', 'note', 'ipText', 'switchText'];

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
        portByName: Object.fromEntries(r.ports.map((p) => [p.name, p])),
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

  // Cột port: port data (port0, port1, ...) theo thứ tự tự nhiên, rồi tới port mgmt.
  const dataPorts = $derived(
    [...new Set(visible.flatMap((r) => r.ports.filter((p) => p.kind === 'Data').map((p) => p.name)))].sort(
      naturalCompare,
    ),
  );
  const mgmtPorts = $derived(
    [...new Set(visible.flatMap((r) => r.ports.filter((p) => p.kind === 'Mgmt').map((p) => p.name)))].sort(
      naturalCompare,
    ),
  );
  const portColumns = $derived([...dataPorts, ...mgmtPorts]);
  const colCount = $derived(9 + portColumns.length);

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
    placeholder="Tìm serial, tên, nhóm, vị trí, IP, switch…"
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

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Vị trí</th>
          <th>Serial</th>
          <th>Tên</th>
          <th>Nhóm</th>
          <th>Template</th>
          {#each portColumns as name (name)}
            <th>{name}</th>
          {/each}
          <th>IP</th>
          <th>IP MGMT</th>
          <th class="num">Công suất</th>
          <th>Ghi chú</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan={colCount} class="empty">Đang tải…</td></tr>
        {:else if visible.length === 0}
          <tr><td colspan={colCount} class="empty">Không có server nào khớp bộ lọc</td></tr>
        {:else}
          {#each visible as s (s.id)}
            <tr class="clickable" onclick={() => open(s.id)}>
              <td class="mono">
                {#if s.retired}<span class="badge danger">Thu hồi</span>{:else}{s.location}{/if}
              </td>
              <td>
                <a class="mono" href="#/server/{s.id}" onclick={(e) => e.stopPropagation()}>{s.serial}</a>
                {#if s.serialIsTemp}<span class="badge warn" title="Serial tạm, cần cập nhật serial thật">tạm</span>{/if}
              </td>
              <td>{s.name ?? ''}</td>
              <td>{s.group ?? ''}</td>
              <td>{s.template}</td>
              {#each portColumns as name (name)}
                {@const p = s.portByName[name]}
                <td class="port">
                  {#if !p}
                    <span class="muted"></span>
                  {:else if p.switchPort}
                    <div class="mono">{p.switchPort}</div>
                    <div class="sub" title={p.switch}>{p.switch}</div>
                  {:else}
                    <span class="muted" title="Chưa cắm dây">—</span>
                  {/if}
                </td>
              {/each}
              <td>{@render ipList(s.dataIPs)}</td>
              <td>{@render ipList(s.mgmtIPs)}</td>
              <td class="num">
                {#if s.powerW != null}{formatPower(s.powerW)}{:else}<span class="muted" title="Template chưa có số PSU / W / hệ số tải">chưa có</span>{/if}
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

  td.port {
    line-height: 1.25;
  }

  .sub {
    font-size: 11px;
    color: var(--text-muted);
    max-width: 170px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .ip {
    display: flex;
    align-items: center;
    gap: 4px;
    line-height: 1.5;
  }
</style>
