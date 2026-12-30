import { describe, expect, it } from 'vitest';
import { blocksOfSize, buildRangeTree, cidrSpan, childGaps, childPreset, coverBlocks, flattenTree, freeBlocksByPrefix, spaceMap, ipCells, ipListRows, ipSummary, largestBlock, firstHosts, reservedAddrs, spaceLevels } from './ranges.js';

const rows = () => [
  { id: 1, cidr: '10.0.0.0/23', parentId: null, zone: null },
  { id: 2, cidr: '10.0.0.0/24', parentId: 1, zone: 'A' },
  { id: 3, cidr: '10.0.0.0/25', parentId: 2, zone: 'B' },
  { id: 4, cidr: '10.0.1.0/24', parentId: 1, zone: 'A' },
  { id: 5, cidr: '10.9.0.0/29', parentId: null, zone: 'B' },
  { id: 6, cidr: '10.8.0.0/29', parentId: 99, zone: null }, // cha không tồn tại → gốc
];

const ids = (lines) => lines.map((l) => l.r.id);

describe('buildRangeTree', () => {
  it('range mẹ ở gốc, đếm số con', () => {
    const roots = buildRangeTree(rows());
    expect(roots.map((n) => n.r.id)).toEqual([1, 5, 6]);
    expect(roots[0].r.childCount).toBe(2);
    expect(roots[0].children[0].r.childCount).toBe(1);
  });
});

describe('flattenTree', () => {
  it('mặc định chỉ hiện range gốc', () => {
    expect(ids(flattenTree(buildRangeTree(rows())))).toEqual([1, 5, 6]);
  });

  it('mở từng cấp theo expanded', () => {
    const tree = buildRangeTree(rows());
    expect(ids(flattenTree(tree, { expanded: new Set([1]) }))).toEqual([1, 2, 4, 5, 6]);
    const lines = flattenTree(tree, { expanded: new Set([1, 2]) });
    expect(ids(lines)).toEqual([1, 2, 3, 4, 5, 6]);
    expect(lines.find((l) => l.r.id === 3).depth).toBe(2);
  });

  it('khi lọc: hiện range khớp kèm range mẹ (mờ), bỏ nhánh không khớp', () => {
    const lines = flattenTree(buildRangeTree(rows()), { match: (r) => r.zone === 'B' });
    expect(ids(lines)).toEqual([1, 2, 3, 5]);
    expect(lines.filter((l) => l.dim).map((l) => l.r.id)).toEqual([1, 2]);
  });
});


describe('ipCells', () => {
  it('đánh dấu giữ chỗ, đã dùng, cảnh báo', () => {
    const cells = ipCells({
      network: '10.0.0.0',
      broadcast: '10.0.0.7',
      gateways: ['10.0.0.1'],
      ips: [
        { address: '10.0.0.2', serial: 'A' },
        { address: '10.0.0.3', serial: 'B', warning: 'Rút dây' },
        { address: '10.0.0.4', serverId: null, status: 'Reserved' },
        { address: '10.0.0.5', serverId: null, status: 'DHCP' },
      ],
    });
    expect(cells.map((c) => c.state)).toEqual(['reserved', 'reserved', 'used', 'warn', 'held', 'dhcp', 'free', 'reserved']);
    expect(cells[0].label).toBe('0');
    expect(cells[1].reason).toBe('gateway');
  });

  it('range lớn hơn /24 ghi 2 octet cuối', () => {
    const cells = ipCells({ network: '10.0.0.0', broadcast: '10.0.1.255', gateways: [], ips: [] });
    expect(cells.length).toBe(512);
    expect(cells[300].label).toBe('1.44');
    expect(cells[300].address).toBe('10.0.1.44');
  });
});

describe('tìm Master Subnet', () => {
  it('range khớp thì hiện toàn bộ cây con', () => {
    const lines = flattenTree(buildRangeTree(rows()), { match: (r) => r.cidr === '10.0.0.0/23' });
    expect(ids(lines)).toEqual([1, 2, 3, 4]);
    expect(lines.filter((l) => l.dim)).toHaveLength(0);
  });
});

