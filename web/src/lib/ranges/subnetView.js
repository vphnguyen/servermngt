// Cách hiện một subnet trong bảng Subnet / popup (thuần JS, có test).

/** Cột VLAN: "204(Tên) | Public" (tên từ server); subnet Anycast không VLAN → "Anycast". */
export function vlanText(r) {
  if (r.vlan) return r.vlan;
  return r.link === 'Anycast' ? 'Anycast' : '';
}

/** Cột Device: tên cụm switch (Group devices) subnet gắn vào; còn lại ghi rõ loại. */
export function deviceText(r) {
  if (r.link === 'Cluster') return r.cluster ?? '?';
  return { Anycast: 'Anycast', Unlinked: 'Chưa gắn', Parent: '—' }[r.link] ?? '—';
}

/**
 * Nhóm subnet MGMT theo vị trí switch của cụm: Site / Building / DC-Hall.
 * Một subnet hiện ở mọi DC/Hall có switch của cụm nó; subnet không gắn cụm (hoặc cụm không có switch) → nhóm cuối.
 * @param {object[]} ranges subnet MGMT (đã lọc)
 * @param {object[]} switches từ /api/switches ({ id, name, cluster, room, location })
 * @param {object[]} rooms từ /api/locations ({ code, kind, building, site })
 * @returns {{ key: string, site: string, building: string, room: string, items: { r: object, switches: object[] }[] }[]}
 */
export function groupMgmt(ranges, switches, rooms, compare) {
  const roomBy = new Map(rooms.map((x) => [x.code, x]));
  const groups = new Map();
  const add = (key, head, r, sws) => {
    if (!groups.has(key)) groups.set(key, { key, ...head, items: [] });
    groups.get(key).items.push({ r, switches: sws });
  };
  for (const r of ranges) {
    const sws = r.link === 'Cluster' && r.cluster ? switches.filter((s) => s.cluster === r.cluster) : [];
    const byRoom = new Map();
    for (const s of sws) {
      const k = s.room || '';
      if (!byRoom.has(k)) byRoom.set(k, []);
      byRoom.get(k).push(s);
    }
    if (byRoom.size === 0) {
      add('~', { site: '', building: '', room: '' }, r, []);
      continue;
    }
    for (const [code, list] of byRoom) {
      const loc = roomBy.get(code);
      const head = loc
        ? { site: loc.site, building: loc.building, room: `${loc.kind} ${loc.code}` }
        : { site: '', building: '', room: code || 'Chưa rõ vị trí' };
      add(`${head.site}\u0000${head.building}\u0000${head.room}`, head, r, list);
    }
  }
  return [...groups.values()].sort((a, b) => (a.key === '~' ? 1 : b.key === '~' ? -1 : compare(a.key, b.key)));
}

/** Tên VLAN hiển thị: "204(NVR-PLAYBACK)" → "204 ( NVR-PLAYBACK )"; không có tên thì giữ nguyên. */
export function vlanLabel(name) {
  const m = /^(\d+)\((.*)\)$/.exec(name ?? '');
  return m ? `${m[1]} ( ${m[2]} )` : (name ?? '');
}

/** Tách tên VLAN "202(Tên) | Public" thành { name: '202(Tên)', tag: 'Public' }; Anycast không VLAN → { name: '', tag: 'Anycast' }. */
export function splitVlan(r) {
  if (!r.vlan) return { name: '', tag: r.link === 'Anycast' ? 'Anycast' : '' };
  const i = r.vlan.indexOf(' | ');
  return i < 0 ? { name: r.vlan, tag: '' } : { name: r.vlan.slice(0, i), tag: r.vlan.slice(i + 3) };
}
