import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'

// Storybook 与 test-storybook 用的 Vite 配置：不挂假后端、不注入主题引导脚本（preview.tsx 自己写 <html> 的属性）。
// 与面板产物一样不把资源内联成 data:（CSP 的 img-src 不放行 data: 以外的内联，旗帜雪碧图必须是独立文件）。
export default defineConfig({
  // 与工程根的 vite.config.ts 同一套：Tailwind 全站启用，@/ 指向 src
  plugins: [react(), tailwindcss()],
  resolve: { alias: [{ find: /^@\//, replacement: fileURLToPath(new URL('../src/', import.meta.url)) }] },
  define: { __APP_RELEASE__: JSON.stringify('storybook') },
  build: { assetsInlineLimit: 0 },
})
