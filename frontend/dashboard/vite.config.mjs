import { resolve } from 'node:path'
import { defineConfig } from 'vite'

export default defineConfig({
  publicDir: false,
  build: {
    outDir: resolve(import.meta.dirname, '../../internal/web/assets/dashboard'),
    emptyOutDir: true,
    cssCodeSplit: false,
    sourcemap: false,
    lib: {
      entry: resolve(import.meta.dirname, './src/main.js'),
      formats: ['es'],
      fileName: () => 'dashboard.js',
    },
  },
})
