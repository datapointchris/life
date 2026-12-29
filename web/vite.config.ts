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
    alias: [
      { find: '@', replacement: fileURLToPath(new URL('./src', import.meta.url)) },
      // vuedraggable's package entry is a prebuilt UMD bundle with its own copy of
      // SortableJS and polyfills, which the build can neither split nor trim. Its
      // ES source imports sortablejs and vue as modules instead. The pattern matches
      // the bare name only, so the replacement path is not aliased again.
      { find: /^vuedraggable$/, replacement: 'vuedraggable/src/vuedraggable.js' },
    ],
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
