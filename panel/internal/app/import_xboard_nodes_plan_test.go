package app

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func intp(v int) *int { return &v }

func i64p(v int64) *int64 { return &v }

func rate(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestFlagCountryAndCleanName(t *testing.T) {
	if got := flagCountry("🇭🇰香港IEPL01"); got != "HK" {
		t.Fatalf("旗帜国家码 = %q", got)
	}
	if got := cleanNodeName("🇭🇰 香港IEPL01"); got != "香港IEPL01" {
		t.Fatalf("清掉旗帜 = %q", got)
	}
	if flagCountry("香港01") != "" || cleanNodeName("香港01") != "香港01" {
		t.Fatal("没有旗帜的名字不动")
	}
	if normNodeName("🇭🇰 香港-IEPL_01") != normNodeName("香港IEPL01") {
		t.Fatal("规整名字应忽略旗帜、空格、标点")
	}
}

const realityXB = `{"tls":2,"flow":"xtls-rprx-vision","network":"tcp","reality_settings":{"server_name":"www.example.com","server_port":"443","private_key":"priv","public_key":"pub","short_id":"ab"}}`

func TestPlanXbNodes(t *testing.T) {
	low, ent := uuid.New(), uuid.New()
	pools := map[int64]uuid.UUID{1: low, 2: ent}
	pd := func(name, status string, sort int, r string, tags []string, ps ...uuid.UUID) pdNode {
		return pdNode{ID: uuid.New(), RowVersion: 3, Name: name, Status: status, Sort: sort, Rate: rate(r), Tags: tags, PoolIDs: ps}
	}
	existing := []pdNode{
		pd("香港IEPL01", "active", 0, "1.00", nil, ent),
		pd("日本01", "retired", 0, "1.00", nil),
		pd("重名", "active", 0, "1", nil),
		pd("重名", "active", 0, "1", nil),
		pd("新加坡02", "active", 50, "2.00", []string{"流媒体"}, low, ent),
	}
	on := intp(1)
	xb := []xbNode{
		{ID: 1, Type: "shadowsocks", Name: "🇭🇰香港IEPL01", Rate: "1.50", Sort: 20, Show: 1, Enabled: on, MachineID: i64p(5), GroupIDs: []int64{1, 2}, Tags: []string{"IEPL"}},
		{ID: 2, Type: "vless", Name: "🇯🇵日本01", Rate: "1", Sort: 30, Show: 1, Enabled: on, MachineID: i64p(5), GroupIDs: []int64{1}},
		{ID: 3, Type: "vless", Name: "重名", Rate: "1", Sort: 40, Show: 1, Enabled: on, MachineID: i64p(5), GroupIDs: []int64{1}},
		{ID: 4, Type: "vless", Name: "🇸🇬新加坡02", Rate: "2.00", Sort: 50, Show: 1, Enabled: on, MachineID: i64p(5), GroupIDs: []int64{1}, Tags: []string{"流媒体"}},
		{ID: 5, Type: "vless", Name: "🇺🇸美国极速01", ProtocolSettings: []byte(realityXB), Rate: "1", Sort: 60, Show: 1, Enabled: on, MachineID: i64p(7), MachineName: "美国 zou1", GroupIDs: []int64{1, 2, 9}, Host: "entry.example.test", Port: "443", ServerPort: 2053},
		{ID: 6, Type: "vless", Name: "救济蜜罐", Rate: "1", Sort: 70, Show: 1, Enabled: on, GroupIDs: []int64{1}},
		{ID: 7, Type: "vless", Name: "隐藏的", ProtocolSettings: []byte(realityXB), Rate: "1", Sort: 80, Show: 0, Enabled: on, MachineID: i64p(5), GroupIDs: []int64{1}},
		{ID: 8, Type: "vless", Name: "美国极速01", ProtocolSettings: []byte(realityXB), Rate: "1", Sort: 90, Show: 1, Enabled: on, MachineID: i64p(7), GroupIDs: []int64{1}},
	}
	got := planXbNodes(xbNodePlanIn{XB: xb, Existing: existing, Pools: pools, Servers: map[string]string{normNodeName("美国zou1"): "美国zou1"}})
	by := map[int64]xbNodeAction{}
	for _, a := range got {
		by[a.XB.ID] = a
	}

	a := by[1]
	if a.Kind != xbnUpdate || a.SetSort == nil || *a.SetSort != 20 || a.SetRate == nil || !a.SetRate.Equal(rate("1.5")) ||
		a.SetTags == nil || len(*a.SetTags) != 1 || len(a.AddPools) != 1 || a.AddPools[0] != low {
		t.Fatalf("已有节点应搬排序、倍率、标签并补权限组：%+v", a)
	}
	if by[2].Kind != xbnSkip {
		t.Fatalf("只对上已退役节点应跳过交人工：%+v", by[2])
	}
	if by[3].Kind != xbnSkip {
		t.Fatalf("同名多个在用节点应判含糊：%+v", by[3])
	}
	if b := by[4]; b.Kind != xbnUpdate || b.SetSort != nil || b.SetRate != nil || b.SetTags != nil || len(b.AddPools) != 0 {
		t.Fatalf("已经一致的节点不该有任何改动：%+v", b)
	}
	d := by[5]
	if d.Kind != xbnDraft || d.Name != "美国极速01" || d.Country != "US" || len(d.PoolIDs) != 2 || d.ServerName != "美国zou1" ||
		d.RelayHost != "entry.example.test" || d.RelayPort != 443 {
		t.Fatalf("缺的节点应建草稿并带国家、权限组、同名服务器、入口中转：%+v", d)
	}
	if len(d.Diffs) != 1 {
		t.Fatalf("没映射的 Xboard 组 9 应提示：%v", d.Diffs)
	}
	if by[6].Kind != xbnSkip || by[7].Kind != xbnSkip {
		t.Fatalf("蜜罐与隐藏的不迁：%+v %+v", by[6], by[7])
	}
	if by[8].Kind != xbnSkip {
		t.Fatalf("与另一个要新建的节点重名应跳过：%+v", by[8])
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].XB.Sort > got[i].XB.Sort {
			t.Fatal("结果应按 Xboard 排序")
		}
	}
}

