// 没续原因页的地址（#/reason?t=<签名令牌>&r=<原因>）。单独一个文件：App.tsx 在登录前就要判它，不能把页面的 schema 带进首屏。
export const REASON_PATH = '/reason'
