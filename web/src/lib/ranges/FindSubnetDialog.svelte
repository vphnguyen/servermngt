<script>
  import { untrack } from 'svelte';
  import { api } from '../api.js';
  import Modal from '../Modal.svelte';

  /**
   * Find subnet: tìm các khối /mask còn trống trong khoảng IP đầu – IP cuối (hoặc trong một Master Subnet).
   * Khối trống = không chồng lên subnet nào, trừ Master Subnet chứa trọn nó. Bấm "+ Thêm" để tạo subnet đó.
   * `masters`: Master Subnet để chọn nhanh khoảng ({ cidr }).
   */
  let { masters = [], canEdit = false, onAdd, onClose } = $props();

  let form = $state({ master: '', first: '', last: '', bits: 24, max: 20 });
  let results = $state(null);
  let error = $state('');
  let busy = $state(false);

  function ipInt(a) {
    return a.split('.').reduce((n, o) => n * 256 + Number(o), 0);
  }

  function intIp(n) {
    return [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');
  }

  // Chọn Master Subnet → điền IP đầu / cuối của nó.
  function pickMaster(cidr) {
    form.master = cidr;
    if (!cidr) return;
    const [addr, b] = cidr.split('/');
    const start = ipInt(addr);
    form.first = addr;
    form.last = intIp(start + 2 ** (32 - Number(b)) - 1);
    if (form.bits <= Number(b)) form.bits = Math.min(32, Number(b) + 1);
  }
  untrack(() => masters.length && pickMaster(masters[0].cidr));

  async function find(e) {
    e?.preventDefault();
    busy = true;
    error = '';
    try {
      results = await api('/api/ranges/find', {
        method: 'POST',
        body: { first: form.first, last: form.last, bits: Number(form.bits), max: Number(form.max) },
      });
    } catch (err) {
      error = err.message;
      results = null;
    } finally {
      busy = false;
    }
  }
</script>

<Modal title="Tìm subnet trống" {onClose}>
  <form class="form" onsubmit={find}>
    <label class="full">
      Trong Master Subnet
      <select value={form.master} onchange={(e) => pickMaster(e.currentTarget.value)}>
        <option value="">— tự nhập khoảng IP —</option>
        {#each masters as m (m.cidr)}<option value={m.cidr}>{m.cidr}{m.purpose ? ` · ${m.purpose}` : ''}</option>{/each}
      </select>
    </label>
    <label>IP đầu <input class="mono" bind:value={form.first} oninput={() => (form.master = '')} placeholder="10.0.0.0" required /></label>
    <label>IP cuối <input class="mono" bind:value={form.last} oninput={() => (form.master = '')} placeholder="10.0.255.255" required /></label>
    <label>Mask
      <select bind:value={form.bits}>{#each Array.from({ length: 25 }, (_, i) => 8 + i) as b (b)}<option value={b}>/{b} ({(2 ** (32 - b)).toLocaleString('vi-VN')} địa chỉ)</option>{/each}</select>
    </label>
    <label>Tối đa <input type="number" min="1" max="500" bind:value={form.max} /></label>
    <div class="full"><button class="primary" type="submit" disabled={busy}>{busy ? 'Đang tìm…' : 'Tìm'}</button></div>
  </form>

  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  {#if results}
    {#if results.length === 0}
      <p class="muted">Không còn khối /{form.bits} trống trong khoảng này.</p>
    {:else}
      <p class="muted small">{results.length} khối trống{results.length >= Number(form.max) ? ' (đã đạt giới hạn, tăng "Tối đa" để xem thêm)' : ''}</p>
      <div class="list">
        <table>
          <thead><tr><th>Subnet trống</th><th>Trong Master Subnet</th><th></th></tr></thead>
          <tbody>
            {#each results as f (f.cidr)}
              <tr>
                <td class="mono">{f.cidr}</td>
                <td class="mono muted">{f.master || '—'}</td>
                <td class="act">{#if canEdit}<button onclick={() => onAdd?.({ cidr: f.cidr, parent: f.master })}>+ Thêm</button>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  {/if}
</Modal>

<style>
  .form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px 12px;
    margin: 4px 0 12px;
  }

  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--text-muted);
  }

  label input,
  label select {
    color: var(--text);
  }

  .full {
    grid-column: 1 / -1;
  }

  .small {
    font-size: 12px;
  }

  .list {
    max-height: 320px;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .list table {
    width: 100%;
  }

  .act {
    text-align: right;
  }

  .act button {
    min-height: 24px;
    padding: 0 8px;
  }
</style>
