import { describe, expect, it } from 'vitest';
import { portSummary, toModelRequest } from './models.js';

describe('portSummary', () => {
  it('gộp port data theo tốc độ, tách mgmt', () => {
    const ports = [
      { kind: 'Data', speed: '25G' },
      { kind: 'Data', speed: '25G' },
      { kind: 'Data', speed: '10G' },
      { kind: 'Mgmt', speed: '1G' },
    ];
    expect(portSummary(ports)).toEqual({ data: '2 × 25G, 1 × 10G', mgmt: '1G' });
    expect(portSummary([])).toEqual({ data: '', mgmt: '' });
  });
});

describe('toModelRequest', () => {
  it('đổi % sang hệ số, ô trống thành null', () => {
    const req = toModelRequest({
      name: 'M',
      uHeight: '2',
      psuCount: 2,
      psuWatt: '',
      loadPct: 35,
      ports: [{ id: 0, name: 'port0', kind: 'Data', speed: '25G', cables: 0 }],
    });
    expect(req).toEqual({
      name: 'M',
      description: null,
      color: null,
      uHeight: 2,
      psuCount: 2,
      psuWatt: null,
      loadFactor: 0.35,
      ports: [{ id: 0, name: 'port0', kind: 'Data', speed: '25G', portType: null, color: null }],
    });
    expect(toModelRequest({ name: 'M', uHeight: 1, psuCount: '', psuWatt: '', loadPct: '', ports: [] }).loadFactor).toBeNull();
  });
});

describe('toModelRequest mô tả + loại port', () => {
  it('cắt khoảng trắng mô tả, giữ loại port đã chọn', () => {
    const req = toModelRequest({
      name: 'M',
      description: '  máy lưu trữ ',
      uHeight: 1,
      psuCount: '',
      psuWatt: '',
      loadPct: '',
      ports: [{ id: 3, name: 'port0', kind: 'Data', speed: '25G', portType: 'Quang', cables: 1 }],
    });
    expect(req.description).toBe('máy lưu trữ');
    expect(req.ports[0].portType).toBe('Quang');
  });

  it('gửi màu model và màu port', () => {
    const req = toModelRequest({
      name: 'M',
      color: '#0d9488',
      uHeight: 1,
      psuCount: '',
      psuWatt: '',
      loadPct: '',
      ports: [{ id: 1, name: 'port0', kind: 'Data', speed: '25G', portType: '', color: '#dc2626' }],
    });
    expect(req.color).toBe('#0d9488');
    expect(req.ports[0].color).toBe('#dc2626');
  });
});
