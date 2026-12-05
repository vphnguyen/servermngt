import { describe, expect, it } from 'vitest';
import { netState } from './netstate.js';

describe('netState', () => {
  it('không có IP data / chưa ping', () => {
    expect(netState(undefined, false).state).toBe('none');
    expect(netState(undefined, true).state).toBe('pending');
  });
  it('OK khi có IP trả lời, chi tiết từng IP', () => {
    const r = {
      ok: true,
      ips: [
        { address: '10.0.0.10', ok: false, sent: 2, received: 0, error: 'không trả lời' },
        { address: '10.0.0.11', ok: true, sent: 2, received: 2, rttMs: 0.42 },
      ],
    };
    const s = netState(r, true);
    expect(s.state).toBe('ok');
    expect(s.detail).toBe('10.0.0.10: không trả lời\n10.0.0.11: OK 2/2, 0.4 ms');
  });
  it('not OK khi không IP nào trả lời', () => {
    expect(netState({ ok: false, ips: [] }, true).state).toBe('down');
  });
});