describe('khoảng IP trống giữa subnet con', () => {
  it('largestBlock: khối CIDR lớn nhất đầu khoảng', () => {
    expect(largestBlock(ip('10.0.0.64'), ip('10.0.0.191'))).toBe('10.0.0.64/26');
    expect(largestBlock(ip('10.0.0.128'), ip('10.0.0.255'))).toBe('10.0.0.128/25');
    expect(largestBlock(ip('10.0.0.5'), ip('10.0.0.255'))).toBe('10.0.0.5/32');
  });
  it('childGaps: đầu, giữa, cuối', () => {
    const g = childGaps('10.0.0.0/24', ['10.0.0.64/26', '10.0.0.192/27']);
    expect(g.map((x) => `${x.first}-${x.last} ${x.suggest}`)).toEqual([
      '10.0.0.0-10.0.0.63 10.0.0.0/26',
      '10.0.0.128-10.0.0.191 10.0.0.128/26',
      '10.0.0.224-10.0.0.255 10.0.0.224/27',
    ]);
    expect(childGaps('10.0.0.0/24', ['10.0.0.0/24'])).toEqual([]);
  });
  it('flattenTree chèn dòng trống giữa các con theo thứ tự địa chỉ', () => {
    const lines = flattenTree(buildRangeTree(rows()), { expanded: new Set([2]), gaps: true });
    // range 2 (10.0.0.0/24) chưa mở vì cha 1 đóng → không có dòng trống
    expect(lines.some((l) => l.gap)).toBe(false);
    const open = flattenTree(buildRangeTree(rows()), { expanded: new Set([1, 2]), gaps: true });
    const g = open.filter((l) => l.gap).map((l) => `${l.parent.id}:${l.gap.first}`);
    expect(g).toEqual(['2:10.0.0.128']); // /23 chia hết bởi 2 con /24; /24 còn nửa sau
  });
  it('flattenTree gaps dạng hàm: chỉ chèn dòng trống dưới range mẹ được chọn', () => {
    const tree = buildRangeTree(rows());
    const only1 = flattenTree(tree, { expanded: new Set([1, 2]), gaps: (r) => r.id === 1 });
    expect(only1.some((l) => l.gap)).toBe(false); // range 1 chia hết, range 2 không được chọn
    const only2 = flattenTree(tree, { expanded: new Set([1, 2]), gaps: (r) => r.id === 2 });
    expect(only2.filter((l) => l.gap).map((l) => `${l.parent.id}:${l.gap.first}`)).toEqual(['2:10.0.0.128']);
  });
});

function ip(a) {
  return a.split('.').reduce((n, o) => n * 256 + Number(o), 0);
}

describe('thống kê và danh sách IP của subnet', () => {
  const data = {
    network: '10.0.0.0',
    broadcast: '10.0.0.15',
    gateways: ['10.0.0.1'],
    ips: [
      { address: '10.0.0.5', serverId: 1, serial: 'A' },
      { address: '10.0.0.6', serverId: null, status: 'Reserved' },
      { address: '10.0.0.9', serverId: null, status: 'DHCP' },
    ],
  };
  it('ipSummary: đã dùng / giữ chỗ / trống', () => {
    expect(ipSummary(data)).toEqual({ total: 16, used: 2, reserved: 4, free: 10 });
  });
  it('ipListRows: gộp IP trống liền nhau', () => {
    const rows = ipListRows(data).map((r) => (r.kind === 'free' ? `${r.first}-${r.last}(${r.count})` : r.address));
    expect(rows).toEqual([
      '10.0.0.0',
      '10.0.0.1',
      '10.0.0.2-10.0.0.4(3)',
      '10.0.0.5',
      '10.0.0.6',
      '10.0.0.7-10.0.0.8(2)',
      '10.0.0.9',
      '10.0.0.10-10.0.0.14(5)',
      '10.0.0.15',
    ]);
  });
});

describe('subnet con thêm được trong khoảng trống', () => {
  it('coverBlocks: ít khối nhất phủ hết khoảng', () => {
    expect(coverBlocks(ip('10.0.0.64'), ip('10.0.0.191'))).toEqual(['10.0.0.64/26', '10.0.0.128/26']);
    expect(coverBlocks(ip('10.0.0.20'), ip('10.0.0.39'))).toEqual(['10.0.0.20/30', '10.0.0.24/29', '10.0.0.32/29']);
    expect(childGaps('10.0.0.0/24', ['10.0.0.0/26', '10.0.0.192/26'])[0].blocks).toEqual(['10.0.0.64/26', '10.0.0.128/26']);
  });
  it('blocksOfSize: các khối cùng cỡ nằm trọn trong khoảng', () => {
    expect(blocksOfSize(ip('10.0.0.64'), ip('10.0.0.191'), 27)).toEqual(['10.0.0.64/27', '10.0.0.96/27', '10.0.0.128/27', '10.0.0.160/27']);
    expect(blocksOfSize(ip('10.0.0.20'), ip('10.0.0.39'), 28)).toEqual([]);
    expect(blocksOfSize(ip('10.0.0.0'), ip('10.0.255.255'), 30, 5)).toHaveLength(5);
  });
});

