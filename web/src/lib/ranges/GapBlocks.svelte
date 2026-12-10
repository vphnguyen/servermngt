<script>
  import { blocksOfSize, cidrSpan } from '../ranges.js';
  import Modal from '../Modal.svelte';

  /**
   * Khoảng IP trống giữa các subnet con: một nút "Thêm mới +" (Vận hành trở lên).
   * Bấm → popup "Lựa chọn subnet": chọn prefix → hiện các subnet cùng prefix nằm trọn trong khoảng trống;
   * chọn một subnet, bấm "Xác nhận" → `onAdd(cidr)` (trang mở popup "Thêm subnet").
   */
  let { gap, canEdit = false, onAdd } = $props();

  const MAX = 64;
  let open = $state(false);
  let bits = $state(0); // prefix đang chọn, 0 = chưa chọn
  let picked = $state('');

  // Prefix lớn nhất vừa khoảng trống = khối lớn nhất trong cách phủ ít khối nhất.
  const minBits = $derived(Math.min(...gap.blocks.map((b) => Number(b.split('/')[1]))));
  const prefixes = $derived(
    Array.from({ length: Math.max(0, 31 - minBits) }, (_, i) => minBits + i).map((b) => ({ bits: b, total: totalOf(b) })).filter((p) => p.total > 0),
  );
  const list = $derived(bits ? blocksOfSize(gap.start, gap.end, bits, MAX) : []);
  const total = $derived(bits ? totalOf(bits) : 0);

  // Số khối /b nằm trọn trong khoảng trống (khối phải thẳng hàng theo cỡ).
  function totalOf(b) {
    const size = 2 ** (32 - b);
    const first = Math.ceil(gap.start / size) * size;
    return first + size - 1 > gap.end ? 0 : Math.floor((gap.end - first + 1) / size);
  }

  function show() {
    bits = 0;
    picked = '';
    open = true;
  }

  function pickPrefix(b) {
    bits = b;
    picked = '';
  }

  function confirm() {
    open = false;
    onAdd?.(picked);
  }
</script>

{#if canEdit}
  <button class="add" title="Thêm subnet trong khoảng trống này" onclick={show}>Thêm mới +</button>
{/if}

{#if open}
  <Modal title="Lựa chọn subnet" onClose={() => (open = false)}>
    <p class="range">
      Khoảng trống <span class="mono">{gap.first} – {gap.last}</span>
      <span class="muted">({gap.count.toLocaleString('vi-VN')} địa chỉ)</span>
    </p>
    <div class="label">Chọn prefix</div>
    <div class="chips" role="group" aria-label="Prefix">
      {#each prefixes as p (p.bits)}
        <button class="chip mono" class:on={bits === p.bits} aria-pressed={bits === p.bits} onclick={() => pickPrefix(p.bits)}>
          /{p.bits} <span class="muted">({p.total})</span>
        </button>
      {/each}
    </div>
    {#if bits}
      <div class="label">Subnet /{bits} còn trống</div>
      <div class="list">
        <table class="pick">
          <thead>
            <tr>
              <th>Subnet</th>
              <th class="num">Số IP</th>
              <th>IP bắt đầu – IP kết thúc</th>
            </tr>
          </thead>
          <tbody>
            {#each list as b (b)}
              {@const s = cidrSpan(b)}
              <tr class:on={picked === b} aria-selected={picked === b} onclick={() => (picked = b)} ondblclick={() => ((picked = b), confirm())}>
                <td>
                  <label class="row-pick">
                    <input type="radio" name="gap-subnet" value={b} checked={picked === b} onchange={() => (picked = b)} />
                    <span class="mono">{b}</span>
                  </label>
                </td>
                <td class="num">{s.size.toLocaleString('vi-VN')}</td>
                <td class="mono">{s.first} – {s.last}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if total > list.length}<p class="muted small">… còn {total - list.length} subnet nữa (chọn prefix lớn hơn để xem ít khối hơn)</p>{/if}
    {:else}
      <p class="muted small">Bấm một prefix để xem danh sách subnet.</p>
    {/if}
    {#snippet footer()}
      <button onclick={() => (open = false)}>Hủy</button>
      <button class="primary" disabled={!picked} onclick={confirm}>Xác nhận</button>
    {/snippet}
  </Modal>
{/if}

<style>
  .add {
    min-height: 22px;
    padding: 0 10px;
    font-size: 12px;
    border: 1px dashed var(--ok);
    border-radius: 999px;
    background: color-mix(in srgb, var(--ok) 8%, transparent);
    color: var(--text);
    cursor: pointer;
  }

  .add:hover {
    border-style: solid;
    color: var(--ok);
  }

  .range {
    margin: 0 0 12px;
  }

  .label {
    font-weight: 600;
    margin: 8px 0 6px;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .list {
    max-height: 300px;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: 6px;
  }

  .pick {
    width: 100%;
  }

  .pick thead th {
    position: sticky;
    top: 0;
    background: var(--surface);
  }

  .pick tbody tr {
    cursor: pointer;
  }

  .pick tbody tr:hover {
    background: var(--surface-2);
  }

  .pick tbody tr.on {
    background: var(--accent-soft);
  }

  .row-pick {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
  }

  .row-pick input {
    min-height: 0;
  }

  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .chip {
    min-height: 26px;
    padding: 0 10px;
    font-size: 13px;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--text);
    cursor: pointer;
  }

  .chip.on {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }

  .small {
    font-size: 12px;
  }
</style>
