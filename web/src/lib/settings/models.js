/** Tóm tắt port của model: { data: "4 × 25G", mgmt: "1G" }. Nhiều tốc độ: "2 × 25G, 2 × 10G". */
export function portSummary(ports) {
  const bySpeed = new Map();
  const mgmt = [];
  for (const p of ports ?? []) {
    if (p.kind === 'Mgmt') mgmt.push(p.speed);
    else bySpeed.set(p.speed, (bySpeed.get(p.speed) ?? 0) + 1);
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
    uHeight: Number(form.uHeight),
    psuCount: numOrNull(form.psuCount),
    psuWatt: numOrNull(form.psuWatt),
    loadFactor: pct == null ? null : Math.round(pct * 10) / 1000,
    ports: form.ports.map((p) => ({ id: p.id, name: p.name, kind: p.kind, speed: p.speed })),
  };
}
