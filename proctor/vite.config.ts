import { fileURLToPath, URL } from 'node:url'

import { load } from "js-yaml"
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'
import { execSync, execFileSync } from 'node:child_process'
import path from 'path'
import { cpSync, readFileSync } from 'fs'

const version = execFileSync("scripts/franver3.sh", {
  encoding: "utf-8",
  cwd: path.resolve(__dirname, '..'),
}).trim()

// https://vite.dev/config/
export default defineConfig({
  define: {
    __APP_VERSION__: JSON.stringify(version),
    __APP_CHANGELOG__: (() => {
      return load(readFileSync('../changelog.yaml', 'utf-8'))
    })(),
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        ws: true,
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
    },
  },
  plugins: [
    vue(),
    vueDevTools(),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@proto': fileURLToPath(new URL('./src/proto', import.meta.url)),
    },
  },
})
