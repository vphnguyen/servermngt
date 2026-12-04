<script>
  import { currentTheme, setTheme } from './theme.js';

  let theme = $state(currentTheme());

  function toggle() {
    theme = theme === 'dark' ? 'light' : 'dark';
    setTheme(theme);
  }
</script>

<button onclick={toggle} title="Đổi giao diện sáng/tối" aria-label="Đổi giao diện sáng/tối">
  {theme === 'dark' ? '☀ Sáng' : '☾ Tối'}
</button>
