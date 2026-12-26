package user

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
)

// 本地演示需要显式开启，并且 API 对端必须是回环地址。禁止把此开关用于对外代理。
func (h *Handler) deliverCode(c *gin.Context, account string) {
	local := os.Getenv("XNS_LOCAL_CODES") == "1" && net.ParseIP(c.RemoteIP()).IsLoopback()
	host, from, password := os.Getenv("XNS_SMTP_ADDR"), os.Getenv("XNS_SMTP_FROM"), os.Getenv("XNS_SMTP_PASSWORD")
	unavailable := httpx.NewError(http.StatusServiceUnavailable, httpx.CodeUnavailable, "验证码投递服务暂不可用")
	c.Header("Cache-Control", "private, no-store")
	if !local && (host == "" || from == "" || password == "") {
		httpx.WriteError(c, unavailable)
		return
	}
	email, code, err := h.svc.issueCode(c.Request.Context(), account)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if local {
		c.JSON(http.StatusOK, gin.H{"dev_code": code})
		return
	}
	if err := mailCode(c.Request.Context(), host, from, password, email, code); err != nil {
		httpx.WriteError(c, unavailable)
		return
	}
	c.Status(http.StatusNoContent)
}

// 只允许隐式 TLS 连接，投递失败不把地址、正文或服务端响应写入日志。
func mailCode(ctx context.Context, addr, from, password, to, code string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if strings.ContainsAny(to+from, "\r\n") {
		return ErrInvalidAccount
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	dialer := tls.Dialer{Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.Auth(smtp.PlainAuth("", from, password, host)); err != nil {
		return err
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: Xiaonianshu code\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n小年书注册验证码 %s，5 分钟内有效，请勿转发。\r\n", from, to, code); err != nil {
		return err
	}
	return w.Close()
}
