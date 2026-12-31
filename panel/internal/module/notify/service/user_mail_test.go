package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/google/uuid"
)

func TestSendUserMailValidation(t *testing.T) {
	svc, _, _ := newUnit(t, &fakeSettings{})
	cases := []UserMailInput{
		{Subject: "  ", Body: ""},
		{Subject: strings.Repeat("主", 201), Body: strings.Repeat("正", 20001)},
		{Subject: "a\nb", Body: "c\x00d"},
	}
	for i, in := range cases {
		f := fieldsOf(t, svc.SendUserMail(context.Background(), in))
		if f["subject"] == "" || f["body"] == "" {
			t.Fatalf("case %d fields %v", i, f)
		}
	}
}

func TestSendUserMailPG(t *testing.T) {
	e := newPG(t)
	dir, _, _ := e.usePorts()
	u := e.insertTestUser(t, dir)
	// 关掉营销邮件的用户也要收到：这是管理员对他说的具体事，不是营销。
	if err := e.scan(e.ctx, &struct{ UserID uuid.UUID }{}, `INSERT INTO notification_preferences (user_id, category, channel, enabled)
		VALUES (?, 'marketing', 'email', false) RETURNING user_id`, u); err != nil {
		t.Fatal(err)
	}

	if err := e.svc.SendUserMail(e.ctx, UserMailInput{UserID: u, Subject: " 申请已通过 ", Body: "你好"}); err != nil {
		t.Fatal(err)
	}
	rows := e.rows(t)
	if len(rows) != 1 || rows[0].TemplateCode != TemplateBroadcast || rows[0].Status != "queued" || !rows[0].HasPayload {
		t.Fatalf("投递 %+v", rows)
	}
	ds, err := e.repo.ClaimDeliveries(e.ctx, ChannelEmail, 10, time.Minute, nil, nil)
	if err != nil || len(ds) != 1 || ds[0].UserID == nil || *ds[0].UserID != u {
		t.Fatalf("claim %v %v", ds, err)
	}
	raw, err := e.svc.sealer.Open(ds[0].PayloadEnc, deliveryAAD(ds[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	var p deliveryPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if p.Vars["subject"] != "申请已通过" || p.Vars["body"] != "你好" {
		t.Fatalf("载荷 %+v", p.Vars)
	}

	var n int
	for _, ev := range e.audit.events {
		if ev.Action == "user.mail_sent" {
			n++
			if ev.ResourceID == nil || *ev.ResourceID != u || ev.Data["subject_len"] != 5 {
				t.Fatalf("审计 %+v", ev)
			}
		}
	}
	if n != 1 {
		t.Fatalf("审计 %d 条", n)
	}

	err = e.svc.SendUserMail(e.ctx, UserMailInput{UserID: uuid.New(), Subject: "s", Body: "b"})
	var ee *errs.Error
	if !errors.As(err, &ee) || ee.Code != errs.NotFound {
		t.Fatalf("无邮箱应 404：%v", err)
	}
	if len(e.rows(t)) != 1 {
		t.Fatal("失败不应多写投递")
	}
}

func TestSendUserMessageValidation(t *testing.T) {
	svc, _, _ := newUnit(t, &fakeSettings{})
	cases := []UserMessageInput{
		{Subject: "  ", Body: " \n "},
		{Subject: strings.Repeat("标", 201), Body: strings.Repeat("正", 20001)},
		{Subject: "a\nb", Body: "c\x00d"},
	}
	for i, in := range cases {
		f := fieldsOf(t, svc.SendUserMessage(context.Background(), in))
		if f["subject"] == "" || f["body"] == "" {
			t.Fatalf("case %d fields %v", i, f)
		}
	}
	// 正好 200 字的标题、20000 字的正文不拦（上界与库里 CHECK 一致）
	err := svc.SendUserMessage(context.Background(), UserMessageInput{Subject: strings.Repeat("标", 200), Body: strings.Repeat("正", 20000)})
	var ve *errs.Error
	if errors.As(err, &ve) && ve.Code == errs.ValidationFailed {
		t.Fatalf("边界值不应被拦：%v", err)
	}
}

func TestSendUserMessagePG(t *testing.T) {
	e := newPG(t)
	dir, _, _ := e.usePorts()
	u := e.insertTestUser(t, dir)
	other := e.insertTestUser(t, dir)

	// 正文里的 HTML 与换行原样存：用户端按纯文本显示，不在服务端转义（否则会显示出 &lt;）
	body := "你的 6.5 折额度已生效\n<b>不渲染</b>"
	if err := e.svc.SendUserMessage(e.ctx, UserMessageInput{UserID: u, Subject: " 折扣额度已生效 ", Body: body}); err != nil {
		t.Fatal(err)
	}
	list, unread, err := e.svc.Inbox(e.ctx, u, false, 10)
	if err != nil || unread != 1 || len(list) != 1 {
		t.Fatalf("本人站内信 %+v 未读 %d %v", list, unread, err)
	}
	if m := list[0]; m.Code != TemplateBroadcast || m.Subject != "折扣额度已生效" || m.Body != body || m.Target != nil || m.ReadAt != nil {
		t.Fatalf("站内信 %+v", m)
	}
	if _, n, _ := e.svc.Inbox(e.ctx, other, false, 10); n != 0 {
		t.Fatalf("别人不应收到，未读 %d", n)
	}
	if rows := e.rows(t); len(rows) != 0 {
		t.Fatalf("站内信不进投递表：%+v", rows)
	}

	var n int
	for _, ev := range e.audit.events {
		if ev.Action == "user.message_sent" {
			n++
			if ev.ResourceID == nil || *ev.ResourceID != u || ev.Data["subject_len"] != 7 || ev.Data["body_len"] != 24 || ev.Data["inbox"] != list[0].ID.String() {
				t.Fatalf("审计 %+v", ev)
			}
		}
	}
	if n != 1 {
		t.Fatalf("审计 %d 条", n)
	}

	err = e.svc.SendUserMessage(e.ctx, UserMessageInput{UserID: uuid.New(), Subject: "s", Body: "b"})
	var ee *errs.Error
	if !errors.As(err, &ee) || ee.Code != errs.NotFound {
		t.Fatalf("不存在的用户应 404：%v", err)
	}
}
