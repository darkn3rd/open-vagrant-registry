import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// In development the Go server runs on :8080 and Vite proxies everything
// that is not the UI to it.
const backend = process.env.OVR_DEV_BACKEND ?? 'http://localhost:8080'
const proxied = ['/vagrant/2022-09-30', '/api', '/ovr', '/auth', '/oauth2', '/_storage']

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { '@': path.resolve(import.meta.dirname, 'src') } },
  build: {
    // Embedded into the Go binary by internal/web.
    outDir: '../internal/web/dist',
    emptyOutDir: true,
  },
  server: {
    proxy: Object.fromEntries(proxied.map((p) => [p, { target: backend, changeOrigin: false }])),
  },
})
