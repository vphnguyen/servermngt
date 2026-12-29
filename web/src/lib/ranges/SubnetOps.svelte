<script>
  import { api } from '../api.js';

  /**
   * Thao tác trên một subnet: Chia (Split), Đổi mask (Resize) — Vận hành; Xóa kèm subnet con + IP — Quản trị.
   * Luôn "Xem tác động" trước, bị chặn thì không lưu được.
   */
  let { r, canEdit = false, isAdmin = false, onDone } = $props();

  const bits = $derived(Number(String(r.cidr).split('/')[1]));
  let op = $state(''); // '' | split | resize | delete
  let split = $state({ bits: 0, group: true, prefix: '' });
  let resize = $state({ bits: 0 });
  let result = $state(null);
  let error = $state('');
  let busy = $state(false);

  function open(kind) {
    op = op === kind ? '' : kind;
    result = null;
    error = '';
    split = { bits: Math.min(30, bits + 1), group: !isChild, prefix: '' };
    resize = { bits: Math.max(8, bits - 1) };
  }

  const leafOnly = $derived(r.childCount > 0);
  // Cây range chỉ 1 cấp: subnet con chia thì thay bằng các subnet mới, không giữ làm Master Subnet.
  const isChild = $derived(r.parentId != null);
  const splitCount = $derived(split.bits > bits ? 2 ** (split.bits - bits) : 0);

  function call(preview) {
    if (op === 'split') return api(`/api/ranges/${r.id}/split${preview ? '/preview' : ''}`, { method: 'POST', body: { ...split, bits: Number(split.bits) } });
    if (op === 'resize') return api(`/api/ranges/${r.id}/resize${preview ? '/preview' : ''}`, { method: 'POST', body: { bits: Number(resize.bits) } });
    return preview ? api(`/api/ranges/${r.id}/delete/preview`, { method: 'POST' }) : api(`/api/ranges/${r.id}`, { method: 'DELETE' });
  }

  async function run(preview) {
    busy = true;
    error = '';
    try {
      const res = await call(preview);
      if (preview) result = res;
      else onDone?.(doneText(res));
    } catch (err) {
      error = err.message;
      if (err.data?.result) result = err.data.result;
    } finally {
      busy = false;
    }
  }

  function doneText(res) {
    if (op === 'split') return `Đã chia ${r.cidr} thành ${res.subnets.length} subnet`;
    if (op === 'resize') return `Đã đổi ${r.cidr} thành ${res.subnets[0]}`;
    return `Đã xóa ${res.subnets.length} subnet, ${res.ips} IP`;
  }

  // Đổi thông số → kết quả xem trước cũ không còn đúng.
  $effect(() => {
    void JSON.stringify([split, resize, op]);
    result = null;
    error = '';
  });

  const canSave = $derived(result && result.blocks.length === 0);
</script>

