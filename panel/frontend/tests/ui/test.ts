import { chromium, test as base, type Browser } from '@playwright/test'

/** 界面守卫各文件共用的 test：带收尾与显示滚动条的浏览器两个夹具 */
export const test = base.extend<{ closeContexts: void; scrollbars: Browser }>({
  // 每条用例在共用浏览器里开的上下文（openApp 每次新开一个、登录、停在应用里），用例结束时由夹具关掉，失败、超时也关。
  // 每个 worker 的浏览器依次跑分到它的用例，不关的话前面每一条的应用都还开着（轮询、实时事件流照跑），越往后内存越紧：
  // 3.8G、没有 swap 的 orb 上跑到佣金页、工单页那几条时导航 30 秒超时或进程被 OOM 杀掉（12-07）
  closeContexts: [
    async ({ browser }, use) => {
      await use()
      await Promise.all(browser.contexts().map((c) => c.close()))
    },
    { auto: true },
  ],
  // 无头 Chromium 缺省藏滚动条，列表自己的滚动条不占宽；要量的用例用这个显示滚动条的浏览器，用完（含失败）由夹具关掉
  // eslint-disable-next-line no-empty-pattern
  scrollbars: async ({}, use) => {
    const browser = await chromium.launch({ ignoreDefaultArgs: ['--hide-scrollbars'] })
    await use(browser)
    await browser.close()
  },
})
