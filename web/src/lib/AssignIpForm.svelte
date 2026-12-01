<script>
  import { onMount } from 'svelte';
  import { api } from './api.js';

  let { serverId, onDone, onCancel } = $props();

  let options = $state(null);
  let rangeId = $state('');
  let count = $state(1);
  let address = $state('');
  let error = $state('');
  let busy = $state(false);

  onMount(async () => {
    try {
      options = await api(`/api/servers/${serverId}/ip-options`);
      const first = options.ranges.find((r) => r.freeCount > 0);
      if (first) pickRange(String(first.id));
    } catch (err) {
      error = err.message;
    }
  });

  const range = $derived(options?.ranges.find((r) => r.id === Number(rangeId)));

  function pickRange(id) {
    rangeId = id;
    address = options?.ranges.find((r) => r.id === Number(id))?.suggestion ?? '';
  }

  async function submit(e) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      const n = Number(count) || 1;
      const res = await api(`/api/servers/${serverId}/ips`, {
        method: 'POST',
        body: { rangeId: Number(rangeId), count: n, address: n === 1 ? address.trim() : '' },
      });
      onDone(`Đã gán ${res.addresses.join(', ')}`);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<form class="inline-form" onsubmit={submit}>
  <div class="title">Gán IP</div>
  {#if !options && !error}
    <div class="muted">Đang tải…</div>
  {:else if options && options.ranges.length === 0}
    <div class="hint">
      {#if options.clusters.length === 0}
        Server chưa cắm dây vào switch nào. Hãy cắm dây trước: chỉ gán được IP của range gắn với cụm switch mà server đang cắm vào.
      {:else}
        Server đang cắm vào cụm <strong>{options.clusters.join(', ')}</strong>, nhưng chưa có range nào (đang dùng) gắn với các cụm này.
      {/if}
    </div>
    <div class="actions"><button type="button" onclick={onCancel}>Đóng</button></div>
  {:else if options}
    <div class="fields">
      <label class="grow">
        Range
        <select value={rangeId} onchange={(e) => pickRange(e.currentTarget.value)} required>
          <option value="">— Chọn range —</option>
          {#each options.ranges as r (r.id)}
            <option value={String(r.id)} disabled={r.freeCount === 0}>
              {r.cidr} · {r.kind} · cụm {r.cluster}{r.vlan ? ` · ${r.vlan}` : ''} · còn {r.freeCount} IP trống
            </option>
          {/each}
        </select>
      </label>
      <label class="small">
        Số IP
        <input type="number" min="1" max="256" bind:value={count} required />
      </label>
      <label>
        Địa chỉ
        {#if Number(count) > 1}
          <input value="Lấy {count} IP trống đầu tiên" disabled />
        {:else}
          <input class="mono" bind:value={address} placeholder={range?.suggestion || 'IP trống đầu tiên'} />
        {/if}
      </label>
      <div class="actions">
        <button class="primary" type="submit" disabled={busy || !rangeId}>{busy ? 'Đang lưu…' : 'Gán IP'}</button>
        <button type="button" onclick={onCancel} disabled={busy}>Hủy</button>
      </div>
    </div>
    {#if range}
      <div class="hint muted">
        Gợi ý: {range.suggestion || 'range đã hết IP'}. Network, gateway{range.gateway ? ` (${range.gateway})` : ''} và broadcast được
        giữ chỗ. Để trống địa chỉ sẽ lấy IP trống đầu tiên.
      </div>
    {/if}
  {/if}
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
</form>
