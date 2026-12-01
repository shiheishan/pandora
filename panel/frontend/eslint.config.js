import js from '@eslint/js'
import { defineConfig } from 'eslint/config'
import reactHooks from 'eslint-plugin-react-hooks'
import storybook from 'eslint-plugin-storybook'
import globals from 'globals'
import tseslint from 'typescript-eslint'

export default defineConfig(
  // storybook-static 是 build-storybook 的产物；.storybook 是隐藏目录，flat config 缺省不扫，要显式放进来
  { ignores: ['dist', 'node_modules', 'storybook-static', '!.storybook'] },
  js.configs.recommended,
  tseslint.configs.recommended,
  {
    files: ['src/**/*.{ts,tsx,js}'],
    languageOptions: { globals: globals.browser },
    extends: [reactHooks.configs.flat['recommended-latest']],
  },
  {
    files: ['vite.config.ts', 'eslint.config.js', 'tests/**/*.ts', 'dev/**/*.ts', '.storybook/*.ts'],
    languageOptions: { globals: globals.node },
  },
  {
    files: ['.storybook/*.tsx'],
    languageOptions: { globals: globals.browser },
    extends: [reactHooks.configs.flat['recommended-latest']],
  },
  // story 文件的写法检查（不用 renderer 包直接 import、meta 要默认导出等）
  ...storybook.configs['flat/recommended'],
  // story 名直接写中文（侧栏显示的就是它），大小写规则对中文没有意义
  { files: ['src/**/*.stories.tsx'], rules: { 'storybook/prefer-pascal-case': 'off' } },
  // Motion（规划第 9 节，用户 11-30 定）：只有 ui/motion.tsx、ui/motion-features.ts 能直接引 motion 包；
  // 出口 ui/motion 只给登录后的用户端页面（customer/Shell.tsx、customer/screens/**）与 ui/ 自己的 story。
  // 后台、公开页（customer 顶层的登录、注册、找回、首页）、shell、core 一律不许引。构建守卫在 vite.config.ts 的 motionGuard。
  {
    files: ['src/**/*.{ts,tsx}'],
    ignores: ['src/ui/motion.tsx', 'src/ui/motion-features.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            { regex: '^(motion|framer-motion|motion-dom)(/.*)?$', message: '只经 ui/motion 用 Motion（LazyMotion + m），不直接引 motion 包。' },
            { regex: '(^|/)ui/motion(-features)?$|^\\./motion(-features)?$', message: 'Motion 只给登录后的用户端页面用（customer/Shell.tsx、customer/screens/**）；后台与公开页只用 CSS 动效令牌。' },
          ],
        },
      ],
    },
  },
  // 登录前就加载的文件只许用 zod/mini（D3，12-01）：完整版 zod 进了入口块就是约 70 KB，后台首屏预算（panel/web/app_test.go）会被吃光。
  // 清单与 .agents/rules/frontend-shells.md「首屏分包」的登录前文件一致；Motion 的两条照抄上一块（同一条规则后写的整条覆盖前面的）。
  {
    files: [
      'src/core/api.ts',
      'src/core/second-factor.ts',
      'src/ui/Captcha.tsx',
      'src/shell/ChallengeDialog.tsx',
      'src/admin/{main,App,LoginPage,login-form,ShellLoader,site-name}.{ts,tsx}',
      'src/customer/{main,App,AuthPage,MailLinkLogin,PasswordReset,SiteBrand,Captcha,site-queries,appearance,entry-links,home}.{ts,tsx}',
    ],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [{ name: 'zod', message: '登录前就加载的文件只用 zod/mini（import * as z from \'zod/mini\'），完整版 zod 会整个进入口块。' }],
          patterns: [
            { regex: '^(motion|framer-motion|motion-dom)(/.*)?$', message: '只经 ui/motion 用 Motion（LazyMotion + m），不直接引 motion 包。' },
            { regex: '(^|/)ui/motion(-features)?$|^\\./motion(-features)?$', message: 'Motion 只给登录后的用户端页面用（customer/Shell.tsx、customer/screens/**）；后台与公开页只用 CSS 动效令牌。' },
          ],
        },
      ],
    },
  },
  {
    files: ['src/customer/Shell.tsx', 'src/customer/screens/**/*.{ts,tsx}', 'src/ui/*.stories.tsx'],
    rules: {
      'no-restricted-imports': [
        'error',
        { patterns: [{ regex: '^(motion|framer-motion|motion-dom)(/.*)?$', message: '只经 ui/motion 用 Motion（LazyMotion + m），不直接引 motion 包。' }] },
      ],
    },
  },
)
