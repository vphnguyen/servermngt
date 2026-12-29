<script>
  /**
   * Danh sách subnet (mở rộng ở tab Zone / VLAN): mỗi dòng một CIDR, xếp theo địa chỉ.
   * Bấm CIDR → `onOpen(r)`: trang chuyển sang tab subnet của nó và tìm đúng CIDR đó.
   */
  let { subnets = [], onOpen } = $props();

  const ipKey = (cidr) => {
    const [a, b] = cidr.split('/');
    return a.split('.').reduce((n, o) => n * 256 + Number(o), 0) * 64 + Number(b);
  };
  const sorted = $derived([...subnets].sort((a, b) => ipKey(a.cidr) - ipKey(b.cidr)));
</script>

{#if sorted.length === 0}
  <div class="muted list">Chưa có subnet</div>
{:else}
  <ul class="list">
    {#each sorted as r (r.id)}
      <li>
        <button class="cidr-link mono" title="Mở subnet {r.cidr} ở tab {r.kind === 'Mgmt' ? 'Subnet MGMT' : 'Subnet Data'}" onclick={() => onOpen?.(r)}>{r.cidr}</button>
      </li>
    {/each}
  </ul>
{/if}

<style>
  /* Thụt vào dưới dòng zone / VLAN, kẻ như lệnh tree của Linux: ├─ từng dòng, └─ ở dòng cuối. */
  .list {
    margin: 0 0 0 40px;
    padding: 0;
    list-style: none;
  }

  li {
    position: relative;
    padding: 2px 0 2px 18px;
  }

  /* kẻ dọc: hết dòng (├), dòng cuối chỉ tới giữa (└) */
  li::before {
    content: '';
    position: absolute;
    left: 0;
    top: 0;
    bottom: 0;
    border-left: 2px solid var(--tree-line);
  }

  li:last-child::before {
    bottom: 50%;
  }

  /* kẻ ngang vào CIDR */
  li::after {
    content: '';
    position: absolute;
    left: 0;
    top: 50%;
    width: 12px;
    border-top: 2px solid var(--tree-line);
  }

  .cidr-link {
    border: none;
    background: none;
    padding: 0;
    min-height: 0;
    text-align: left;
    color: var(--accent);
    cursor: pointer;
  }

  .cidr-link:hover {
    text-decoration: underline;
  }
</style>
