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

const genTsPath = process.env.PROTOBUF_GEN_PATH
  ? path.join(process.env.PROTOBUF_GEN_PATH, 'ts')
  : path.resolve(__dirname, '../protobuf/gen/ts')

const bufGenerate = () => ({
  name: 'buf-generate' as const,
  buildStart() {
    const genTsPath = process.env.PROTOBUF_GEN_PATH
      ? path.join(process.env.PROTOBUF_GEN_PATH, 'ts')
      : (() => {
        const protobufRoot = process.env.PROTOBUF_PATH ?? path.resolve(__dirname, '../protobuf')
        execSync('buf generate .', { cwd: protobufRoot, stdio: 'inherit' })
        return path.join(protobufRoot, 'gen/ts')
      })()

    const dest = path.resolve(__dirname, 'src/proto')
    cpSync(genTsPath, dest, { recursive: true })
  },
})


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
        target: 'http://localhost:5050',
        // target: 'https://franklyn.htl-leonding.ac.at',
        changeOrigin: true,
        ws: true
      },
    },
  },
  plugins: [
    vue(),
    vueDevTools(),
    bufGenerate()
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      '@proto': genTsPath,
    },
  },
})
