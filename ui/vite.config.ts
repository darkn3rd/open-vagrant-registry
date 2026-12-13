import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'
import { parse } from 'yaml'

// In development the Go server runs on :8080 and Vite proxies everything
// that is not the UI to it.
const backend = process.env.OVR_DEV_BACKEND ?? 'http://localhost:8080'
const proxied = ['/vagrant/2022-09-30', '/api', '/ovr', '/auth', '/oauth2', '/_storage']

/** Lets the UI import .yaml files (the text in src/locales) as objects. */
function yaml(): Plugin {
  return {
    name: 'ovr-yaml',
    transform(code, id) {
      if (!/\.ya?ml$/.test(id)) return
      return { code: `export default ${JSON.stringify(parse(code))}`, map: null }
    },
  }
}

export default defineConfig({
  plugins: [yaml(), react(), tailwindcss()],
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
