import { clsx, type ClassValue } from 'clsx'
import { extendTailwindMerge } from 'tailwind-merge'

/** 字号角色（styles/tailwind.css 的 --text-*）。tailwind-merge 不认识自定义字号，会把 text-title 当成文字颜色，
 * 和 text-foreground 写在一起时丢掉其中一个，所以在这里登记。 */
export const TEXT_ROLES = ['figure-lg', 'figure', 'title', 'heading', 'body', 'label', 'caption'] as const

const twMerge = extendTailwindMerge({ extend: { classGroups: { 'font-size': [{ text: [...TEXT_ROLES] }] } } })

/** 拼类名：clsx 处理条件与数组，tailwind-merge 让后写的工具类盖掉先写的同类（shadcn 组件的约定写法）。 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}
