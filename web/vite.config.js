import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { mkdirSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

// go:embed cần web/dist tồn tại kể cả khi chưa build → giữ lại .gitkeep sau mỗi lần build.
const keepDist = {
  name: 'keep-dist-gitkeep',
  apply: 'build',
  closeBundle() {
    const dir = fileURLToPath(new URL('./dist/', import.meta.url));
    mkdirSync(dir, { recursive: true });
    writeFileSync(dir + '.gitkeep', '');
  },
};

export default defineConfig({
  plugins: [svelte(), keepDist],
  server: {
    proxy: { '/api': process.env.API_URL ?? 'http://localhost:8080' },
  },
  test: {
    include: ['src/**/*.test.js'],
  },
});
