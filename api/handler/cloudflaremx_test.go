package handler

import (
	"context"
	"net"
	"testing"
)

func TestViaCloudflare(t *testing.T) {
	old := lookupMX
	defer func() { lookupMX = old }()
	for _, c := range []struct {
		key, host string
		want      bool
	}{
		{"k", "route1.mx.cloudflare.net.", true},
		{"k", "smtp.vextech.vn.", false},
		{"k", "mx.cloudflare.net.evil.example.", false},
		{"", "route1.mx.cloudflare.net.", false},
	} {
		t.Setenv("INBOUND_KEY", c.key)
		lookupMX = func(context.Context, string) ([]*net.MX, error) { return []*net.MX{{Host: c.host}}, nil }
		if got := ViaCloudflare(context.Background(), "x.example"); got != c.want {
			t.Errorf("key=%q host=%q: got %v", c.key, c.host, got)
		}
	}
}
