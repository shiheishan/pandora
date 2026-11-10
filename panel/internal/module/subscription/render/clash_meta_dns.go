package render

// Clash Meta 内置模板的 dns 段数据：沿用七七云旧模板（Xboard 库里存的那份）的写法。
// 多路 nameserver（UDP、DoH、DoT、h3）由 mihomo 并发查询取最快的，单一 DoH 不通时不会整体卡住；
// nameserver-policy 按域名分流：AI、海外常用站点的解析经对应策略组（组名与 clashMetaGroups 一致），国内站点只走国内 DoH。
// 不引用 rule-set 与 geosite（见 clash_meta.go 的说明）。

const clashMetaDefaultNameserver = `[223.5.5.5, 119.29.29.29, 180.76.76.76, 182.254.118.118, 180.184.2.2]`

