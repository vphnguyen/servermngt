<script>
  import { onMount } from 'svelte';
  import { loadLocations, place, setBuildings, setRooms, setSites } from './location.svelte.js';
  import { placeOptions } from './location.js';
  import MultiSelect from './MultiSelect.svelte';

  /** Ba ô lọc Site → Building → DC/Hall, chọn được nhiều, mặc định "Tất cả"; lựa chọn dùng chung mọi tab. */
  onMount(loadLocations);

  const opts = $derived(placeOptions(place.rooms, place));
</script>

<span class="place" role="group" aria-label="Lọc theo vị trí">
  <MultiSelect
    options={opts.sites.map((s) => ({ value: s.id, label: s.name }))}
    value={place.siteIds}
    allLabel="Tất cả site"
    noun="site"
    ariaLabel="Site"
    onchange={setSites}
  />
  <MultiSelect
    options={opts.buildings.map((b) => ({ value: b.id, label: b.name }))}
    value={place.buildingIds}
    allLabel="Tất cả building"
    noun="building"
    ariaLabel="Building"
    onchange={setBuildings}
  />
  <MultiSelect
    options={opts.rooms.map((r) => ({ value: r.id, label: `${r.kind} ${r.code}` }))}
    value={place.roomIds}
    allLabel="Tất cả DC/Hall"
    noun="DC/Hall"
    ariaLabel="DC / Hall"
    onchange={setRooms}
  />
</span>

<style>
  .place {
    display: inline-flex;
    gap: 6px;
    flex-wrap: wrap;
  }
</style>
