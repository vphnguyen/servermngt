export class ApiError extends Error {
  constructor(status, message, data = null) {
    super(message);
    this.status = status;
    /** Toàn bộ phản hồi JSON (ví dụ import lỗi trả kèm `result`). */
    this.data = data;
  }
}

/** Phát khi API trả 401 ở giữa phiên → App quay về màn hình đăng nhập. */
export const UNAUTHORIZED_EVENT = 'servermngt:unauthorized';

/**
 * Gọi API JSON. Request ghi luôn gửi Content-Type JSON (server dùng để chống CSRF).
 * @param {string} path
 * @param {{ method?: string, body?: unknown, silent401?: boolean }} [opts]
 */
export async function api(path, { method = 'GET', body, silent401 = false } = {}) {
  const headers = {};
  if (method !== 'GET') headers['Content-Type'] = 'application/json';
  let res;
  try {
    res = await fetch(path, {
      method,
      headers,
      credentials: 'same-origin',
      body: method !== 'GET' ? JSON.stringify(body ?? {}) : undefined,
    });
  } catch {
    throw new ApiError(0, 'Không kết nối được máy chủ');
  }
  let data = null;
  if (res.status !== 204) {
    try {
      data = await res.json();
    } catch {
      /* phản hồi không phải JSON */
    }
  }
  if (!res.ok) {
    if (res.status === 401 && !silent401) dispatchEvent(new Event(UNAUTHORIZED_EVENT));
    throw new ApiError(res.status, data?.error ?? `Lỗi ${res.status}`, data);
  }
  return data;
}
