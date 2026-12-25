import { drawSkeleton } from '../lib/skullet'

// 外框剪影的标记只有入口页 #root 里静态放的那一份（admin/index.html、customer/index.html）。本模块在 React 接管 #root 之前
// 求值（入口的 import 先于 createRoot），这时留住那个节点；之后的加载占位把它的子节点复制进去，
// 两端各是各的形状，也不会和首帧那份写岔。复制的是 DOM 节点，不经 HTML 字符串（tests/xss-sinks.test.ts 不许新增注入点）。
// 没有这份标记的环境（测试、Storybook）画一个空的占位。
const template = typeof document === 'undefined' ? null : document.querySelector('#root > .boot-skel')

// 挂上时填一次：React 没有给这个 div 声明子节点，不会动我们放进去的；StrictMode 下回调会跑两遍，已填过就不再填
export function fillSkeleton(node: HTMLDivElement | null) {
  if (!node || !template) return
  const source = node.hasAttribute('data-on') ? template : template.querySelector('.boot-content')
  if (source && !node.hasChildNodes()) node.append(...Array.from(source.childNodes, (child) => child.cloneNode(true)))
  return drawSkeleton(node)
}

/** 脚本到齐后、外框分包或登录状态还没回来时的占位：与首帧同一份外框剪影，所以从首帧到外框挂上位置不跳。样式见 styles/boot.css。 */
export function BootSkeleton({ label }: { label: string }) {
  return <div ref={fillSkeleton} className="boot-skel" data-on="" role="status" aria-label={label} />
}
