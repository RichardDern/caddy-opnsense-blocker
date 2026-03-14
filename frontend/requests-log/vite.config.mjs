import { resolve } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  publicDir: false,
  build: {
    outDir: resolve(import.meta.dirname, '../../internal/web/assets/requests-log'),
    emptyOutDir: true,
    cssCodeSplit: false,
    sourcemap: false,
    lib: {
      entry: resolve(import.meta.dirname, './src/main.js'),
      formats: ['es'],
      fileName: () => 'requests-log.js',
    },
    rollupOptions: {
      output: {
        assetFileNames: assetInfo => {
          if ((assetInfo.name || '').endsWith('.css')) {
            return 'requests-log.css'
          }
          return 'assets/[name][extname]'
        },
      },
    },
  },
})
