import { describe, expect, it } from 'vitest';
import { deviceText, groupMgmt, splitVlan, vlanLabel, vlanText } from './subnetView.js';

describe('cột VLAN / Device', () => {
  it('VLAN theo tên server; Anycast không VLAN ghi Anycast', () => {
    expect(vlanText({ vlan: '204(App) | Public', link: 'Cluster' })).toBe('204(App) | Public');
    expect(vlanText({ vlan: null, link: 'Anycast' })).toBe('Anycast');
    expect(vlanText({ vlan: null, link: 'Unlinked' })).toBe('');
  });
  it('Device là tên cụm switch', () => {
    expect(deviceText({ link: 'Cluster', cluster: 'L03' })).toBe('L03');
    expect(deviceText({ link: 'Unlinked' })).toBe('Chưa gắn');
  });
});

describe('groupMgmt', () => {
  const rooms = [
    { code: 'L03_01', kind: 'DC', building: 'A', site: 'HCM' },
    { code: 'L04_01', kind: 'DC', building: 'B', site: 'HCM' },
  ];
  const switches = [
    { id: 1, name: 'm1', cluster: 'MGMT', room: 'L03_01' },
    { id: 2, name: 'm2', cluster: 'MGMT', room: 'L04_01' },
    { id: 3, name: 'm3', cluster: 'MGMT', room: 'L03_01' },
  ];
  it('subnet hiện ở mọi DC/Hall có switch của cụm, kèm switch ở đó; không gắn → cuối', () => {
    const g = groupMgmt(
      [
        { id: 10, link: 'Cluster', cluster: 'MGMT' },
        { id: 11, link: 'Parent' },
      ],
      switches,
      rooms,
      (a, b) => a.localeCompare(b),
    );
    expect(g.map((x) => [x.room, x.items.map((i) => `${i.r.id}:${i.switches.map((s) => s.name).join(',')}`)])).toEqual([
      ['DC L03_01', ['10:m1,m3']],
      ['DC L04_01', ['10:m2']],
      ['', ['11:']],
    ]);
    expect(g[0].site).toBe('HCM');
  });
});

describe('splitVlan', () => {
  it('tách tên và nhãn', () => {
    expect(splitVlan({ vlan: '202(App Web) | Public' })).toEqual({ name: '202(App Web)', tag: 'Public' });
    expect(splitVlan({ vlan: '7(Web)' })).toEqual({ name: '7(Web)', tag: '' });
    expect(splitVlan({ vlan: null, link: 'Anycast' })).toEqual({ name: '', tag: 'Anycast' });
  });
});

describe('vlanLabel', () => {
  it('cách ra số ( tên )', () => {
    expect(vlanLabel('204(NVR-PLAYBACK)')).toBe('204 ( NVR-PLAYBACK )');
    expect(vlanLabel('7')).toBe('7');
    expect(vlanLabel('')).toBe('');
    expect(vlanLabel(null)).toBe('');
  });
});
