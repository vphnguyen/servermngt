<script>
  import { naturalCompare } from './text.js';

  /**
   * Chọn vị trí theo phân bậc Site → Building → DC/Hall (quy tắc bắt buộc toàn hệ thống):
   * danh sách building lọc theo site, DC/Hall lọc theo building; đổi cấp trên thì bỏ chọn cấp dưới.
   * Giá trị là chuỗi id ('' = chưa chọn). `depth`: 1 = chỉ site, 2 = tới building, 3 = tới DC/Hall.
   * `sites`: /api/sites (site kèm buildings), `rooms`: DC/Hall có buildingId (/api/locations hoặc /api/rooms).
   * `allLabel`: chữ của lựa chọn trống (VD "Tất cả site" khi làm bộ lọc).
   */
  let {
    sites = [],
    rooms = [],
    siteId = $bindable(''),
    buildingId = $bindable(''),
    roomId = $bindable(''),
    depth = 3,
    allLabel = null,
    onchange,
  } = $props();

  const siteList = $derived([...sites].sort((a, b) => naturalCompare(a.name, b.name)));
  const buildings = $derived(
    [...(sites.find((s) => String(s.id) === siteId)?.buildings ?? [])].sort((a, b) => naturalCompare(a.name, b.name)),
  );
  const roomList = $derived(
    rooms.filter((r) => String(r.buildingId) === buildingId).sort((a, b) => naturalCompare(a.code, b.code)),
  );

  function pickSite(v) {
    siteId = v;
    buildingId = '';
    roomId = '';
    onchange?.();
  }
  function pickBuilding(v) {
    buildingId = v;
    roomId = '';
    onchange?.();
  }
  function pickRoom(v) {
    roomId = v;
    onchange?.();
  }
</script>

<span class="loc-pick">
  <select value={siteId} onchange={(e) => pickSite(e.currentTarget.value)} aria-label="Site">
    <option value="">{allLabel ? `${allLabel} site` : '— Site —'}</option>
    {#each siteList as s (s.id)}<option value={String(s.id)}>{s.name}</option>{/each}
  </select>
  {#if depth >= 2}
    <span class="sep" aria-hidden="true">›</span>
    <select value={buildingId} disabled={!siteId} onchange={(e) => pickBuilding(e.currentTarget.value)} aria-label="Building"
      title={siteId ? undefined : 'Chọn site trước'}>
      <option value="">{allLabel ? `${allLabel} building` : '— Building —'}</option>
      {#each buildings as b (b.id)}<option value={String(b.id)}>{b.label ?? b.name}</option>{/each}
    </select>
  {/if}
  {#if depth >= 3}
    <span class="sep" aria-hidden="true">›</span>
    <select value={roomId} disabled={!buildingId} onchange={(e) => pickRoom(e.currentTarget.value)} aria-label="DC/Hall"
      title={buildingId ? undefined : 'Chọn building trước'}>
      <option value="">{allLabel ? `${allLabel} DC/Hall` : '— DC/Hall —'}</option>
      {#each roomList as r (r.id)}<option value={String(r.id)}>{r.code}</option>{/each}
    </select>
  {/if}
</span>

<style>
  .loc-pick {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    flex-wrap: wrap;
  }
  .sep {
    color: var(--text-muted);
  }
</style>
