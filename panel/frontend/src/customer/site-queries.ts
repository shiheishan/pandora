import { useQuery } from '@tanstack/react-query'
// 登录前就加载（登录页、外观、站点名）：只用 zod/mini（见 core/api.ts 开头）。页面经 queries.ts 转出的同名导出取
import * as z from 'zod/mini'
import { useApi } from '../shell/runtime'
import { captchaConfigSchema } from '../ui/Captcha'

export const siteConfigSchema = z.object({
  registration_mode: z.enum(['closed', 'invite_only', 'open']),
  email_verification: z.boolean(),
  /** 找回密码开没开：没配邮件服务时为 false，用户端隐藏「忘记密码」 */
  password_reset: z.boolean(),
})

const signupConfigSchema = z.object({
  captcha: captchaConfigSchema,
  email_suffixes: z.array(z.string()),
  mail_link_login: z.boolean(),
})

export const appearanceSchema = z.object({
  site_name: z.catch(z.string(), 'Pandora'),
  theme: z.nullable(
    z.object({
      tokens: z.catch(z.object({ light: z.optional(z.record(z.string(), z.string())), dark: z.optional(z.record(z.string(), z.string())) }), {}),
      branding: z.catch(z.object({ tagline: z.optional(z.string()) }), {}),
    }),
  ),
  slots: z.catch(z.record(z.string(), z.string()), {}),
})
export type Appearance = z.output<typeof appearanceSchema>

// 匿名接口：登录页也要用
export function useSiteConfig() {
  const api = useApi()
  return useQuery({
    queryKey: ['customer', 'site-config'],
    queryFn: ({ signal }) => api.get('v1/site-config', siteConfigSchema, { auth: false, signal }),
    staleTime: 5 * 60_000,
  })
}

export function useSignupConfig() {
  const api = useApi()
  return useQuery({
    queryKey: ['customer', 'signup-config'],
    queryFn: ({ signal }) => api.get('v1/signup-config', signupConfigSchema, { auth: false, signal }),
    staleTime: 5 * 60_000,
  })
}

export function useAppearance() {
  const api = useApi()
  return useQuery({
    queryKey: ['customer', 'appearance'],
    queryFn: ({ signal }) => api.get('v1/appearance', appearanceSchema, { auth: false, signal }),
    staleTime: 5 * 60_000,
  })
}
