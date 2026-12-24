# 后台操作配方

prod-admin skill 的配方：7 种常见的后台操作各一份可照抄的步骤文件。`<…>` 是占位符，换成 `get` 读到的真值（id、`row_version`、现在的值）；`reason` 换成这次 xiaobai 的原话出处。金额是整数分。流程、三类与字段说明见同目录 `SKILL.md`。

先把要用到的现状存成文件（只读），后面的 jq 从这些文件拼请求体：

```bash
exit 1  # 示例，勿执行：单独复制要用的那一条，替换 <…> 后再跑
mkdir -p .amp/in/orb-backup/admin-op/steps   # 下面的 jq 都在这个目录里跑
bash .agents/skills/prod-admin/admin-op.sh get /plans > .amp/in/orb-backup/admin-op/steps/plans.json
bash .agents/skills/prod-admin/admin-op.sh get /plans/<套餐 id> > .amp/in/orb-backup/admin-op/steps/plan-<套餐 id>.json
bash .agents/skills/prod-admin/admin-op.sh get /payment-providers > .amp/in/orb-backup/admin-op/steps/providers.json
```

## 1. 标推荐、调排序（直接做）

前端：套餐行内开关 `plans/list-actions.ts` 的 `flippedSalesBody` → `plans/form.ts` 的 `salesBody`；排序 `PlanList.tsx` 的 `PUT v1/plans/order`（整表，按新顺序传全部套餐 id）。销售那一步另外四项照现状原样带上，才算直接做。

```json
{
  "reason": "xiaobai <日期> 在 <线程或消息> 里要的：<原话>",
  "steps": [
    {
      "title": "「<套餐名>」标为推荐",
      "summary": "<套餐名>：推荐 关 → 开（只改推荐，其余销售开关原样）",
      "method": "PUT",
      "path": "/plans/<套餐 id>/sales",
      "body": {
        "expected_row_version": <row_version>,
        "visibility": "<现在的 visibility>",
        "visible_group_ids": [<现在的 visible_group_ids>],
        "allow_new_purchase": <现在的值>,
        "allow_renewal": <现在的值>,
        "allow_upgrade": <现在的值>,
        "recommended": true
      },
      "read": { "method": "GET", "path": "/plans/<套餐 id>", "pick": ".plan | {recommended, row_version}" },
      "before": ".recommended == false and .row_version == <row_version>",
      "after": ".recommended == true",
      "undo": "同一步把 recommended 改回 false（expected_row_version 用当时的值）"
    },
    {
      "title": "选购页排序",
      "summary": "套餐顺序：<改前前三个> … → <改后前三个> …",
      "method": "PUT",
      "path": "/plans/order",
      "body": { "ids": ["<新顺序的第 1 个 id>", "<第 2 个>", "<…全部套餐，一个不漏>"] },
      "read": { "method": "GET", "path": "/plans", "pick": "[.plans[].id]" },
      "before": ". == [\"<改前顺序，照 plans.json>\"]",
      "after": ".[0] == \"<新顺序的第 1 个 id>\"",
      "undo": "PUT /plans/order，ids 换回记录里「改前」的顺序"
    }
  ]
}
```

## 2. 给套餐加一档价（本人点）

前端：套餐详情整张表单 `plans/form.ts` 的 `editBody(editForm(p))`：六档全发（不卖的那档是 null），用量、线路、加油包、流量重置原样带回，非指针字段漏了会被清零，所以从 `get` 的结果整张拼。一个套餐一份计划（第二次写会撞 `row_version`），三档专线就是三份。

