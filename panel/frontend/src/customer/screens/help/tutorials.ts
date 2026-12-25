import type { AppName } from '../common/apps'
import type { Device } from '../common/clients'
import type { GuideText } from '../common/app-update'
import flclashTimes from './videos/flclash.json'
import flclashVideo from './videos/flclash.mp4'
import flclashPoster from './videos/flclash.webp'

// ---------------------------------------------------------------------------
// 帮助中心内置的 App 教程（#/help?tutorial=<代号>）：每个平台只做首推的一个 App。画面有两种：
// - 视频（FlClash）：照真 App 还原的界面录成一段完整操作（dev/tutorial/，npm run tutorial:record 重录到 help/videos/），
//   步骤跟着视频走。每步的起点取自一起录出来的 json，名字对应 dev/tutorial/<App>.js 里的 chapter
// - 示意图（其余两篇，还没换成视频）：每一步一张图（help/mocks/），「播放演示」按步自动走
//
// App 自己的按钮名、页面名照它的简体中文界面原样写，登记成 { button }（用户 10-08 定的例外，禁用词守卫
// tests/mock-customer-wording.test.ts 只放行本文件和 common/app-update.ts 里 button 的值）；带禁用词的另给 note，
// 第一次出现时补半句我们的叫法。出处（12-25 核过）：
// - FlClash v0.9.5：官方 Linux 包在手机宽度下整个走过一遍，长按菜单拿它的源码在安卓触摸下跑过，系统授权框看源码。停在这一版：
//   0.9.6 起换了新写的内核，用户反馈还不稳（xiaobai 12-25 定）。第一次打开要把一段声明一字不差抄进去；这时收到的一键
//   添加链接会留着，过完声明才弹确认框
// - Clash Verge Rev 源码 src/locales/zh/*.json（订阅文件链接、导入、系统代理、虚拟网卡模式、统一延迟）
// - stash.wiki「快速上手」与多篇带截图的教程（设置 → 配置文件 → 从 URL 下载 → 下载；策略组；首页「启动」）
// 下载地址、发布页与图标和「添加到 App」、订阅导入页共用一份：screens/common/apps.ts 的 APPS。
// ---------------------------------------------------------------------------

export const TUTORIAL_PARAM = 'tutorial'

export type TutorialId = 'flclash' | 'clash-verge' | 'stash'

interface Step {
  title: string
  text: GuideText
}

/** 示意图画哪一屏、圈出哪个按钮（mocks 里的 hit 名） */
export interface MockStep extends Step {
  screen: string
  hit?: string
}

/** 这一步在视频里从第几秒开始 */
export interface VideoStep extends Step {
  at: number
}

export interface TutorialVideo {
  src: string
  poster: string
  /** 秒 */
  duration: number
}

interface TutorialBase {
  id: TutorialId
  /** apps.ts 的 APPS 里的名字 */
  app: AppName
  /** 页面上叫它什么（Clash Verge Rev 在导入页叫 Clash Verge） */
  name: string
  /** 目录里的一行 */
  label: string
  /** 下载按钮按这几个系统给 */
  devices: readonly Device[]
  intro: string
  /** 下载区下面的一句：付费、芯片、装不上怎么办 */
  installNote: string
  /** 一键添加后从第几步接着看（跳过粘贴那几步）；步骤本身就从一键添加讲起的为 null */
  oneTapResume: number | null
  tips: readonly GuideText[]
}

export type MockTutorial = TutorialBase & { video?: undefined; frame: 'phone' | 'desktop'; steps: readonly MockStep[] }
export type VideoTutorial = TutorialBase & { video: TutorialVideo; steps: readonly VideoStep[] }
export type Tutorial = MockTutorial | VideoTutorial

const COPY_STEP: MockStep = {
  title: '复制你的链接',
  text: ['在「我的套餐」里，点链接那一行的', { button: '复制' }],
  screen: 'ours',
  hit: 'copy',
}

const FLCLASH: VideoTutorial = {
  id: 'flclash',
  app: 'FlClash',
  name: 'FlClash',
  label: '安卓 · FlClash',
  devices: ['android'],
  intro: '安卓首推，免费开源',
  installNote: '老手机装不上，到发布页下 armv7 版',
  oneTapResume: null,
  video: { src: flclashVideo, poster: flclashPoster, duration: flclashTimes.duration },
  // 画面已经演了一遍，文字只留照着点的那几下（xiaobai 12-25：文字太多，只留关键的）
  steps: [
    {
      at: flclashTimes.steps.import,
      title: '一键添加',
      text: ['装好后，在「我的套餐」点', { button: '添加到 App' }, '，再点 FlClash 的', { button: '添加' }],
    },
    {
      at: flclashTimes.steps.agree,
      title: '第一次打开，过声明',
      text: ['点', { button: '同意' }, '，长按那段话', { button: '全选' }, '、', { button: '复制' }, '，再', { button: '粘贴' }, '到下面的框'],
    },
    {
      at: flclashTimes.steps.confirm,
      title: '确认添加',
      text: ['弹出', { button: '添加配置' }, '，点', { button: '确定' }],
    },
    {
      at: flclashTimes.steps.node,
      title: '选线路',
      text: ['在', { button: '代理' }, '里点闪电测速，选数字小的'],
    },
    {
      at: flclashTimes.steps.start,
      title: '启动',
      text: ['在', { button: '仪表盘' }, '点蓝色圆钮，弹窗点', { button: '允许' }, '、', { button: '确定' }],
    },
  ],
  tips: [],
}

