<script>
  import { api } from '../api.js';
  import { hasBulkChange } from '../bulk.js';
  import BulkImpact from './BulkImpact.svelte';

  /**
   * Khung đổi hàng loạt dùng chung: luôn "Xem tác động" rồi mới "Xác nhận".
   * `endpoint`: /api/servers/bulk hoặc /api/switches/bulk. `buildRequest()` trả request (đã lọc trường tick).
   * `fields` là snippet chứa các ô tick + giá trị; sửa gì trong đó thì kết quả xem trước bị hủy.
   * `single`: sửa 1 đối tượng (`title` là tên của nó) — ô điền sẵn, không tick, chỉ trường đổi giá trị được lưu.
   */
  let { count, noun, endpoint, buildRequest, onDone, onClear, fields, single = false, title = '', clearLabel = 'Bỏ chọn' } = $props();

  let impact = $state(null);
  let busy = $state(false);
  let error = $state('');

  function invalidate() {
    impact = null;
    error = '';
  }

  // Đổi danh sách đang chọn → kết quả xem trước không còn đúng.
  $effect(() => {
    void count;
    invalidate();
  });

  const ready = $derived(impact && impact.blocks.length === 0 && impact.changed > 0);

  async function preview() {
    const req = buildRequest();
    if (!hasBulkChange(req)) {
      error = single ? 'Chưa đổi gì: sửa ít nhất một ô hoặc chọn thao tác' : 'Tick ít nhất một trường hoặc thao tác cần đổi';
      return;
    }
    busy = true;
    error = '';
    try {
      impact = await api(`${endpoint}/preview`, { method: 'POST', body: req });
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function apply() {
    busy = true;
    error = '';
    try {
      const res = await api(endpoint, { method: 'POST', body: buildRequest() });
      impact = null;
      onDone?.(res);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<section class="bulk" aria-label={single ? `Sửa ${noun}` : 'Đổi hàng loạt'}>
  <header>
    {#if single}
      <strong>Sửa {noun} {title}</strong>
      <span class="muted small">Sửa trực tiếp các ô; chỉ ô đổi giá trị mới được lưu.</span>
    {:else}
      <strong>Đổi hàng loạt {count} {noun}</strong>
      <span class="muted small">Tick trường cần đổi rồi nhập giá trị; trường không tick giữ nguyên.</span>
    {/if}
    <button class="link" onclick={onClear}>{clearLabel}</button>
  </header>
  <div class="fields" oninput={invalidate} onchange={invalidate}>
    {@render fields()}
  </div>
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  {#if impact}<BulkImpact {impact} {noun} />{/if}
  <div class="actions">
    {#if ready}
      <button class="primary" disabled={busy} onclick={apply}>
        {busy ? 'Đang áp dụng…' : `Xác nhận áp dụng (${impact.changed} ${noun})`}
      </button>
    {:else}
      <button class="primary" disabled={busy || count === 0} onclick={preview}>{busy ? 'Đang kiểm tra…' : 'Xem tác động'}</button>
    {/if}
  </div>
</section>

<style>
  .bulk {
    margin: 0 0 12px;
    padding: 10px 12px;
    border: 1px solid var(--accent);
    border-radius: 8px;
    background: var(--surface);
    display: grid;
    gap: 10px;
  }

  header {
    display: flex;
    align-items: baseline;
    gap: 12px;
    flex-wrap: wrap;
  }

  .link {
    margin-left: auto;
  }

  .fields {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 20px;
    align-items: flex-start;
  }

  .small {
    font-size: 12px;
  }

  .actions {
    display: flex;
    gap: 8px;
  }
</style>
