package client

import (
	"testing"

	v1 "github.com/fatedier/frp/pkg/config/v1"

	"github.com/CoiiChan/frpc-txtdomain/internal/txtdomain"
)

func TestApplyEndpoint(t *testing.T) {
	cfg := &v1.ClientCommonConfig{}
	cfg.ServerAddr = "10.0.0.1"
	cfg.ServerPort = 7000
	cfg.Transport.Protocol = "tcp"

	ep := txtdomain.Endpoint{Host: "120.229.3.114", Port: 7410, Protocol: "websocket"}

	// Without protocol override: only addr/port change.
	applyEndpoint(cfg, ep, false)
	if cfg.ServerAddr != "120.229.3.114" || cfg.ServerPort != 7410 {
		t.Fatalf("addr/port not applied: %s:%d", cfg.ServerAddr, cfg.ServerPort)
	}
	if cfg.Transport.Protocol != "tcp" {
		t.Fatalf("protocol should be unchanged, got %q", cfg.Transport.Protocol)
	}

	// With protocol override: protocol follows the record.
	applyEndpoint(cfg, ep, true)
	if cfg.Transport.Protocol != "websocket" {
		t.Fatalf("protocol should be websocket, got %q", cfg.Transport.Protocol)
	}
}

func TestApplyEndpointIgnoresUnknownProtocol(t *testing.T) {
	cfg := &v1.ClientCommonConfig{}
	cfg.Transport.Protocol = "tcp"
	ep := txtdomain.Endpoint{Host: "1.2.3.4", Port: 7000, Protocol: "bogus"}
	applyEndpoint(cfg, ep, true)
	if cfg.Transport.Protocol != "tcp" {
		t.Fatalf("unknown protocol should be ignored, got %q", cfg.Transport.Protocol)
	}
}

func TestIsSupportedProtocol(t *testing.T) {
	for _, p := range []string{"tcp", "kcp", "quic", "websocket", "wss"} {
		if !isSupportedProtocol(p) {
			t.Errorf("%q should be supported", p)
		}
	}
	if isSupportedProtocol("http") {
		t.Error("http should not be supported")
	}
}