const CLASH_VERGE: MockTutorial = {
  id: 'clash-verge',
  app: 'Clash Verge',
  name: 'Clash Verge Rev',
  label: '电脑 · Clash Verge Rev',
  devices: ['windows', 'mac'],
  frame: 'desktop',
  intro: 'Windows 和 Mac 首推：免费、开源。',
  installNote: 'Mac 第一次打开提示无法验证开发者：到「系统设置 → 隐私与安全性」点「仍要打开」。',
  oneTapResume: 4,
  steps: [
    COPY_STEP,
    {
      title: '粘贴到「订阅」页',
      text: ['打开 Clash Verge Rev，点左边的', { button: '订 阅' }, '，把链接粘贴到最上面的', { button: '订阅文件链接' }, '输入框，点', { button: '导入', note: '就是添加' }],
      screen: 'profiles-empty',
      hit: 'import',
    },
    {
      title: '确认用的是这一份',
      text: '下面多出一张卡片，名字是你的套餐，带已用流量和到期时间。卡片是高亮的就对了；没高亮就点一下它',
      screen: 'profiles',
      hit: 'card',
    },
    {
      title: '选线路',
      text: ['点左边的', { button: '代 理' }, '，最上面保持', { button: '规则' }, '，展开节点选择那一组，点一条线路；点闪电图标', { button: '延迟测试' }, '能看哪条快'],
      screen: 'proxies',
      hit: 'node',
    },
    {
      title: '打开系统代理',
      text: ['点左边的', { button: '设 置' }, '，打开', { button: '系统代理' }, '。浏览器等大多数 App 这样就能用了'],
      screen: 'settings',
      hit: 'sysproxy',
    },
    {
      title: '个别 App 还是连不上',
      text: ['游戏、命令行这类不认系统代理的，再打开', { button: '虚拟网卡模式' }, '。第一次要按提示安装服务，装好后开关才能打开'],
      screen: 'settings',
      hit: 'tun',
    },
    {
      title: '连上了',
      text: ['回到', { button: '首 页' }, '，能看到当前节点和网速在跳，就能上网了。关掉窗口它还在后台运行，要停就在右下角（Mac 在屏幕顶部）的图标菜单里关掉系统代理'],
      screen: 'home',
      hit: 'current',
    },
  ],
  tips: [
    ['设置里的', { button: '统一延迟' }, '打开后，线路的延迟数字更接近真实体验，可以开'],
    ['节点不对或过期了，回到', { button: '订 阅' }, '，在卡片上点刷新图标更新一次'],
  ],
}

const STASH: MockTutorial = {
  id: 'stash',
  app: 'Stash',
  name: 'Stash',
  label: '苹果 · Stash',
  devices: ['ios'],
  frame: 'phone',
  intro: 'iPhone 和 iPad 首推：界面简单，规则和电脑上的 Clash Verge Rev 一样。',
  installNote: '付费 App，国区 App Store 搜不到，要用外区（如美区）Apple ID 购买。',
  oneTapResume: 6,
  steps: [
    COPY_STEP,
    {
      title: '打开「配置文件」',
      text: ['打开 Stash，点底部的', { button: '设置' }, '，再点最上面的', { button: '配置文件' }],
      screen: 'settings',
      hit: 'profiles',
    },
    {
      title: '从 URL 下载',
      text: ['在配置列表里点', { button: '从 URL 下载' }],
      screen: 'profile-list',
      hit: 'url',
    },
    {
      title: '粘贴链接并下载',
      text: ['把刚才复制的链接粘贴进输入框，点', { button: '下载' }],
      screen: 'download',
      hit: 'download',
    },
    {
      title: '选中这一份',
      text: '列表里多出一行，名字是你的套餐。点它，右边的勾移到它上面才算选中（勾还在 Default 上时 Stash 用的不是你的线路）',
      screen: 'profile-list-new',
      hit: 'new',
    },
    {
      title: '选线路',
      text: ['点底部的', { button: '策略组' }, '，展开节点选择那一组，点一条线路，前面出现勾就选好了；组名右边的闪电图标能测每条的延迟'],
      screen: 'policy',
      hit: 'node',
    },
    {
      title: '启动',
      text: ['点底部的', { button: '首页' }, '，左上角应该是你的套餐名，点右上角的', { button: '启动' }, '。第一次会请求添加 VPN 配置，点', { button: '允许' }, '再输锁屏密码'],
      screen: 'home',
      hit: 'start',
    },
    {
      title: '连上了',
      text: ['按钮变成绿色的', { button: '断开' }, '、状态栏出现 VPN，就能上网了。用完点', { button: '断开' }],
      screen: 'home-on',
      hit: 'start',
    },
  ],
  tips: [
    ['出站模式保持', { button: '规则模式' }, '：国内网站直连、国外的走线路。首页的覆写、MitM 这些开关不用动'],
    ['节点不对或过期了，回到', { button: '配置文件' }, '，对着你的配置左滑或长按，点更新'],
  ],
}

export const TUTORIALS: readonly Tutorial[] = [FLCLASH, CLASH_VERGE, STASH]

/** 每个设备首推的那一篇 */
export const tutorialFor = (device: Device): Tutorial => (device === 'android' ? FLCLASH : device === 'ios' ? STASH : CLASH_VERGE)

/** 地址里的代号；不认识的返回 null（当作没指定） */
export const parseTutorial = (raw: string | null): Tutorial | null => TUTORIALS.find((t) => t.id === raw) ?? null
