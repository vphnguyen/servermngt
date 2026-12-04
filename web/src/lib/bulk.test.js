import { describe, expect, it } from 'vitest';
import { autoTick, compareLocation, hasBulkChange, sectionByRack, SERVER_PAIRS, serverEditForm, toServerBulkRequest, toSwitchBulkRequest } from './bulk.js';

const s = (serial, room, rack, uStart) => ({ serial, room, rack, uStart });

describe('compareLocation', () => {
  it('rack theo bảng chữ cái (F2 trước F10), U từ dưới lên, thu hồi cuối', () => {
    const list = [
      s('a', 'L03_01', 'F10', 3),
      s('b', '', '', null),
      s('c', 'L03_01', 'F2', 20),
      s('d', 'L03_01', 'F2', 4),
      s('e', 'L03_01', 'E7', 40),
    ];
    expect(list.sort(compareLocation).map((x) => x.serial)).toEqual(['e', 'd', 'c', 'a', 'b']);
  });
});

describe('sectionByRack', () => {
  it('gom server liên tiếp cùng rack', () => {
    const list = [s('a', 'R', 'F1', 1), s('b', 'R', 'F1', 5), s('c', 'R', 'F2', 1), s('d', '', '', null)];
    expect(sectionByRack(list).map((g) => [g.key, g.items.length])).toEqual([
      ['R.F1', 2],
      ['R.F2', 1],
      ['', 1],
    ]);
  });
});

describe('toServerBulkRequest', () => {
  it('chỉ gửi trường được tick', () => {
    const req = toServerBulkRequest(new Set([1, 2]), {
      setGroup: false,
      group: 'bỏ qua',
      setNote: true,
      note: 'x',
      noteMode: 'append',
      setModel: true,
      modelId: '3',
      unplugData: true,
    });
    expect(req).toEqual({ ids: [1, 2], setNote: true, note: 'x', noteAppend: true, setModel: true, modelId: 3, unplugData: true });
    expect(hasBulkChange(toServerBulkRequest([1], {}))).toBe(false);
  });
});

describe('toSwitchBulkRequest', () => {
  it('cụm trống = bỏ cụm', () => {
    expect(toSwitchBulkRequest([5], { setCluster: true, clusterId: '' })).toEqual({ ids: [5], setCluster: true, clusterId: null });
    expect(toSwitchBulkRequest([5], { setKind: true, kind: 'LEAF', setModel: true, modelId: '' })).toEqual({
      ids: [5],
      setKind: true,
      kind: 'LEAF',
    });
  });
});

describe('sửa 1 đối tượng (không tick)', () => {
  it('autoTick: chỉ trường đổi giá trị mới được gửi', () => {
    const initial = serverEditForm({ group: 'A', note: null, retired: false, modelId: 3 });
    const form = { ...initial, group: 'B', modelId: '3' };
    const req = toServerBulkRequest([7], autoTick(form, initial, SERVER_PAIRS));
    expect(req).toEqual({ ids: [7], setGroup: true, group: 'B' });
    expect(hasBulkChange(toServerBulkRequest([7], autoTick(initial, initial, SERVER_PAIRS)))).toBe(false);
  });

  it('function: đổi giá trị thì gửi setFunction', () => {
    const initial = serverEditForm({ group: 'A', function: 'web', note: null, retired: false, modelId: 3 });
    const form = { ...initial, function: 'db' };
    expect(toServerBulkRequest([7], autoTick(form, initial, SERVER_PAIRS))).toEqual({ ids: [7], setFunction: true, function: 'db' });
  });
});
