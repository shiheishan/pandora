package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/module/behavior/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

type fakeRecorder struct {
	got []service.Batch
	out service.Outcome
	err error
}

func (f *fakeRecorder) Record(_ context.Context, b service.Batch) (service.Outcome, error) {
	f.got = append(f.got, b)
	return f.out, f.err
}

const visitor = "0193e1a0-0000-7000-8000-0000000000aa"

func newEngine(rec *fakeRecorder) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(httpx.Errors())
	h := New(rec, nil)
	h.RegisterPublic(e.Group("/v1"), route.Kit{})
	h.RegisterAdmin(e.Group("/admin-x/v1"), route.Kit{})
	return e
}

func post(e *gin.Engine, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func TestRecord(t *testing.T) {
	rec := &fakeRecorder{out: service.Outcome{Recording: true, Accepted: 2}}
	e := newEngine(rec)

	w := post(e, "/v1/behavior", `{"visitor":"`+visitor+`","events":[
		{"kind":"landing","code":"m-recall-0101","value":1,"ago":12000},
		{"kind":"page_view","code":"checkout.change","sub":"0193e1a0-0000-7000-8000-00000000000a","plan":"0193e1a0-0000-7000-8000-00000000000b","order":"0193e1a0-0000-7000-8000-00000000000c","ago":5}]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("应回 200，实际 %d：%s", w.Code, w.Body)
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp) != 2 || resp["recording"] != true || resp["accepted"] != float64(2) {
		t.Fatalf("响应形状不对：%s", w.Body)
	}
	if len(rec.got) != 1 {
		t.Fatalf("应交给 service 一次：%+v", rec.got)
	}
	b := rec.got[0]
	if b.Visitor != visitor || len(b.Events) != 2 {
		t.Fatalf("交给 service 的批不对：%+v", b)
	}
	one := 1
	want := []service.Incoming{
		{Kind: "landing", Code: "m-recall-0101", Value: &one, AgoMs: 12000},
		{Kind: "page_view", Code: "checkout.change", Subscription: "0193e1a0-0000-7000-8000-00000000000a",
			Plan: "0193e1a0-0000-7000-8000-00000000000b", Order: "0193e1a0-0000-7000-8000-00000000000c", AgoMs: 5},
	}
	for i, w := range want {
		g := b.Events[i]
		if g.Kind != w.Kind || g.Code != w.Code || g.Plan != w.Plan || g.Subscription != w.Subscription || g.Order != w.Order || g.AgoMs != w.AgoMs ||
			(g.Value == nil) != (w.Value == nil) || (g.Value != nil && *g.Value != *w.Value) {
			t.Errorf("第 %d 个事件 %+v want %+v", i, g, w)
		}
	}

	// 后台没有这条路由：后台自己的操作不记
	if w := post(e, "/admin-x/v1/behavior", `{"visitor":"`+visitor+`","events":[{"kind":"landing"}]}`); w.Code != http.StatusNotFound {
		t.Fatalf("后台不该有上报口，实际 %d", w.Code)
	}
}

// 总开关关着时 service 回 Recording=false：照样 200，浏览器据此这次访问不再报。
func TestRecordSwitchOffStillOK(t *testing.T) {
	rec := &fakeRecorder{}
	w := post(newEngine(rec), "/v1/behavior", `{"visitor":"`+visitor+`","events":[{"kind":"landing"}]}`)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"recording":false,"accepted":0}` {
		t.Fatalf("关着应回 200 与 recording:false，实际 %d：%s", w.Code, w.Body)
	}
}

func TestRecordRejects(t *testing.T) {
	event := `{"kind":"page_view","code":"subs"}`
	for name, c := range map[string]struct {
		body string
		want int
	}{
		"没有访客号":     {`{"events":[` + event + `]}`, http.StatusUnprocessableEntity},
		"没有事件":      {`{"visitor":"` + visitor + `"}`, http.StatusUnprocessableEntity},
		"事件是空数组":    {`{"visitor":"` + visitor + `","events":[]}`, http.StatusUnprocessableEntity},
		"超过 40 个事件": {`{"visitor":"` + visitor + `","events":[` + strings.Repeat(event+",", 40) + event + `]}`, http.StatusUnprocessableEntity},
		"事件没有种类":    {`{"visitor":"` + visitor + `","events":[{"code":"subs"}]}`, http.StatusUnprocessableEntity},
		"代号过长":      {`{"visitor":"` + visitor + `","events":[{"kind":"page_view","code":"` + strings.Repeat("a", 49) + `"}]}`, http.StatusUnprocessableEntity},
		"间隔是负数":     {`{"visitor":"` + visitor + `","events":[{"kind":"landing","ago":-1}]}`, http.StatusUnprocessableEntity},
		"多余字段":      {`{"visitor":"` + visitor + `","events":[` + event + `],"user_id":"x"}`, http.StatusBadRequest},
		"事件里多余字段":   {`{"visitor":"` + visitor + `","events":[{"kind":"landing","url":"https://example.test/?token=1"}]}`, http.StatusBadRequest},
		"不是 JSON":   {`visitor=1`, http.StatusBadRequest},
		"请求体超 16K":  {`{"visitor":"` + visitor + `","events":[{"kind":"landing","code":"` + strings.Repeat("a", 17<<10) + `"}]}`, http.StatusRequestEntityTooLarge},
	} {
		rec := &fakeRecorder{out: service.Outcome{Recording: true}}
		if got := post(newEngine(rec), "/v1/behavior", c.body).Code; got != c.want {
			t.Errorf("%s：想要 %d，实际 %d", name, c.want, got)
		}
		if len(rec.got) != 0 {
			t.Errorf("%s：被拒的上报不该交给 service", name)
		}
	}

	// 正好 40 个事件是收的
	rec := &fakeRecorder{out: service.Outcome{Recording: true, Accepted: 40}}
	body := `{"visitor":"` + visitor + `","events":[` + strings.Repeat(event+",", 39) + event + `]}`
	if got := post(newEngine(rec), "/v1/behavior", body).Code; got != http.StatusOK || len(rec.got) != 1 || len(rec.got[0].Events) != 40 {
		t.Fatalf("40 个事件应收下，实际 %d", got)
	}
}

func TestRecordServiceError(t *testing.T) {
	rec := &fakeRecorder{err: errors.New("db down")}
	if got := post(newEngine(rec), "/v1/behavior", `{"visitor":"`+visitor+`","events":[{"kind":"landing"}]}`).Code; got != http.StatusInternalServerError {
		t.Fatalf("service 出错应回 500，实际 %d", got)
	}
}