describe('childPreset', () => {
  const leaf = { id: 1, cidr: '192.168.9.0/24', kind: 'Data', link: 'Cluster', cluster: 'L03', vlanNo: 177 };
  it('subnet lá: nửa đầu, giữ cụm và VLAN', () => {
    expect(childPreset(leaf, [leaf])).toEqual({ cidr: '192.168.9.0/25', parent: '192.168.9.0/24', kind: 'Data', link: 'L03', vlan: '177' });
  });
  it('đã có con: khối trống đầu tiên', () => {
    const kid = { id: 2, parentId: 1, cidr: '192.168.9.0/26' };
    expect(childPreset(leaf, [leaf, kid]).cidr).toBe('192.168.9.64/26');
  });
  it('Master Subnet: không truyền Gắn với / VLAN', () => {
    const m = { id: 3, cidr: '10.0.0.0/16', kind: 'Data', link: 'Parent', vlanNo: 5 };
    expect(childPreset(m, [m])).toMatchObject({ cidr: '10.0.0.0/17', link: '', vlan: '' });
  });
});

describe('freeBlocksByPrefix', () => {
  it('chia khối trống theo prefix, bỏ phần đã có subnet con', () => {
    const s = freeBlocksByPrefix('10.0.0.0/24', ['10.0.0.0/26'], { maxBits: 27 });
    expect(s).toEqual([
      { bits: 25, total: 1, blocks: ['10.0.0.128/25'] },
      { bits: 26, total: 3, blocks: ['10.0.0.64/26', '10.0.0.128/26', '10.0.0.192/26'] },
      { bits: 27, total: 6, blocks: ['10.0.0.64/27', '10.0.0.96/27', '10.0.0.128/27', '10.0.0.160/27', '10.0.0.192/27', '10.0.0.224/27'] },
    ]);
  });
  it('giới hạn số khối mỗi prefix nhưng vẫn đếm đủ', () => {
    const s = freeBlocksByPrefix('10.0.0.0/16', [], { maxBits: 24, perPrefix: 3 });
    const p24 = s.find((x) => x.bits === 24);
    expect(p24.total).toBe(256);
    expect(p24.blocks).toEqual(['10.0.0.0/24', '10.0.1.0/24', '10.0.2.0/24']);
    expect(s[0]).toEqual({ bits: 17, total: 2, blocks: ['10.0.0.0/17', '10.0.128.0/17'] });
  });
  it('subnet mẹ đầy hoặc /32: không gợi ý', () => {
    expect(freeBlocksByPrefix('10.0.0.0/30', ['10.0.0.0/30'])).toEqual([]);
    expect(freeBlocksByPrefix('10.0.0.1/32', [])).toEqual([]);
  });
});

describe('cidrSpan', () => {
  it('trả về IP đầu, IP cuối và số địa chỉ', () => {
    expect(cidrSpan('42.115.22.176/28')).toEqual({ first: '42.115.22.176', last: '42.115.22.191', size: 16 });
    expect(cidrSpan('10.0.0.0/8')).toEqual({ first: '10.0.0.0', last: '10.255.255.255', size: 16777216 });
    expect(cidrSpan('192.168.1.5/32')).toEqual({ first: '192.168.1.5', last: '192.168.1.5', size: 1 });
  });
});

