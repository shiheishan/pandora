package service

// 本文件登记不能续费的订阅的到期提醒（一次性套餐、关了续费、已删除的套餐）：原来的到期与过期提醒写着「记得及时续费」，
// 页面上却没有续费按钮，这里改成指去选购（续费入口方案 12-24 第 6 项）。这类订阅不发过期召回。
// 默认内容必须与迁移 00244 的种子逐字一致（TestSeedTemplatesMatchRegistry 对照）。

// TemplateSubscriptionEnding 是不能续费的订阅剩 7、3、1 天到期的提醒（去重键与 subscription.expiring 同一个 expiring:…）。
const TemplateSubscriptionEnding = "subscription.ending"

// TemplateSubscriptionEnded 是不能续费的订阅到期当时的提醒（去重键与 subscription.expired 同一个 expired:…）。
const TemplateSubscriptionEnded = "subscription.ended"

func init() {
	templateDefs = append(templateDefs,
		templateDef{
			Code:        TemplateSubscriptionEnding,
			Channel:     ChannelInApp,
			Category:    categoryService,
			Description: "不能续费的订阅（一次性套餐、套餐停止续费或已删除）剩 7、3、1 天到期时各发一条，点开去选购（定时扫描）",
			Allowed:     []string{"plan", "days", "expires_at", "plans_url"},
			Subject:     "套餐即将到期",
			Body:        "你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期，到期后节点会停止服务。这个套餐不能续费，想接着用可以换一个套餐，点这条消息去选购。",
		},
		templateDef{
			Code:        TemplateSubscriptionEnding,
			Channel:     ChannelEmail,
			Category:    categoryService,
			Description: "不能续费的订阅（一次性套餐、套餐停止续费或已删除）剩 7、3、1 天到期时各发一封，带选购页链接（定时扫描；用户可在通知偏好里关闭）",
			Allowed:     []string{"site", "plan", "days", "expires_at", "plans_url"},
			Subject:     "【{{site}}】你的套餐 {{days}} 天后到期",
			Body: `你好，

你的「{{plan}}」将在 {{days}} 天后到期（{{expires_at}}），到期后节点会停止服务。
这个套餐不能续费。想接着用，可以换一个套餐：
{{plans_url}}

{{site}}`,
		},
		templateDef{
			Code:        TemplateSubscriptionEnding,
			Channel:     ChannelTelegram,
			Category:    categoryService,
			Description: "不能续费的订阅剩 7、3、1 天到期时各发一条给已绑定 Telegram 的用户，带选购页链接（定时扫描）",
			Allowed:     []string{"plan", "days", "expires_at", "plans_url"},
			Subject:     "⏰ 套餐即将到期",
			Body: `你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期。这个套餐不能续费，想接着用可以换一个套餐：
{{plans_url}}`,
		},
		templateDef{
			Code:        TemplateSubscriptionEnded,
			Channel:     ChannelInApp,
			Category:    categoryService,
			Description: "不能续费的订阅（一次性套餐、套餐停止续费或已删除）到期后一天内发一条，点开去选购（定时扫描）",
			Allowed:     []string{"plan", "expired_at", "plans_url"},
			Subject:     "套餐已到期",
			Body:        "你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。这个套餐不能续费，想接着用可以换一个套餐，点这条消息去选购。",
		},
		templateDef{
			Code:        TemplateSubscriptionEnded,
			Channel:     ChannelEmail,
			Category:    categoryService,
			Description: "不能续费的订阅（一次性套餐、套餐停止续费或已删除）到期后一天内发一封，带选购页链接（定时扫描；用户可在通知偏好里关闭）",
			Allowed:     []string{"site", "plan", "expired_at", "plans_url"},
			Subject:     "【{{site}}】你的套餐已到期",
			Body: `你好，

你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。
这个套餐不能续费。想接着用，可以换一个套餐：
{{plans_url}}

{{site}}`,
		},
		templateDef{
			Code:        TemplateSubscriptionEnded,
			Channel:     ChannelTelegram,
			Category:    categoryService,
			Description: "不能续费的订阅到期后一天内发一条给已绑定 Telegram 的用户，带选购页链接（定时扫描）",
			Allowed:     []string{"plan", "expired_at", "plans_url"},
			Subject:     "⌛ 套餐已到期",
			Body: `你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。这个套餐不能续费，想接着用可以换一个套餐：
{{plans_url}}`,
		},
	)
	sampleVars["renew_url"] = "https://panel.example.test/#/checkout?renew=0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	sampleVars["renew_price"] = "15.00 元（月付）"
	sampleVars["renew_deadline"] = "2026-09-30 23:59"
	sampleVars["plans_url"] = "https://panel.example.test/#/plans"
}
