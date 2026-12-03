<script>
  import { onMount } from 'svelte';
  import { loadLocations, place, setBuilding, setRoom, setSite } from './location.svelte.js';
  import { placeOptions } from './location.js';

  /** Ba ô chọn Site → Building → DC/Hall, mặc định "Tất cả"; lựa chọn dùng chung mọi tab. */
  onMount(loadLocations);

  const opts = $derived(placeOptions(place.rooms, place));
  const num = (v) => (v === '' ? null : Number(v));
</script>

<span class="place" role="group" aria-label="Lọc theo vị trí">
  <select value={place.siteId ?? ''} onchange={(e) => setSite(num(e.currentTarget.value))} aria-label="Site">
    <option value="">Tất cả site</option>
    {#each opts.sites as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
  </select>
  <select value={place.buildingId ?? ''} onchange={(e) => setBuilding(num(e.currentTarget.value))} aria-label="Building">
    <option value="">Tất cả building</option>
    {#each opts.buildings as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
  </select>
  <select value={place.roomId ?? ''} onchange={(e) => setRoom(num(e.currentTarget.value))} aria-label="DC / Hall">
    <option value="">Tất cả DC/Hall</option>
    {#each opts.rooms as r (r.id)}<option value={r.id}>{r.kind} {r.code}</option>{/each}
  </select>
</span>

<style>
  .place {
    display: inline-flex;
    gap: 6px;
    flex-wrap: wrap;
  }
</style>
