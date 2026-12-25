import { useState } from 'react'
import { Btn } from '../kit/Btn'
import { Sheet } from '../kit/Sheet'
import css from './RenewSheet.module.css'
import { linkHost } from './logic'
import { useCopy } from './useCopy'

/**
 * 分销客户的续费：先去店家付款，再把订阅链接发给店家（店家在分销中心「按链接续费」，链接不变）。
 * 页面不知道付没付款，「打开店铺」点过就把下一步变成主按钮，不断言已付。
 */
export function RenewSheet({ open, onClose, shop, link }: { open: boolean; onClose: () => void; shop: string; link: string }) {
  const [visited, setVisited] = useState(false)
  const { state, copy } = useCopy(link)
  return (
    <Sheet open={open} onClose={onClose} title="续费">
      <ol className={css.steps}>
        <li>
          <span className={css.no} aria-hidden="true">
            1
          </span>
          <div>
            <b>去店家付款</b>
            <p>将打开 {linkHost(shop)}</p>
            {shop.startsWith('http://') && <p className={css.insecure}>这个网站没有加密，页面可能被人偷看或改动。付款前先和店家核对收款方。</p>}
            <Btn full tone={visited ? 'soft' : 'primary'} href={shop} target="_blank" rel="noopener noreferrer" onClick={() => setVisited(true)}>
              {visited ? '再次打开店铺' : '打开店铺'}
            </Btn>
          </div>
        </li>
        <li>
          <span className={css.no} aria-hidden="true">
            2
          </span>
          <div>
            <b>把订阅链接发给店家</b>
            <p>店家靠它找到你这一份。只发给店家，别发给别人。</p>
            <Btn full tone={visited ? 'primary' : 'soft'} onClick={copy}>
              {state === 'done' ? '已复制' : '复制订阅链接'}
            </Btn>
            {state === 'failed' && (
              <p role="status" className={css.manual}>
                复制失败，长按选中：{link}
              </p>
            )}
          </div>
        </li>
      </ol>
    </Sheet>
  )
}