<section class="ops" aria-label="Thao tác subnet">
  <div class="btns">
    {#if canEdit}
      <button aria-pressed={op === 'split'} disabled={leafOnly} title={leafOnly ? 'Chỉ chia subnet chưa có subnet con' : 'Chia thành nhiều subnet nhỏ hơn'} onclick={() => open('split')}>Chia (Split)</button>
      <button aria-pressed={op === 'resize'} onclick={() => open('resize')}>Đổi mask (Resize)</button>
    {/if}
    {#if isAdmin}<button class="del" aria-pressed={op === 'delete'} onclick={() => open('delete')}>Xóa subnet…</button>{/if}
  </div>

  {#if op === 'split'}
    <div class="form">
      <label>Chia thành các subnet
        <select bind:value={split.bits}>
          {#each Array.from({ length: Math.max(0, Math.min(30, bits + 8) - bits) }, (_, i) => bits + 1 + i) as b (b)}
            <option value={b}>/{b} ({2 ** (b - bits)} subnet)</option>
          {/each}
        </select>
      </label>
      <label class="check" title={isChild ? `${r.cidr} đã là subnet con: cây range chỉ 1 cấp` : ''}><input type="checkbox" bind:checked={split.group} disabled={isChild} /> Giữ {r.cidr} làm Master Subnet chứa các subnet mới</label>
      <label>Tiền tố mục đích <input bind:value={split.prefix} maxlength="100" placeholder="VD: Web → Web-1, Web-2…" /></label>
      <p class="muted small">
        {splitCount} subnet mới giữ VLAN, zone, cụm switch, trạng thái của {r.cidr}; IP chuyển sang subnet mới chứa nó; gateway thuộc subnet nào thì làm gateway của subnet đó.
        {#if !split.group}{r.cidr} sẽ bị thay bằng các subnet mới.{/if}
      </p>
    </div>
  {:else if op === 'resize'}
    <div class="form">
      <label>Mask mới
        <select bind:value={resize.bits}>
          {#each Array.from({ length: 25 }, (_, i) => 8 + i).filter((b) => b !== bits) as b (b)}<option value={b}>/{b}{b < bits ? ' (mở rộng)' : ' (thu hẹp)'}</option>{/each}
        </select>
      </label>
      <p class="muted small">Địa chỉ đầu tự căn theo mask mới. Chặn khi IP, subnet con hoặc gateway rơi ra ngoài, vượt Master Subnet, hoặc chồng lên subnet khác.</p>
    </div>
  {:else if op === 'delete'}
    <p class="warn-text">Xóa {r.cidr} cùng <b>mọi subnet con và IP bên trong</b>, kể cả IP đang gán cho server. Không hoàn tác được (lịch sử vẫn ghi lại).</p>
  {/if}

  {#if op}
    {#if result}
      <div class="result" class:bad={result.blocks.length}>
        {#if result.blocks.length}
          <b>Không làm được:</b>
          <ul>{#each result.blocks as b, i (i)}<li>{b}</li>{/each}</ul>
        {:else if op === 'split'}
          Sẽ tạo {result.subnets.length} subnet: <span class="mono">{result.subnets.slice(0, 8).join(', ')}{result.subnets.length > 8 ? '…' : ''}</span>; chuyển {result.ips} IP.
        {:else if op === 'resize'}
          {r.cidr} → <b class="mono">{result.subnets[0]}</b> ({result.ips} IP giữ nguyên).
        {:else}
          Sẽ xóa {result.subnets.length} subnet ({result.subnets.length - 1} subnet con), {result.ips} IP{#if result.serverIp}, trong đó <b>{result.serverIp} IP của {result.servers.length} server</b>: {result.servers.join(', ')}{/if}.
        {/if}
      </div>
    {/if}
    {#if error && !result?.blocks.length}<div class="error-box" role="alert">{error}</div>{/if}
    <div class="actions">
      {#if canSave}
        <button class={op === 'delete' ? 'danger' : 'primary'} disabled={busy} onclick={() => run(false)}>
          {busy ? 'Đang lưu…' : op === 'delete' ? `Xác nhận xóa ${result.subnets.length} subnet` : 'Xác nhận lưu'}
        </button>
      {:else}
        <button class="primary" disabled={busy} onclick={() => run(true)}>{busy ? 'Đang kiểm tra…' : 'Xem tác động'}</button>
      {/if}
      <button onclick={() => (op = '')}>Hủy</button>
    </div>
  {/if}
</section>

<style>
  .ops {
    display: grid;
    gap: 10px;
    margin: 12px 0;
  }

  .btns {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }

  .del {
    margin-left: auto;
    color: var(--danger);
  }

  .form {
    display: grid;
    gap: 8px;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface-2);
  }

  label {
    display: flex;
    gap: 8px;
    align-items: center;
    font-size: 13px;
  }

  .check input {
    min-height: auto;
  }

  .small {
    font-size: 12px;
    margin: 0;
  }

  .warn-text {
    margin: 0;
    color: var(--danger);
  }

  .result {
    padding: 8px 12px;
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--ok) 10%, transparent);
  }

  .result.bad {
    background: var(--danger-soft);
    color: var(--danger);
  }

  .result ul {
    margin: 4px 0 0;
    padding-left: 18px;
  }

  .actions {
    display: flex;
    gap: 8px;
  }

  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }
</style>