```bash
exit 1  # 示例，勿执行：单独复制要用的那一条，替换 <…> 后再跑
jq --arg id <套餐 id> --argjson month <月付价，分> --arg reason '<来由>' '.plan as $p | {reason: $reason, steps: [{
  title: "「\($p.name)」加月付价", summary: "\($p.name)：每月 不卖 → ¥\($month / 100)（只影响之后的购买）",
  method: "PUT", path: "/plans/\($id)",
  body: {expected_row_version: $p.row_version, name: $p.name, description: $p.description,
    visibility: $p.visibility, visible_group_ids: ($p.visible_group_ids // []),
    allow_new_purchase: $p.allow_new_purchase, allow_renewal: $p.allow_renewal, allow_upgrade: $p.allow_upgrade, recommended: $p.recommended,
    reset: ($p.reset | if . == null then null else {price, limit} end),
    traffic_bytes: $p.traffic_bytes, max_devices: $p.max_devices, max_conns: $p.max_conns, throttle_kbps: $p.throttle_kbps,
    pool_ids: $p.pool_ids, boosts: [$p.boosts[] | {traffic_bytes, price}], publish: false, update_existing: false,
    prices: ([["month", 1], ["month", 3], ["month", 6], ["year", 1], ["year", 2], ["year", 3]] | map(. as [$i, $c]
      | {billing_interval: $i, interval_count: $c,
         unit_amount: (if [$i, $c] == ["month", 1] then $month
           else ([$p.prices[] | select(.status == "active" and .billing_interval == $i and .interval_count == $c) | .unit_amount] | first) end)}))},
  read: {method: "GET", path: "/plans/\($id)", pick: ".plan | {row_version, month: ([.prices[] | select(.status == \"active\" and .billing_interval == \"month\" and .interval_count == 1) | .unit_amount] | first)}"},
  before: ".row_version == \($p.row_version) and .month == null", after: ".month == \($month)",
  undo: "同一个 PUT，月付那一档的 unit_amount 改回 null（不卖）"}]}' plan-<套餐 id>.json > price-<套餐 id>.json
```

## 3. 打开「订阅里显示流量与到期」（直接做）

前端：`subscription/SubscriptionTab.tsx` 只发改过的键。

```json
{
  "reason": "xiaobai <日期> 在 <线程或消息> 里要的：<原话>",
  "steps": [{
    "title": "打开「订阅里显示流量与到期」",
    "summary": "订阅附加：显示流量与到期 关 → 开（所有客户下次更新订阅时多几条只读信息）",
    "method": "POST", "path": "/settings/subscription", "body": { "info_nodes": true },
    "read": { "method": "GET", "path": "/settings/subscription", "pick": ".info_nodes" },
    "before": ". == false", "after": ". == true",
    "undo": "同一步 info_nodes 改回 false"
  }]
}
```

## 4. 建一张券（本人点）

前端：`marketing/logic.ts` 的 `buildCouponRequest`。百分比折扣是「减掉多少」的万分比（8 折 = 减 20% = 2000），门槛、封顶是分，时间带时区（北京时间 0 点 = 前一天 16:00Z）。券码要 xiaobai 给。

```json
{
  "reason": "xiaobai <日期> 在 <线程或消息> 里要的：<原话>",
  "steps": [{
    "title": "建券 <券码>",
    "summary": "新券 <券码>：<几> 折、满 ¥<门槛>、每人 <次数> 次、<开始> 至 <结束>（北京时间）",
    "method": "POST", "path": "/coupons",
    "body": {
      "code": "<券码>", "name": "<名称>", "discount_type": "percent", "discount_value": <万分比>,
      "max_redemptions": null, "max_redemptions_per_user": 1, "min_order_amount": <门槛，分>,
      "valid_from": "<开始，ISO 带时区>", "valid_until": "<结束，ISO 带时区>"
    },
    "read": { "method": "GET", "path": "/coupons?q=<券码>", "pick": "[.coupons[] | select(.code == \"<券码>\") | {code, discount_value, min_order_amount, valid_from, valid_until}]" },
    "before": ". == []",
    "after": "length == 1 and .[0].discount_value == <万分比> and .[0].min_order_amount == <门槛，分>",
    "undo": "后台优惠券列表关掉这张券的「启用」"
  }]
}
```

## 5. 群发邮件（本人点）

前端：`users/BulkTab.tsx`，筛选条件与预览同一个 `filter`（字段见 identity 的 `filter_json.go`）。读现状用只读的 `POST /users/bulk/preview`，`before` 写死命中人数，人数变了就退 8、重新看名单。群发没有试发：先出一份只筛到 xiaobai 自己（`q` 填他的邮箱，`before` 是 `. == 1`）的计划发一封，他看过再出正式那份。主题里不加「主题：」。

