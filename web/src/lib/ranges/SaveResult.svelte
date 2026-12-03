<script>
  /** Kết quả kiểm tra / lưu subnet: mỗi dòng có thay đổi hoặc lỗi. `result` là ImportResult của server. */
  let { result } = $props();

  const errors = $derived(result.ranges.errors);
  const changed = $derived(result.ranges.created + result.ranges.updated);
</script>

<div class="result">
  {#if result.zonesNew.length}<div>Zone mới sẽ được tạo: <b>{result.zonesNew.join(', ')}</b></div>{/if}
  {#each result.rows as r (r.row)}
    <div class="row">
      <span class="mono">{r.key}</span>
      <span class="badge" class:danger={r.action === 'Lỗi'} class:accent={r.action !== 'Lỗi'}>{r.action}</span>
      {#each r.errors as e, i (i)}<div class="err">⛔ {e}</div>{/each}
      {#each r.changes as c, i (i)}<div class="muted">{c}</div>{/each}
    </div>
  {/each}
  {#if errors}
    <div class="err">{errors} subnet lỗi — sửa rồi bấm "Xem tác động" lại.</div>
  {:else if changed}
    <div class="ok">Có thể lưu {changed} subnet.</div>
  {:else}
    <div class="muted">Không có thay đổi nào.</div>
  {/if}
</div>

<style>
  .result {
    display: grid;
    gap: 6px;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface-2);
    font-size: 13px;
    max-height: 260px;
    overflow: auto;
  }

  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 8px;
    align-items: baseline;
  }

  .row > div {
    flex-basis: 100%;
    padding-left: 12px;
  }

  .err {
    color: var(--danger);
  }

  .ok {
    color: var(--ok);
  }
</style>
