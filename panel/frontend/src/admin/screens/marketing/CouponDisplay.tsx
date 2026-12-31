import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Checkbox, Switch, useToast } from '../../../ui'
import local from './Coupons.module.css'
import { COUPON_AUDIENCES, DEFAULT_COUPON_AUDIENCE, sameAudience, toggleAudience } from './logic'
import { useFailure, useInvalidateMarketing } from './queries'
import { okResponse, type Coupon } from './schemas'

/**
 * 券详情里的「在用户端展示」（POST v1/coupons/:id/display）：勾给哪几类人看。
 * 打开时缺省勾新客、已过期、月付在用三类：不弹给本来就会按这个价买的人。
 */
export function CouponDisplay({ coupon }: { coupon: Coupon }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateMarketing()
  const [picked, setPicked] = useState<readonly string[]>(coupon.display_audience)

  const save = useMutation({
    mutationFn: (audience: readonly string[]) => api.post(`v1/coupons/${coupon.id}/display`, okResponse, { body: { audience } }),
    onSuccess: (_, audience) => {
      toast(audience.length > 0 ? `${coupon.code} 已在用户端展示` : `${coupon.code} 不再在用户端展示`)
      void invalidate()
    },
    onError: (error) => fail(error),
  })

  const on = picked.length > 0
  const dirty = !sameAudience(picked, coupon.display_audience)

  return (
    <>
      <div className={local.section}>在用户端展示</div>
      <div className={local.displayBox}>
        <Switch
          label="登录后弹一次，之后放在选购页顶部"
          checked={on}
          disabled={save.isPending}
          onChange={() => setPicked(on ? [] : DEFAULT_COUPON_AUDIENCE)}
        />
        {on && (
          <div className={local.displayAudience} role="group" aria-label="展示给谁">
            {COUPON_AUDIENCES.map((a) => (
              <Checkbox
                key={a.value}
                label={`${a.label}：${a.hint}`}
                checked={picked.includes(a.value)}
                disabled={save.isPending}
                onChange={(e) => setPicked(toggleAudience(picked, a.value, e.target.checked))}
              />
            ))}
          </div>
        )}
        {on && <div className={local.displayNote}>还要「安全 → 开关」里的「用户端展示优惠券」开着才生效。</div>}
        {dirty && (
          <div className={local.displayActions}>
            <Button onClick={() => setPicked(coupon.display_audience)} disabled={save.isPending}>
              撤销
            </Button>
            <Button variant="primary" busy={save.isPending} onClick={() => save.mutate(picked)}>
              保存
            </Button>
          </div>
        )}
      </div>
    </>
  )
}
