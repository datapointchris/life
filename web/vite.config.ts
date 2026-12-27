import { defineConfig, type ProxyOptions } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'
import { jsonImporter } from './sass-json-importer'

// The dev server stands where production's web container does: it serves the
// page and sends the API's paths to the API, so the page calls `/api/v1` on its
// own origin in every environment. The paths are the ones web/Caddyfile.docker
// sends to the API. It also adds the Life-Edge-Secret that production's edge
// adds after its login, so each request runs as the person.
const apiUpstream = `http://${process.env.LIFE_API_UPSTREAM || 'api:8000'}`
const edgeSecret = process.env.LIFE_EDGE_SECRET
const toTheApi: ProxyOptions = {
  target: apiUpstream,
  headers: edgeSecret ? { 'Life-Edge-Secret': edgeSecret } : {},
}

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  css: {
    preprocessorOptions: {
      scss: {
        loadPaths: [fileURLToPath(new URL('./src/assets/sass', import.meta.url))],
        importers: [jsonImporter],
      },
    },
  },
  server: {
    host: '0.0.0.0',
    port: 5173,
    strictPort: true,
    proxy: {
      '/api/': toTheApi,
      '/.well-known/': toTheApi,
      '^/health$': toTheApi,
    },
  },
})
