<script>
  import { onMount } from 'svelte';
  import { api } from './api.js';
  import { isSnoozed, snooze } from './issueSnooze.js';
  import Modal from './Modal.svelte';

  /**
   * Popup ở Tổng quan: danh sách mục "cần chuẩn hóa" chưa xử lý giao cho người đang đăng nhập.
   * Hiện mỗi lần vào Tổng quan; "Ignore (2h)" ẩn 2 giờ (theo người dùng, trên trình duyệt này).
   */
  let { user } = $props();
  let items = $state([]);
  let open = $state(false);

  onMount(async () => {
    if (!user || isSnoozed(user.username)) return;
    try {
      items = await api('/api/issues/mine');
      open = items.length > 0;
    } catch {
      /* lỗi tải: không hiện popup */
    }
  });

  function ignore() {
    snooze(user.username);
    open = false;
  }
</script>

{#if open}
  <Modal title="Việc cần chuẩn hóa giao cho bạn ({items.length})" wide onClose={() => (open = false)}>
    <ul class="list">
      {#each items as it (it.id)}
        <li>
          <span class="badge warn">{it.kind}</span>
          <span class="mono target">{it.target}</span>
          <div class="detail">{it.detail}{#if it.todo}<span class="muted">{` — Cần làm: ${it.todo}`}</span>{/if}</div>
        </li>
      {/each}
    </ul>
    {#snippet footer()}
      <button class="primary" onclick={() => { open = false; location.hash = '#/settings/issues'; }}>Xem danh sách</button>
      <button onclick={ignore} title="Ẩn popup 2 giờ">Ignore (2h)</button>
    {/snippet}
  </Modal>
{/if}

<style>
  .list {
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-height: 60vh;
    margin: 0;
    padding: 0;
    overflow: auto;
    list-style: none;
  }

  li {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 4px 8px;
    align-items: baseline;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .target {
    font-weight: 600;
    word-break: break-all;
  }

  .detail {
    grid-column: 1 / -1;
  }
</style>
