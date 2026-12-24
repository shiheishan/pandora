// motion 的动画引擎（含布局动画），一百来 KB。只由外框（customer/Shell.tsx）引用：外框是登录后才下载的分包，引擎跟着它走，
// 不进登录页的首屏（体积预算见 panel/web/app_test.go）。不异步取：进场动效的初始状态是透明，引擎晚到或取不到时内容会看不见；
// 跟着外框一起下载，取不到就是外框取不到，由外框的错误边界提示刷新。登录页会用到的模块不要引用它。
export { domMax as default } from 'motion/react'
