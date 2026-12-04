import { describe, expect, it } from 'vitest';
import { inClusterLocation, rackGroups } from './rackgroups.js';

const racks = [
  { id: 1, code: 'F12', roomId: 1, room: 'L03_01', buildingId: 1, building: 'B1', siteId: 1, site: 'HCM' },
  { id: 2, code: 'F2', roomId: 1, room: 'L03_01', buildingId: 1, building: 'B1', siteId: 1, site: 'HCM' },
  { id: 3, code: 'A1', roomId: 2, room: 'H1', buildingId: 2, building: 'B2', siteId: 2, site: 'HN' },
];

describe('rackGroups', () => {
  it('nhóm theo Site › Building › DC/Hall, xếp tự nhiên', () => {
    const g = rackGroups(racks);
    expect(g.map((x) => x.label)).toEqual(['HCM › B1 › L03_01', 'HN › B2 › H1']);
    expect(g[0].racks.map((r) => r.code)).toEqual(['F2', 'F12']);
  });
  it('lọc theo vị trí cụm', () => {
    expect(rackGroups(racks, (r) => inClusterLocation({ siteId: 2 }, r)).map((x) => x.label)).toEqual(['HN › B2 › H1']);
    expect(inClusterLocation({ roomId: 1 }, racks[2])).toBe(false);
    expect(inClusterLocation(null, racks[2])).toBe(true);
  });
});
