package handler

import (
	"crypto/subtle"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Bằng message_size_limit trong postfix/main.cf.
const inboundMaxBytes = 10 << 20

// Inbound nhận thư thô do Cloudflare Email Worker gửi qua HTTPS và chuyển vào
// Postfix trong mạng nội bộ, để việc tách thư và thử lại dùng chung một đường
// với thư đến cổng 25. key rỗng = tắt hẳn.
func Inbound(key, smtpAddr string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if key == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-Inbound-Key")), []byte(key)) != 1 {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		to := plainAddress(c.GetHeader("X-Envelope-To"))
		if to == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad recipient"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, inboundMaxBytes))
		if err != nil || len(raw) == 0 {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "empty or too large"})
			return
		}
		if err := relay(smtpAddr, plainAddress(c.GetHeader("X-Envelope-From")), to, raw); err != nil {
			log.Printf("[inbound] relay failed: %v", err)
			var reply *textproto.Error
			if errors.As(err, &reply) && reply.Code >= 500 {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "rejected by mail server"})
				return
			}
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "try again later"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "accepted"})
	}
}

// plainAddress trả về địa chỉ trần, hoặc rỗng nếu không hợp lệ.
func plainAddress(s string) string {
	s = strings.TrimSpace(s)
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 320 || strings.ContainsAny(s, " \r\n<>") {
		return ""
	}
	return s
}

// relay gửi thư qua SMTP, không STARTTLS vì chỉ đi trong mạng Docker nội bộ.
func relay(addr, from, to string, raw []byte) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	client, err := smtp.NewClient(conn, "api")
	if err != nil {
		conn.Close()
		return err
	}
	defer client.Close()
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
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// Thư đã được nhận; lỗi khi QUIT không làm mất thư.
	_ = client.Quit()
	return nil
}
