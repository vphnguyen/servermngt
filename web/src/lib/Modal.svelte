<script>
  import { onMount } from 'svelte';

  /** Hộp thoại dùng <dialog> của trình duyệt (Esc để đóng, khóa nền). `width`: chiều ngang (px), thay mặc định 560 / wide 1100. */
  let { title, onClose, wide = false, width = 0, children, footer } = $props();
  let dlg;

  onMount(() => {
    dlg.showModal();
    return () => dlg?.open && dlg.close();
  });

  function onCancel(e) {
    e.preventDefault();
    onClose?.();
  }
</script>

<dialog bind:this={dlg} class:wide style={width ? `width: min(${width}px, calc(100vw - 32px))` : undefined} oncancel={onCancel} aria-labelledby="modal-title">
  <header>
    <h2 id="modal-title">{title}</h2>
    <button class="close" aria-label="Đóng" onclick={() => onClose?.()}>✕</button>
  </header>
  <div class="body">{@render children()}</div>
  {#if footer}<footer>{@render footer()}</footer>{/if}
</dialog>

<style>
  dialog {
    width: min(560px, calc(100vw - 32px));
    max-height: calc(100vh - 48px);
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    color: var(--text);
    box-shadow: 0 12px 40px rgb(0 0 0 / 25%);
    display: flex;
    flex-direction: column;
  }

  dialog:not([open]) {
    display: none;
  }

  dialog.wide {
    width: min(1100px, calc(100vw - 32px));
  }

  dialog::backdrop {
    background: rgb(15 19 26 / 45%);
  }

  header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px 18px;
    border-bottom: 1px solid var(--border);
  }

  h2 {
    margin: 0;
    font-size: 16px;
  }

  .close {
    margin-left: auto;
    border: none;
    background: none;
    font-size: 16px;
    color: var(--text-muted);
  }

  .body {
    padding: 16px 18px;
    overflow: auto;
  }

  footer {
    display: flex;
    gap: 8px;
    justify-content: flex-end;
    align-items: center;
    padding: 12px 18px;
    border-top: 1px solid var(--border);
  }
</style>
