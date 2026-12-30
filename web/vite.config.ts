/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [react()],
  // Keep CRA's prefix, so prod's `REACT_APP_API_URL=… npm run build` still works.
  envPrefix: 'REACT_APP_',
  server: {
    // Reachable from other devices on the network, as Create React App's was.
    host: true,
    port: Number(process.env.PORT) || 3000,
    strictPort: true,
  },
  preview: {
    port: Number(process.env.PORT) || 3000,
    strictPort: true,
  },
  build: {
    // Caddy serves web/build in production.
    outDir: 'build',
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/setupTests.ts'],
    globals: true,
    // CRA's Jest config reset every mock before each test.
    mockReset: true,
  },
});
