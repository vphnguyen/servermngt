<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { matches, naturalCompare } from '../lib/text.js';

  const SEARCH_FIELDS = ['name', 'cluster', 'kind', 'template', 'location'];

  let rows = $state([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let cluster = $state('');

  onMount(async () => {
    try {
      rows = await api('/api/switches');
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  });

  const clusters = $derived([...new Set(rows.map((r) => r.cluster).filter(Boolean))].sort(naturalCompare));

  const visible = $derived(
    rows
      .filter((r) => !cluster || r.cluster === cluster)
      .filter((r) => matches(r, query, SEARCH_FIELDS))
      .sort((a, b) => naturalCompare(a.cluster, b.cluster) || naturalCompare(a.name, b.name)),
  );

  function usage(s) {
    const usable = s.portsTotal - s.portsUnusable;
    return usable > 0 ? s.portsUsed / usable : 0;
  }
</script>

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm tên, cụm, vị trí…" aria-label="Tìm switch" bind:value={query} />
  <select bind:value={cluster} aria-label="Lọc theo cụm">
    <option value="">Tất cả cụm</option>
    {#each clusters as c (c)}
      <option value={c}>Cụm {c}</option>
    {/each}
  </select>
  <span class="count">{visible.length} / {rows.length} switch</span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Tên</th>
          <th>Cụm</th>
          <th>Loại</th>
          <th>Template</th>
          <th>Vị trí</th>
          <th>Port đã cắm</th>
          <th class="num">Không dùng</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan="7" class="empty">Đang tải…</td></tr>
        {:else if visible.length === 0}
          <tr><td colspan="7" class="empty">Không có switch nào khớp bộ lọc</td></tr>
        {:else}
          {#each visible as s (s.id)}
            <tr>
              <td>
                <span class="mono">{s.name}</span>
                {#if s.nameIsTemp}<span class="badge warn" title="Tên tạm, cần cập nhật">Tên tạm</span>{/if}
              </td>
              <td>{s.cluster ?? ''}</td>
              <td>{s.kind}</td>
              <td>{s.template}</td>
              <td class="mono">
                {s.location}
                {#if s.memberCount > 1}<span class="badge" title="Số member">{s.memberCount} member</span>{/if}
              </td>
              <td>
                <div class="usage">
                  <div class="bar" aria-hidden="true">
                    <div class="fill" class:full={usage(s) >= 0.9} style:width="{Math.round(usage(s) * 100)}%"></div>
                  </div>
                  <span class="num">{s.portsUsed} / {s.portsTotal - s.portsUnusable}</span>
                </div>
              </td>
              <td class="num">{s.portsUnusable || ''}</td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .usage {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .bar {
    width: 90px;
    height: 6px;
    border-radius: 3px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    overflow: hidden;
  }

  .fill {
    height: 100%;
    background: var(--accent);
  }

  .fill.full {
    background: var(--warn);
  }

  .num {
    font-variant-numeric: tabular-nums;
  }
</style>
