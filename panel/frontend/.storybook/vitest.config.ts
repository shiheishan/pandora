import { storybookTest } from '@storybook/addon-vitest/vitest-plugin'
import tailwindcss from '@tailwindcss/vite'
import { playwright } from '@vitest/browser-playwright'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'

// npm run test-storybook：每个 story 在无头 Chromium 里渲染一遍，带 play 的跑交互，
// 无障碍检查（preview.tsx 的 a11y.test = 'error'）不过即红。与 npm test 的单测分开跑。
// 这里不读 .storybook/vite.config.ts，所以 Tailwind 插件与 @/ 别名照它再写一遍（story 里的 shadcn 组件要这两样）。
export default defineConfig({
  plugins: [tailwindcss(), storybookTest({ configDir: fileURLToPath(new URL('.', import.meta.url)) })],
  resolve: { alias: [{ find: /^@\//, replacement: fileURLToPath(new URL('../src/', import.meta.url)) }] },
  test: {
    name: 'storybook',
    browser: {
      enabled: true,
      headless: true,
      provider: playwright(),
      instances: [{ browser: 'chromium' }],
    },
  },
})
