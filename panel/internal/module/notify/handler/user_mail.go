package handler

import (
	"github.com/aegispanel/aegis/internal/module/notify/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// userMailRequest 是单独给一个用户发邮件的请求体；取值范围由 service 校验。
type userMailRequest struct {
	Subject string `json:"subject" binding:"max=1000"`
	Body    string `json:"body" binding:"max=100000"`
}

type userMailResponse struct {
	Queued bool `json:"queued"`
}

// sendUserMail 对应 POST /v1/users/:id/mail：给这个用户排一封邮件（异步发送）。
func (h *Handler) sendUserMail(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, errs.New(errs.NotFound))
		return
	}
	var req userMailRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.SendUserMail(c.Request.Context(), service.UserMailInput{UserID: id, Subject: req.Subject, Body: req.Body}); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, userMailResponse{Queued: true})
}

// sendUserMessage 对应 POST /v1/users/:id/message：给这个用户写一条站内信（写入即送达）。
// 请求体与单发邮件同形（标题 subject、正文 body）。
func (h *Handler) sendUserMessage(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, errs.New(errs.NotFound))
		return
	}
	var req userMailRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.SendUserMessage(c.Request.Context(), service.UserMessageInput{UserID: id, Subject: req.Subject, Body: req.Body}); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, userMessageResponse{Sent: true})
}

type userMessageResponse struct {
	Sent bool `json:"sent"`
}
