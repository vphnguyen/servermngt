import { api } from './api.js';

export const DEFAULT_APP_NAME = 'ServerMNGT';

/** Tên hệ thống (đổi ở Settings → Chung, chỉ Quản trị). Dùng ở thanh trên cùng, trang đăng nhập, tiêu đề tab. */
export const app = $state({ name: DEFAULT_APP_NAME, version: "" });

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

/** Version của bản đang chạy (đặt lúc build), hiện ở thanh trên cùng và trang đăng nhập. */
export async function loadVersion() {
  try {
    const res = await api('/api/version');
    app.version = res.version ?? '';
  } catch {
    // không hiện version
  }
}
