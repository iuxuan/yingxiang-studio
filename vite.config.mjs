import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';

export default defineConfig({
  plugins: [vue()],
  base: './',
  server: { proxy: { '/api': { target: 'http://127.0.0.1:8081', changeOrigin: false } } },
  preview: { proxy: { '/api': { target: 'http://127.0.0.1:8081', changeOrigin: false } } },
  build: { outDir: 'dist', emptyOutDir: true },
});
