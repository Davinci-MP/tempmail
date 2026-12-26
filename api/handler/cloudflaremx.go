package handler

import (
	"context"
	"net"
	"os"
	"strings"
	"time"
)

var lookupMX = net.DefaultResolver.LookupMX

// ViaCloudflare cho biết tên miền đang nhận thư qua Cloudflare Email Routing.
// Khi đó MX không trỏ về máy chủ này, nên bộ kiểm tra MX phải bỏ qua thay vì tắt tên miền.
// Chỉ áp dụng khi đã bật INBOUND_KEY.
func ViaCloudflare(ctx context.Context, domain string) bool {
	if os.Getenv("INBOUND_KEY") == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	records, _ := lookupMX(ctx, domain)
	for _, r := range records {
		if strings.HasSuffix(strings.ToLower(strings.TrimSuffix(r.Host, ".")), ".mx.cloudflare.net") {
			return true
		}
	}
	return false
}
