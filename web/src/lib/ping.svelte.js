import { api } from './api.js';

/** Trạng thái ping (GET /api/ping/status): { config, running, lastStart, lastEnd, total, up, error, servers: { [id]: { ok, at, ips } } }. */
export const ping = $state({ status: null, error: '' });

export async function loadPing() {
  try {
    ping.status = await api('/api/ping/status', { silent401: true });
    ping.error = '';
  } catch (err) {
    ping.error = err.message;
  }
}

/** Tải trạng thái ping và tự làm mới mỗi `ms`. Trả về hàm dừng (dùng trong onMount). */
export function watchPing(ms = 15000) {
  loadPing();
  const t = setInterval(loadPing, ms);
  return () => clearInterval(t);
}

/** Kết quả ping của server id (undefined = chưa có). */
export function pingOf(id) {
  return ping.status?.servers?.[id];
}