```json
{
  "reason": "xiaobai <日期> 在 <线程或消息> 里要的：<原话>",
  "steps": [{
    "title": "群发 <这封信是什么>",
    "summary": "群发「<主题前 20 字>」：命中 <N> 人（<筛选条件一句>）",
    "method": "POST", "path": "/users/bulk/mail",
    "body": { "filter": { "status": ["active"], "last_login_to": "<YYYY-MM-DD>" }, "subject": "<主题>", "body": "<正文>" },
    "read": { "method": "POST", "path": "/users/bulk/preview", "body": { "filter": { "status": ["active"], "last_login_to": "<YYYY-MM-DD>" } }, "pick": ".total" },
    "before": ". == <N>",
    "after": "$response.queued + $response.skipped == <N>",
    "undo": "发出去撤不回"
  }]
}
```

## 6. 试发验证码模板，再改注册邮箱后缀

试发前端：`system/TemplatesTab.tsx` 的 `POST v1/mail/templates/test`（`code`、`channel`、`to`）。收件人是登录的管理员自己才直接做；xiaobai 的别的信箱（163、outlook）是本人点。两封都收到再出第二份计划改后缀（前端 `users/SignupForm.tsx`，只发后缀两个键，直接做）。

```json
{
  "reason": "xiaobai <日期> 在 <线程或消息> 里要的：<原话>",
  "steps": [{
    "title": "注册验证码模板试发到 <哪个信箱>",
    "summary": "试发「注册验证码」到 xiaobai 的 <哪家> 信箱",
    "method": "POST", "path": "/mail/templates/test",
    "body": { "code": "auth.email_verify", "channel": "email", "to": "<信箱>" },
    "read": { "method": "GET", "path": "/mail/templates", "pick": "[.templates[] | select(.code == \"auth.email_verify\" and .channel == \"email\")] | length" },
    "before": ". == 1", "after": "$response.sent == true",
    "undo": "试发的信撤不回"
  }]
}
```

```json
{
  "reason": "xiaobai <日期> 在 <线程或消息> 里要的：<原话>",
  "steps": [{
    "title": "注册邮箱后缀改成 <N> 个",
    "summary": "注册后缀白名单：<改前几个> → <改后几个>（<改后列表>）",
    "method": "POST", "path": "/settings/signup",
    "body": { "email_suffix_whitelist_enabled": true, "email_suffixes": ["<后缀 1>", "<后缀 2>"] },
    "read": { "method": "GET", "path": "/settings/signup", "pick": "{email_suffix_whitelist_enabled, email_suffixes}" },
    "before": ".email_suffixes == [\"<改前的后缀，照 get>\"]",
    "after": ".email_suffixes == [\"<后缀 1>\", \"<后缀 2>\"]",
    "undo": "同一步把 email_suffixes 改回记录里「改前」的值"
  }]
}
```

## 7. 改支付渠道的支付类型顺序（本人点）

前端：`payment/provider-form.ts` 的 `providerBody(form, 'edit')`：整张表单，`key` 留空串就是不改密钥（填了非空的整份计划被拒）。用户端确认页的方式顺序跟着表里排第一的渠道的「支付类型」走。

```bash
exit 1  # 示例，勿执行：单独复制要用的那一条，替换 <…> 后再跑
jq --arg code <渠道代码> --arg reason '<来由>' '(.providers[] | select(.code == $code)) as $p | {reason: $reason, steps: [{
  title: "\($p.display_name) 的支付类型改成微信在前", summary: "\($p.display_name)：支付类型 \($p.methods | join(",")) → wxpay,alipay；默认 \($p.default_method) → wxpay",
  method: "PUT", path: "/payment-providers/\($code)",
  body: {display_name: $p.display_name, base_url: $p.base_url, notify_domain: $p.notify_domain, allow_private_host: $p.allow_private_host,
    merchant_id: $p.merchant_id, key: "", fee_fixed: $p.fee_fixed, fee_percent: $p.fee_percent, min_amount: $p.min_amount,
    submit_path: $p.submit_path, api_path: $p.api_path, methods: ["wxpay", "alipay"], default_method: "wxpay"},
  read: {method: "GET", path: "/payment-providers", pick: ".providers[] | select(.code == \"\($code)\") | {methods, default_method, key_last4: .key_info.last4}"},
  before: ".methods == \($p.methods | tojson) and .default_method == \"\($p.default_method)\"",
  after: ".methods == [\"wxpay\", \"alipay\"] and .default_method == \"wxpay\" and .key_last4 == \"\($p.key_info.last4)\"",
  undo: "同一个 PUT，methods 改回 \($p.methods | tojson)、default_method 改回 \($p.default_method)，key 照旧留空"}]}' providers.json > pay-order.json
```
