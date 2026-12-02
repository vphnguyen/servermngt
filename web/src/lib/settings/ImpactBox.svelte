<script>
  import { formatPower } from '../text.js';

  /** Hiện tác động của việc sửa model (quy tắc 8, 9) trước khi lưu. */
  let { impact, kind = 'server' } = $props();
</script>

<div class="impact" class:blocked={impact.blocks.length > 0}>
  {#if impact.blocks.length > 0}
    <strong>Không lưu được:</strong>
    <ul>
      {#each impact.blocks as b (b)}<li>{b}</li>{/each}
    </ul>
  {:else if !impact.changed}
    <span>Không có thay đổi nào.</span>
  {:else}
    <strong>Tác động khi lưu:</strong>
    <ul>
      {#if kind === 'server'}
        <li>
          Áp dụng cho <b>{impact.servers}</b> server
          {#if impact.servers !== impact.activeServers}({impact.activeServers} đang lắp, {impact.servers - impact.activeServers} thu hồi){/if}
        </li>
        {#if impact.removedPorts.length > 0}
          <li class="warn">
            Xóa port {impact.removedPorts.join(', ')} → gỡ <b>{impact.cablesRemoved}</b> dây
            {#if impact.cablesRemoved > 0}(IP giữ lại, gắn cờ cảnh báo nếu server không còn cắm đúng cụm){/if}
          </li>
        {/if}
        {#if impact.addedPorts.length > 0}<li>Thêm port {impact.addedPorts.join(', ')}</li>{/if}
        {#if (impact.powerBeforeW ?? null) !== (impact.powerAfterW ?? null)}
          <li>
            Công suất mỗi server: {impact.powerBeforeW != null ? formatPower(impact.powerBeforeW) : 'chưa có'}
            → {impact.powerAfterW != null ? formatPower(impact.powerAfterW) : 'chưa có'}
          </li>
        {/if}
      {:else}
        <li>Áp dụng cho <b>{impact.switches}</b> switch</li>
        {#if impact.removedPorts.length > 0}<li class="warn">Bỏ {impact.removedPorts.join(', ')}</li>{/if}
        {#if impact.addedPorts.length > 0}<li>Thêm {impact.addedPorts.join(', ')}</li>{/if}
      {/if}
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

  li + li {
    margin-top: 2px;
  }

  .warn {
    color: var(--warn);
  }

  .danger {
    color: var(--danger);
  }
</style>
