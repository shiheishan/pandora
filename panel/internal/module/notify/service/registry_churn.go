package service

// 本文件登记过期第 surveyRecallDay 天那一档召回（churn.go）：在普通召回的基础上带三个「没续原因」链接，点一下就记下、不用登录。
// 站内信与普通召回同文（站内信的人已登录，点开直接去续费页）。默认内容必须与迁移 00247 的种子逐字一致（TestSeedTemplatesMatchRegistry 对照）。

// TemplateSubscriptionRecallSurvey 是带没续原因的那一档召回（去重键与 subscription.recall 同一个 recall:…）。
const TemplateSubscriptionRecallSurvey = "subscription.recall_survey"

func init() {
	allowed := []string{"plan", "expired_at", "days", "renew_url", "renew_price", "renew_deadline",
		"reason_cant_connect_url", "reason_not_needed_url", "reason_switched_url"}
	templateDefs = append(templateDefs,
		templateDef{
			Code:        TemplateSubscriptionRecallSurvey,
			Channel:     ChannelInApp,
			Category:    categoryService,
			Description: "能续费的订阅过期第 7 天发一条（代替这一档的普通召回），名下有别的生效订阅时不发；点开直接到续费页（定时扫描）",
			Allowed:     allowed,
			Subject:     "套餐已过期 {{days}} 天",
			Body:        "你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这条消息直接去续费；{{renew_deadline}} 后只能重新购买。",
		},
		templateDef{
			Code:        TemplateSubscriptionRecallSurvey,
			Channel:     ChannelEmail,
			Category:    categoryService,
			Description: "能续费的订阅过期第 7 天发一封（代替这一档的普通召回），带续费页链接和三个点一下就记下、不用登录的没续原因；名下有别的生效订阅时不发（定时扫描；用户可在通知偏好里关闭）",
			Allowed:     append([]string{"site"}, allowed...),
			Subject:     "【{{site}}】你的套餐已过期 {{days}} 天",
			Body: `你好，

你的「{{plan}}」已于 {{expired_at}} 到期，至今已 {{days}} 天。

现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

{{renew_deadline}} 后不能再原地续费，只能重新购买，并需要更换订阅链接。

没续的话，能告诉我们为什么吗？点一下就记下，不用登录：
连不上：{{reason_cant_connect_url}}
暂时用不着：{{reason_not_needed_url}}
换了别家：{{reason_switched_url}}

{{site}}`,
		},
		templateDef{
			Code:        TemplateSubscriptionRecallSurvey,
			Channel:     ChannelTelegram,
			Category:    categoryService,
			Description: "能续费的订阅过期第 7 天发一条给已绑定 Telegram 的用户（代替这一档的普通召回），带续费页链接和三个没续原因链接（定时扫描）",
			Allowed:     allowed,
			Subject:     "🔔 套餐已过期 {{days}} 天",
			Body: `你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原链接自动恢复：
{{renew_url}}
{{renew_deadline}} 后只能重新购买。

没续的话，点一下告诉我们为什么：
连不上：{{reason_cant_connect_url}}
暂时用不着：{{reason_not_needed_url}}
换了别家：{{reason_switched_url}}`,
		},
	)
	for _, r := range churnReasons {
		sampleVars["reason_"+r+"_url"] = "https://panel.example.test/#/reason?t=示例&r=" + r
	}
}
