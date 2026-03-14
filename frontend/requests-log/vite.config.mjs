import { resolve } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  publicDir: false,
  define: {
    'process.env.NODE_ENV': JSON.stringify('production'),
    __VUE_OPTIONS_API__: true,
    __VUE_PROD_DEVTOOLS__: false,
    __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: false,
  },
  resolve: {
    alias: {
      vue: 'vue/dist/vue.esm-browser.prod.js',
    },
  },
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
