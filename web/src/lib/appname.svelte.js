import { api } from './api.js';

export const DEFAULT_APP_NAME = 'ServerMNGT';

/** Tên hệ thống (đổi ở Settings → Chung, chỉ Quản trị). Dùng ở thanh trên cùng, trang đăng nhập, tiêu đề tab. */
export const app = $state({ name: DEFAULT_APP_NAME });

export function setAppName(name) {
  app.name = name || DEFAULT_APP_NAME;
  document.title = app.name;
}

export async function loadAppName() {
  try {
    const res = await api('/api/app-name');
    setAppName(res.name);
  } catch {
    // giữ tên mặc định
  }
}
