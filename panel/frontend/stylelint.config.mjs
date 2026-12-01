// 样式的 lint（D3，12-01）：页面与组件的 CSS 只引用令牌，不自己写色值、px 字号、毫秒数和缓动曲线。
// 令牌本身写在 src/styles/（tokens.css、roles.css……），那里不查。
// 存量违例记在 stylelint-suppressions.json（--suppress 生成），只减不增：改到哪个文件顺手换成令牌，
// 再跑 `npx stylelint "src/**/*.css" --suppress` 把它从名单里删掉（名单里多出来的条目也会让 lint 失败）。
// 规则的来由见 docs/style/frontend.md 第 4 节「机器怎么守」。

const TOKEN_COLOR = '用颜色令牌（var(--text)、var(--surface)、color-mix(in srgb, var(--shade) 8%, transparent)……），不写色值；令牌在 src/styles/'

/** @type {import('stylelint').Config} */
export default {
  ignoreFiles: ['src/styles/**', 'dist/**', 'storybook-static/**', 'node_modules/**'],
  rules: {
    'color-no-hex': [true, { message: TOKEN_COLOR }],
    'color-named': ['never', { message: TOKEN_COLOR }],
    'function-disallowed-list': [['rgb', 'rgba', 'hsl', 'hsla', 'hwb', 'lab', 'lch', 'oklab', 'oklch'], { message: TOKEN_COLOR }],
    'declaration-property-unit-disallowed-list': [
      {
        'font-size': ['px', 'rem', 'em', 'pt'],
        '/^(transition|animation)(-duration|-delay)?$/': ['ms', 's'],
      },
      { message: '字号只用 var(--fs-*)，时长只用 var(--motion-dur-*)（src/styles/tokens.css，两种密度各一套）' },
    ],
    'media-feature-name-value-allowed-list': [
      { 'max-width': ['959px', '639px'], 'min-width': ['960px', '640px'] },
      { message: '断点只有 960 与 640 两个，写作 max-width: 959px / 639px（外框在这两处换布局，页面另起断点会出现半桌面半手机的中间态）' },
    ],
    'declaration-property-value-disallowed-list': [
      {
        '/^(transition|animation)(-timing-function)?$/': ['/cubic-bezier\\(/', '/(?<![\\w-])ease(-in|-out|-in-out)?(?![\\w-])/', '/(?<![\\w-])steps\\(/'],
        '/^transition(-property)?$/': ['/(^|[\\s,])all\\b/'],
      },
      { message: '缓动只用 var(--motion-ease-*)（转圈、进度这类匀速动画可以写 linear）；transition 写明属性，不写 all' },
    ],
  },
}
