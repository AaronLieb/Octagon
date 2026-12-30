import { defineConfig, mergeConfig } from 'vite';
import base from '../vite.config';

const port = Number(process.env.E2E_WEB_PORT);
const api = `http://127.0.0.1:${process.env.E2E_API_PORT}`;

// The app and the API share an origin, as behind Caddy in production.
export default mergeConfig(base, defineConfig({
  preview: { host: '127.0.0.1', port, strictPort: true, proxy: { '/api': { target: api, changeOrigin: false } } },
}));
