<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { formatPower, matches, naturalCompare } from '../lib/text.js';

  const SEARCH_FIELDS = ['serial', 'name', 'group', 'template', 'location', 'note'];

  let rows = $state([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let group = $state('');
  let status = $state('active'); // active | retired | all

  onMount(async () => {
    try {
      rows = await api('/api/servers');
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

  const totalPower = $derived(visible.reduce((sum, r) => sum + (r.powerW ?? 0), 0));
  const missingPower = $derived(visible.filter((r) => !r.retired && r.powerW == null).length);
</script>

<div class="toolbar">
  <input
    class="search"
    type="search"
    placeholder="Tìm serial, tên, nhóm, vị trí, ghi chú…"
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
          <th class="num">Dây đã cắm</th>
          <th class="num">IP</th>
          <th class="num">Công suất</th>
          <th>Ghi chú</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan="9" class="empty">Đang tải…</td></tr>
        {:else if visible.length === 0}
          <tr><td colspan="9" class="empty">Không có server nào khớp bộ lọc</td></tr>
        {:else}
          {#each visible as s (s.id)}
            <tr>
              <td class="mono">
                {#if s.retired}<span class="badge danger">Thu hồi</span>{:else}{s.location}{/if}
              </td>
              <td>
                <span class="mono">{s.serial}</span>
                {#if s.serialIsTemp}<span class="badge warn" title="Serial tạm, cần cập nhật serial thật">Serial tạm</span>{/if}
              </td>
              <td>{s.name ?? ''}</td>
              <td>{s.group ?? ''}</td>
              <td>{s.template} <span class="muted">· {s.uHeight}U</span></td>
              <td class="num">
                <span class:muted={s.portsConnected === 0}>{s.portsConnected} / {s.portsTotal}</span>
              </td>
              <td class="num">
                {s.ipCount}
                {#if s.ipWarnings > 0}
                  <span class="badge warn" title="IP có cờ cảnh báo (ví dụ: đã rút dây)">⚠ {s.ipWarnings}</span>
                {/if}
              </td>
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
