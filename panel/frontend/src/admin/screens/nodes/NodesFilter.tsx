import { Checkbox, Select } from '../../../ui'
import { FilterPopover } from '../../kit'

/** 节点列表的「筛选」：标签与「平铺链式落地节点」 */
export function NodesFilter({
  tags,
  tag,
  onTag,
  landing,
  showLanding,
  onLanding,
  ...popover
}: {
  count: number
  onClear: () => void
  tags: readonly string[]
  tag: string
  onTag: (tag: string) => void
  /** 链式组的落地节点有几个；0 时不出「平铺」这一项 */
  landing: number
  showLanding: boolean
  onLanding: (on: boolean) => void
}) {
  // 地址里的标签可能已经没有节点在用：照样列出来，免得下拉框空着
  const options = tag && !tags.includes(tag) ? [tag, ...tags] : tags
  return (
    <FilterPopover {...popover}>
      {options.length > 0 && (
        <Select label="标签" emptyOption="不限" options={options.map((t) => ({ value: t, label: t }))} value={tag} onChange={(e) => onTag(e.target.value)} />
      )}
      {landing > 0 && <Checkbox label={`平铺链式落地节点（${landing}）`} checked={showLanding} onChange={(e) => onLanding(e.target.checked)} />}
    </FilterPopover>
  )
}
