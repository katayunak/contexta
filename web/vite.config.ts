import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// The Go API listens on 127.0.0.1:8080 by default (CONTEXTA_ADDR).
// The dev server proxies /api there, so the browser only talks to one origin.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:8080',
    },
  },
});
