import { fileURLToPath, URL } from 'node:url'

import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue(), vueDevTools()],
  server: {
    proxy: {
      // The API in the local k3d cluster. Its gateway routes on the Host header, which is set here
      // because Node may not resolve *.localhost names.
      '/api': { target: 'http://localhost', headers: { host: 'simc.k3d.localhost' } },
    },
  },
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
})