func TestXbProtocolConfig(t *testing.T) {
	cfg, why := xbProtocolConfig("vless", []byte(realityXB))
	if why != "" || string(cfg) != `{"flow":"xtls-rprx-vision","network":"tcp","reality_settings":{"dest":"www.example.com:443","private_key":"priv","public_key":"pub","server_name":"www.example.com","short_id":"ab"},"security":"reality"}` {
		t.Fatalf("vless REALITY 转换不对：%s %q", cfg, why)
	}
	if _, why := xbProtocolConfig("vless", []byte(`{"tls":0,"network":"tcp"}`)); why == "" {
		t.Fatal("非 REALITY 的 vless 应转不了")
	}
	if _, why := xbProtocolConfig("vless", []byte(`{"tls":2,"network":"ws","reality_settings":{"server_name":"a","private_key":"p","public_key":"q"}}`)); why == "" {
		t.Fatal("传输层不是 tcp 应转不了")
	}
	cfg, why = xbProtocolConfig("shadowsocks", []byte(`{"cipher":"2022-blake3-aes-128-gcm","plugin":null}`))
	if why != "" || string(cfg) != `{"cipher":"2022-blake3-aes-128-gcm"}` {
		t.Fatalf("shadowsocks 转换不对：%s %q", cfg, why)
	}
	if _, why := xbProtocolConfig("shadowsocks", []byte(`{"cipher":"aes-128-gcm","plugin":"obfs-local"}`)); why == "" {
		t.Fatal("带插件的 shadowsocks 应转不了")
	}
	if _, why := xbProtocolConfig("tuic", []byte("{}")); why == "" {
		t.Fatal("tuic 应交人工")
	}
}
