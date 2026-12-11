/** Tóm tắt port của model: { data: "4 × 25G", mgmt: "1G" }. Nhiều tốc độ: "2 × 25G, 2 × 10G"; có loại port: "2 × 25G Quang". */
export function portSummary(ports) {
  const bySpeed = new Map();
  const mgmt = [];
  for (const p of ports ?? []) {
    const label = p.portType ? `${p.speed} ${p.portType}` : p.speed;
    if (p.kind === 'Mgmt') mgmt.push(label);
    else bySpeed.set(label, (bySpeed.get(label) ?? 0) + 1);
  }
  const data = [...bySpeed.entries()].map(([speed, n]) => `${n} × ${speed}`).join(', ');
  return { data, mgmt: mgmt.join(', ') };
}

/** Ô số để trống → null (chưa có thông số). */
function numOrNull(v) {
  if (v === '' || v == null) return null;
  const n = Number(v);
  return Number.isFinite(n) ? n : null;
}

/** Bản nháp trong form → dữ liệu gửi API. Hệ số tải nhập theo % (35) → 0.35. */
export function toModelRequest(form) {
  const pct = numOrNull(form.loadPct);
  return {
    name: form.name,
    description: form.description?.trim() || null,
    color: form.color || null,
    uHeight: Number(form.uHeight),
    psuCount: numOrNull(form.psuCount),
    psuWatt: numOrNull(form.psuWatt),
    loadFactor: pct == null ? null : Math.round(pct * 10) / 1000,
    ports: form.ports.map((p) => ({
      id: p.id,
      name: p.name,
      kind: p.kind,
      speed: p.speed,
      portType: p.portType || null,
      color: p.color || null,
    })),
  };
}
