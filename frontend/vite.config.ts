import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'

const version = process.env.VITE_VERSION || 'dev'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: { '@novnc-internals': fileURLToPath(new URL('./node_modules/@novnc/novnc/core', import.meta.url)) }
  },
  define: {
    'import.meta.env.VITE_VERSION': JSON.stringify(version)
  },
  // esnext everywhere so the dev server's esbuild transform also accepts
  // top-level await (used by @novnc/novnc). `build.target` alone only affects
  // the production bundle; without this the `wails3 dev` Vite server crashes.
  build: {
    target: 'esnext',
    rollupOptions: {
      output: {
        // 重型依赖独立成 chunk：首屏只加载 vue 核心 + 壳，终端/编辑器/远程协议按需缓存
        manualChunks(id: string) {
          if (!id.includes('node_modules')) return
          if (id.includes('element-plus')) return 'vendor-element'
          if (id.includes('@xterm') || id.includes('xterm')) return 'vendor-xterm'
          if (id.includes('codemirror') || id.includes('@lezer')) return 'vendor-codemirror'
          if (id.includes('@novnc')) return 'vendor-novnc'
          if (id.includes('spice-html5')) return 'vendor-spice'
          if (id.includes('ironrdp')) return 'vendor-rdp'
          if (id.includes('@vue') || id.includes('/vue/') || id.includes('pinia')) return 'vendor-vue'
          return 'vendor-misc'
        }
      }
    }
  },
  esbuild: {
    target: 'esnext'
  },
  // NOTE: no optimizeDeps target needed on Vite 8 (rolldown pre-bundling does
  // no syntax downleveling, so TLA in deps passes through untouched; the old
  // optimizeDeps.esbuildOptions.target is deprecated and has no rolldown
  // equivalent).
  server: {
    host: '127.0.0.1',
    port: 34115,
    strictPort: true
  }
})
