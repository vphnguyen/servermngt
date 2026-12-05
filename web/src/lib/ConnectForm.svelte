<script>
  import { onMount } from 'svelte';
  import { api } from './api.js';
  import { naturalCompare, speedPrefix } from './text.js';
  import { switchesForPort } from './connect.js';

  /** port: PortConn của server (chưa cắm dây). buildingId: tòa nhà của server. */
  let { serverId, buildingId, port, onDone, onCancel } = $props();

  let allSwitches = $state([]);
  // Chỉ switch cùng tòa nhà với server và cùng loại port (quang, đồng…).
  const switches = $derived(switchesForPort(allSwitches, port, buildingId));
  let switchId = $state('');
  let ports = $state([]);
  let switchPortId = $state('');
  let loadingPorts = $state(false);
  let error = $state('');
  let busy = $state(false);

  // Port mgmt thường cắm switch Management, port data cắm LEAF → đưa loại phù hợp lên đầu.
  const preferKind = $derived(port.kind === 'Mgmt' ? 'Management' : 'LEAF');

  onMount(async () => {
    try {
      const list = await api('/api/switches');
      allSwitches = list.sort(
        (a, b) =>
          (a.kind === preferKind ? 0 : 1) - (b.kind === preferKind ? 0 : 1) ||
          naturalCompare(a.cluster, b.cluster) ||
          naturalCompare(a.name, b.name),
      );
    } catch (err) {
      error = err.message;
    }
  });

  async function pickSwitch() {
    switchPortId = '';
    ports = [];
    if (!switchId) return;
    loadingPorts = true;
    error = '';
    try {
      ports = await api(`/api/switches/${switchId}/ports`);
    } catch (err) {
      error = err.message;
    } finally {
      loadingPorts = false;
    }
  }

  const freePorts = $derived(ports.filter((p) => !p.unusable && p.serverId == null));
  const prefix = $derived(speedPrefix(port.speed));

  function free(s) {
    return s.portsTotal - s.portsUsed - s.portsUnusable;
  }

  async function submit(e) {
    e.preventDefault();
    if (!switchPortId) return;
    busy = true;
    error = '';
    try {
      await api(`/api/servers/${serverId}/connections`, {
        method: 'POST',
        body: { modelPortId: port.modelPortId, switchPortId: Number(switchPortId) },
      });
      const sw = switches.find((s) => s.id === Number(switchId));
      const sp = ports.find((p) => p.id === Number(switchPortId));
      onDone(`Đã cắm ${port.name} vào ${sw?.name} ${prefix}${sp?.name}`);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<form class="inline-form" onsubmit={submit}>
  <div class="title">
    Cắm dây cho <strong>{port.name}</strong>
    <span class="muted">({port.kind}, {port.speed}{port.portType ? `, ${port.portType}` : ''})</span>
    <span class="muted">
      · chỉ hiện switch cùng tòa nhà{port.portType ? ` và loại ${port.portType}` : ' (port chưa khai báo loại ở model server)'}
    </span>
  </div>
  <div class="fields">
    <label>
      Switch
      <select bind:value={switchId} onchange={pickSwitch} required>
        <option value="">{switches.length === 0 && allSwitches.length > 0 ? 'Không có switch phù hợp' : '— Chọn switch —'}</option>
        {#each switches as s (s.id)}
          <option value={String(s.id)} disabled={free(s) <= 0}>
            {s.name} · {s.cluster ? `cụm ${s.cluster}` : 'chưa có cụm'} · {s.kind}{s.portType ? ` · ${s.portType}` : ''} · trống {free(s)}
          </option>
        {/each}
      </select>
    </label>
    <label>
      Port switch
      <select bind:value={switchPortId} required disabled={!switchId || loadingPorts}>
        <option value="">
          {loadingPorts ? 'Đang tải…' : switchId && freePorts.length === 0 ? 'Không còn port trống' : '— Chọn port trống —'}
        </option>
        {#each freePorts as p (p.id)}
          <option value={String(p.id)}>{prefix}{p.name}</option>
        {/each}
      </select>
    </label>
    <div class="actions">
      <button class="primary" type="submit" disabled={busy || !switchPortId}>{busy ? 'Đang lưu…' : 'Cắm dây'}</button>
      <button type="button" onclick={onCancel} disabled={busy}>Hủy</button>
    </div>
  </div>
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
</form>
