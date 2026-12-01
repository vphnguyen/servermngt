const KEY = 'servermngt-theme';

function systemTheme() {
  return matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

/** Theme đang hiển thị: lựa chọn đã lưu, nếu không có thì theo hệ điều hành. */
export function currentTheme() {
  return document.documentElement.dataset.theme || systemTheme();
}

export function initTheme() {
  try {
    const saved = localStorage.getItem(KEY);
    if (saved === 'light' || saved === 'dark') document.documentElement.dataset.theme = saved;
  } catch {
    /* localStorage có thể bị chặn: dùng theme hệ điều hành */
  }
}

export function setTheme(theme) {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem(KEY, theme);
  } catch {
    /* bỏ qua */
  }
}