describe('spaceMap', () => {
  it('/24 với 2 con: mỗi ô 1 địa chỉ, ô trống gợi ý khối lớn nhất', () => {
    const m = spaceMap('10.0.0.0/24', [{ cidr: '10.0.0.64/26' }, { cidr: '10.0.0.0/30' }]);
    expect(m.unit).toBe(1);
    expect(m.cells).toHaveLength(256);
    expect(m.kids.map((k) => k.cidr)).toEqual(['10.0.0.0/30', '10.0.0.64/26']);
    expect(m.cells[0]).toMatchObject({ state: 'child', kid: 0, label: 0 });
    expect(m.cells[4]).toMatchObject({ state: 'free', block: '10.0.0.4/30' });
    expect(m.cells[40]).toMatchObject({ state: 'free', block: '10.0.0.32/27' });
    expect(m.cells[100]).toMatchObject({ state: 'child', kid: 1 });
    expect(m.cells[200]).toMatchObject({ state: 'free', block: '10.0.0.128/25' });
  });
  it('/16: mỗi ô một /24, con nhỏ hơn ô thì ô "partial"', () => {
    const m = spaceMap('10.1.0.0/16', [{ cidr: '10.1.2.0/23' }, { cidr: '10.1.9.128/25' }]);
    expect(m).toMatchObject({ unit: 256, unitBits: 24 });
    expect(m.cells[2]).toMatchObject({ state: 'child', kid: 0, label: 2 });
    expect(m.cells[3]).toMatchObject({ state: 'child', kid: 0 });
    expect(m.cells[9]).toMatchObject({ state: 'partial', kid: 1 });
    expect(m.cells[1]).toMatchObject({ state: 'free', block: '10.1.0.0/23' }); // 10.1.0.0–10.1.1.255 trống cả khối
  });
});

describe('nhiều gateway, Anycast, gateway mặc định', () => {
  it('mọi gateway đều giữ chỗ', () => {
    const cells = ipCells({ network: '10.0.0.0', broadcast: '10.0.0.7', gateways: ['10.0.0.1', '10.0.0.2', '10.0.0.3'], ips: [] });
    expect(cells.map((c) => c.reason ?? '')).toEqual(['network', 'gateway', 'gateway', 'gateway', '', '', '', 'broadcast']);
  });
  it('Anycast không giữ chỗ network / gateway / broadcast', () => {
    const data = { network: '10.0.0.0', broadcast: '10.0.0.7', gateways: [], anycast: true, ips: [{ address: '10.0.0.0', serverId: null, status: 'Used' }] };
    expect(reservedAddrs(data).size).toBe(0);
    expect(ipCells(data).map((c) => c.state)).toEqual(['used', 'free', 'free', 'free', 'free', 'free', 'free', 'free']);
    expect(ipSummary(data)).toEqual({ total: 8, used: 1, reserved: 0, free: 7 });
  });
  it('firstHosts: n địa chỉ đầu sau network', () => {
    expect(firstHosts('10.1.2.0/24', 3)).toEqual(['10.1.2.1', '10.1.2.2', '10.1.2.3']);
    expect(firstHosts('10.1.2.5/24', 1)).toEqual(['10.1.2.1']);
    expect(firstHosts('10.1.2.0/30', 3)).toEqual(['10.1.2.1', '10.1.2.2']);
    expect(firstHosts('10.1.2.0/24', 0)).toEqual([]);
    expect(firstHosts('10.1.2/24', 3)).toEqual([]);
  });
});

describe('spaceLevels', () => {
  it('/24 chia /25 … /29, trạng thái từng khối', () => {
    const lv = spaceLevels('10.0.0.0/24', [{ cidr: '10.0.0.64/26' }, { cidr: '10.0.0.0/30' }]);
    expect(lv.map((l) => [l.bits, l.segs.length])).toEqual([[25, 2], [26, 4], [27, 8], [28, 16], [29, 32]]);
    expect(lv[0].segs.map((s) => s.state)).toEqual(['partial', 'free']);
    expect(lv[1].segs.map((s) => s.state)).toEqual(['partial', 'child', 'free', 'free']);
    expect(lv[1].segs[1]).toMatchObject({ cidr: '10.0.0.64/26', label: '.64', kid: 1 });
    expect(lv[2].segs[2]).toMatchObject({ cidr: '10.0.0.64/27', state: 'used', kid: 1 });
    expect(lv[4].segs[0]).toMatchObject({ cidr: '10.0.0.0/29', state: 'partial' });
  });
  it('/16: nhãn theo octet thứ 3; /31 chỉ chia tới /32', () => {
    expect(spaceLevels('10.1.0.0/16', [])[0].segs.map((s) => s.label)).toEqual(['.0.0', '.128.0']);
    expect(spaceLevels('10.0.0.0/31', []).map((l) => l.bits)).toEqual([32]);
  });
});
