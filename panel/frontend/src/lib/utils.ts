import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

/** 拼类名：clsx 处理条件与数组，tailwind-merge 让后写的工具类盖掉先写的同类（shadcn 组件的约定写法）。 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}
