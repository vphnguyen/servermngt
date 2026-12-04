<script>
  import { formatPower } from '../text.js';

  /** Tác động của đổi hàng loạt (xem trước). */
  let { impact, noun = 'server' } = $props();
</script>

<div class="impact" class:blocked={impact.blocks.length > 0} role="status">
  {#if impact.blocks.length > 0}
    <strong>Không áp dụng được ({impact.blocks.length} lý do):</strong>
    <ul>
      {#each impact.blocks.slice(0, 15) as b (b)}<li>{b}</li>{/each}
      {#if impact.blocks.length > 15}<li>… và {impact.blocks.length - 15} lý do khác</li>{/if}
    </ul>
  {:else if impact.changed === 0}
    <span>Không có thay đổi nào với {impact.selected} {noun} đã chọn.</span>
  {:else}
    <strong>Tác động khi áp dụng:</strong>
    <ul>
      <li>Thay đổi <b>{impact.changed}</b> / {impact.selected} {noun}</li>
      {#if impact.retired > 0}<li class="danger">Thu hồi <b>{impact.retired}</b> server (xóa IP, gỡ dây, giải phóng U)</li>{/if}
      {#if impact.cablesRemoved > 0}<li class="warn">Gỡ <b>{impact.cablesRemoved}</b> dây</li>{/if}
      {#if impact.ipsDeleted > 0}<li class="warn">Xóa <b>{impact.ipsDeleted}</b> IP</li>{/if}
      {#if impact.ipsFlagged > 0}<li class="warn"><b>{impact.ipsFlagged}</b> IP bị gắn cờ cảnh báo (IP giữ lại)</li>{/if}
      {#if impact.ipsCleared > 0}<li><b>{impact.ipsCleared}</b> IP được gỡ cờ cảnh báo</li>{/if}
      {#if impact.portsRemoved > 0}<li>Bỏ {impact.portsRemoved} port trống trên switch</li>{/if}
      {#if impact.portsAdded > 0}<li>Thêm {impact.portsAdded} port trên switch</li>{/if}
      {#if impact.racksOver.length > 0}
        <li class="danger">
          <b>{impact.racksOver.length}</b> rack vượt ngưỡng công suất:
          {#each impact.racksOver as r, i (r.rack)}{i > 0 ? ', ' : ''}<span class="mono">{r.rack}</span>
            {formatPower(r.afterW)}/{formatPower(r.limitW)}{r.wasOver ? ' (đã vượt từ trước)' : ''}{/each}
        </li>
      {/if}
    </ul>
  {/if}
</div>

<style>
  .impact {
    padding: 10px 12px;
    border-radius: 6px;
    border: 1px solid var(--accent);
    background: var(--accent-soft);
  }

  .impact.blocked {
    border-color: var(--danger);
    background: var(--danger-soft);
    color: var(--danger);
  }

  ul {
    margin: 6px 0 0;
    padding-left: 20px;
  }

  .warn {
    color: var(--warn);
  }

  .danger {
    color: var(--danger);
  }
</style>
