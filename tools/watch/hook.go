package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// 值班告警入口挂在 Amp 线程上，宿主归档后地址回 404，告警就到不了人。不能指望这个入口自己报自己坏了，所以另有一个
// 备用入口（WATCH_AMP_FALLBACK_URL：同一个插件在另一个宿主线程上注册的 webhook，只 notify_user、不开线程），两个互相体检：
// 主入口不通的翻转只推备用入口，备用入口不通的翻转单独一条推主入口。插件收到「对方不通」只 notify_user，写明哪个宿主
// 线程、恢复它还是换宿主由 xiaobai 定（xiaobai 2026-12-19 定，去掉 Telegram 后由它接替这件事）。两个一起断时只剩状态页。
// 每次 ping 都会叫醒宿主线程的 orb：30 分钟一次时，只收 ping 的备用入口宿主 24 小时被叫醒 52 次、机器跑了 5 小时 19 分
// （一次约 6 分钟），告警宿主 9 小时 7 分（12-19 到 12-20 实测）。
// Amp 没有不叫醒就能分辨归档的请求：GET 归档前后都回 405；重复的 Idempotency-Key 归档后照样回 200 或 409（先查重、后查归档），
// 只有新 key 的 POST 才回 404。所以 ping 只留 6 小时一次的底，另外两条路更快：
// 宿主被归档由「巡检兜底」每 30 分钟经 Amp 查线程状态发现（patrol.sh，不叫醒宿主）；真告警送不出去时 monitor.flush 立刻补一次 ping。

var cadHook = cadence{6 * time.Hour, 5 * time.Minute}

// hookPullGap：告警送不出去时补 ping，离这个入口上次体检至少隔这么久（原来的 ping 间隔）。告警因别的原因送不出去、
// ping 却是通的时，待发的告警每轮都重试，没有这个下限就会每轮补一次 ping、把宿主一直叫醒。
const hookPullGap = 30 * time.Minute

const (
	alertHookKey    = "hook:alerts"
	fallbackHookKey = "hook:fallback"
)

// hookTarget 是一个要体检的入口；消息里不带地址（地址就是凭据）。
type hookTarget struct {
	key, name, url, impact string
}

func (c *Config) hooks() []hookTarget {
	var out []hookTarget
	if c.WebhookURL != "" {
		out = append(out, hookTarget{alertHookKey, "值班告警入口", c.WebhookURL, "告警叫不醒值班（prod-oncall 插件）"})
	}
	if c.FallbackURL != "" {
		out = append(out, hookTarget{fallbackHookKey, "值班备用入口", c.FallbackURL, "值班告警入口再断时没人知道"})
	}
	return out
}

// hookPing 与告警同为第 1 版，插件验过签回 2xx、不开线程。
type hookPing struct {
	Version int       `json:"version"`
	Source  string    `json:"source"`
	Kind    string    `json:"kind"`
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
}

// hookCheck 给一个入口发一条 ping：2xx 算通，别的状态码或连不上算不通。
func (p *prober) hookCheck(ctx context.Context, h hookTarget) result {
	r := result{Key: h.key, Kind: "hook", Name: h.name, Need: 2}
	now := p.now()
	var b [6]byte
	_, _ = rand.Read(b[:])
	ping := hookPing{Version: 1, Source: "pandora-watch", Kind: "ping",
		ID: fmt.Sprintf("watch-ping-%d-%s", now.Unix(), hex.EncodeToString(b[:])), At: now.UTC()}
	body, err := json.Marshal(ping)
	if err != nil {
		r.State, r.Message = stateDown, err.Error()
		return r
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		r.State, r.Message = stateDown, r.Name+"地址不对："+errText(err)
		return r
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", ping.ID)
	req.Header.Set("X-Watch-Signature", sign(p.cfg.WebhookSecret, body))
	resp, err := p.client.Do(req)
	if err != nil {
		r.State, r.Message = stateDown, fmt.Sprintf("%s打不通（%s），%s", r.Name, errText(err), h.impact)
		return r
	}
	resp.Body.Close()
	switch {
	case resp.StatusCode/100 == 2:
		r.State = stateOK
	case resp.StatusCode == http.StatusNotFound:
		r.State, r.Message = stateDown, r.Name+"回 404：宿主线程可能被归档了，"+h.impact
	default:
		r.State, r.Message = stateDown, fmt.Sprintf("%s回 %d，%s", r.Name, resp.StatusCode, h.impact)
	}
	return r
}
