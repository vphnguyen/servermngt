/**
 * Trạng thái chấm Network của server.
 * @param {{ ok: boolean, at: string, ips: { address: string, ok: boolean, received: number, sent: number, rttMs: number, error?: string }[] } | undefined} result
 * @param {boolean} hasDataIp server có IP data không
 * @returns {{ state: 'ok' | 'down' | 'none' | 'pending', label: string, detail: string }}
 */
export function netState(result, hasDataIp) {
  if (!hasDataIp) return { state: 'none', label: 'Không có IP data', detail: 'Server chưa có IP data nên không ping' };
  if (!result) return { state: 'pending', label: 'Chưa ping', detail: 'Chưa có kết quả ping (ping đang tắt hoặc chưa tới lượt)' };
  const detail = result.ips
    .map((ip) => `${ip.address}: ${ip.ok ? `OK ${ip.received}/${ip.sent}${ip.rttMs ? `, ${ip.rttMs.toFixed(1)} ms` : ''}` : (ip.error || 'không trả lời')}`)
    .join('\n');
  return result.ok ? { state: 'ok', label: 'Ping OK', detail } : { state: 'down', label: 'Ping not OK', detail };
}
