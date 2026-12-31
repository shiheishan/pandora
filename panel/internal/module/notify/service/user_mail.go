package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/notify/model"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/realtime"
	"github.com/aegispanel/aegis/internal/pkg/tx"
	"github.com/google/uuid"
)

// UserMailInput 是后台在某个用户的页面上单独给他发一封邮件的输入。
type UserMailInput struct {
	UserID  uuid.UUID
	Subject string
	Body    string
}

// SendUserMail 给一个用户排一封邮件（异步发送，返回即已写入投递表）。
// 这是管理员对这个人说的一件具体的事（如「分销申请已通过」），不是营销：不看他的营销邮件偏好，
// 所以关掉营销邮件的用户也收得到；借用群发的外壳模板（主题与正文由管理员填，不做变量替换）。
// 审计只记主题长度与收件人 id，不记正文也不记邮箱。
func (s *Service) SendUserMail(ctx context.Context, in UserMailInput) error {
	subject := strings.TrimSpace(in.Subject)
	body := strings.TrimSpace(in.Body)
	fields := map[string]string{}
	if strings.ContainsAny(subject, "\x00\r\n") || utf8.RuneCountInString(subject) < 1 || utf8.RuneCountInString(subject) > 200 {
		fields["subject"] = "主题必填，不超过 200 字，不能换行"
	}
	if strings.ContainsRune(body, '\x00') || utf8.RuneCountInString(body) < 1 || utf8.RuneCountInString(body) > 20000 {
		fields["body"] = "正文必填，不超过 20000 字"
	}
	if len(fields) > 0 {
		return errs.Invalid(fields)
	}
	if s.dir == nil {
		return errs.Wrap(errs.Internal, errors.New("notify: Directory 未装配"))
	}
	emails, err := s.dir.Emails(ctx, []uuid.UUID{in.UserID})
	if err != nil {
		return err
	}
	email := strings.TrimSpace(emails[in.UserID])
	if email == "" {
		return errs.New(errs.NotFound)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return errs.Wrap(errs.Internal, err)
	}
	raw, err := json.Marshal(deliveryPayload{To: email, Vars: map[string]string{"subject": subject, "body": body}})
	if err != nil {
		return errs.Wrap(errs.Internal, err)
	}
	blob, err := s.sealer.Seal(raw, deliveryAAD(id))
	if err != nil {
		return errs.Wrap(errs.Internal, err)
	}
	uid := in.UserID
	d := model.Delivery{
		ID:            id,
		UserID:        &uid,
		TemplateCode:  TemplateBroadcast,
		Channel:       ChannelEmail,
		RecipientHash: s.recipientHash(email),
		PayloadEnc:    blob,
		Status:        model.StatusQueued,
		MaxAttempts:   maxAttempts,
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.store.InsertDeliveries(ctx, []model.Delivery{d}); err != nil {
			return err
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action:       "user.mail_sent",
			ResourceType: "user",
			ResourceID:   &uid,
			Data:         map[string]any{"delivery": id.String(), "subject_len": utf8.RuneCountInString(subject)},
		}); err != nil {
			return err
		}
		tx.AfterCommit(ctx, TaskDispatch, s.kick)
		return nil
	})
}

// UserMessageInput 是后台在某个用户的页面上单独给他发一条站内信的输入。
type UserMessageInput struct {
	UserID  uuid.UUID
	Subject string
	Body    string
}

// SendUserMessage 给一个用户写一条站内信（写进 notification_inbox 即送达，用户端消息页与未读数照常出现）。
// 与 SendUserMail 同一类：管理员对这个人说的一件具体的事，不看通知偏好；标题与正文原样存，用户端按纯文本显示。
// 模板码沿用群发的外壳 admin.broadcast（站内信不渲染模板，只用来归类），不带 target（点开即看全文）。
// 审计只记标题长度、正文长度与站内信 id，不记内容；提交后给本人推 notifications.changed，未读角标立刻刷新。
func (s *Service) SendUserMessage(ctx context.Context, in UserMessageInput) error {
	subject := strings.TrimSpace(in.Subject)
	body := strings.TrimSpace(in.Body)
	fields := map[string]string{}
	if strings.ContainsAny(subject, "\x00\r\n") || utf8.RuneCountInString(subject) < 1 || utf8.RuneCountInString(subject) > 200 {
		fields["subject"] = "标题必填，不超过 200 字，不能换行"
	}
	if strings.ContainsRune(body, '\x00') || utf8.RuneCountInString(body) < 1 || utf8.RuneCountInString(body) > 20000 {
		fields["body"] = "正文必填，不超过 20000 字"
	}
	if len(fields) > 0 {
		return errs.Invalid(fields)
	}
	if s.dir == nil {
		return errs.Wrap(errs.Internal, errors.New("notify: Directory 未装配"))
	}
	// 与单发邮件同一个「有没有这个人」的口径：读不到邮箱的（不存在）回 404，不让外键错误变成 500
	emails, err := s.dir.Emails(ctx, []uuid.UUID{in.UserID})
	if err != nil {
		return err
	}
	if strings.TrimSpace(emails[in.UserID]) == "" {
		return errs.New(errs.NotFound)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return errs.Wrap(errs.Internal, err)
	}
	uid := in.UserID
	return s.tx.Do(ctx, func(ctx context.Context) error {
		item := &model.InboxItem{ID: id, UserID: uid, TemplateCode: TemplateBroadcast, Subject: subject, Body: body}
		if err := s.store.InsertInbox(ctx, item); err != nil {
			return err
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action:       "user.message_sent",
			ResourceType: "user",
			ResourceID:   &uid,
			Data:         map[string]any{"inbox": item.ID.String(), "subject_len": utf8.RuneCountInString(subject), "body_len": utf8.RuneCountInString(body)},
		}); err != nil {
			return err
		}
		s.rt.Notify(ctx, realtime.TopicNotifications, nil, realtime.ChannelUser(uid))
		return nil
	})
}
