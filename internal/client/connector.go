package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/fatedier/frp/client"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/fatedier/frp/pkg/util/log"
	"github.com/fatedier/frp/pkg/util/xlog"

	"github.com/CoiiChan/frpc-txtdomain/internal/txtdomain"
)

// Options controls the TXT-domain override behaviour.
type Options struct {
	// Domain is the fixed second-level domain whose TXT record holds the
	// current frps endpoint.
	Domain string
	// RefreshInterval is how often the TXT record is re-read while connected.
	// Defaults to 60s.
	RefreshInterval time.Duration
	// ApplyProtocol, when true, also overrides transport.protocol with the
	// scheme found in the TXT record (e.g. ws://, tcp://). When false only
	// serverAddr/serverPort are overridden.
	ApplyProtocol bool
}

// ConnectorCreator builds a frp ConnectorCreator that resolves the frps endpoint
// from a TXT record before every connection (initial connect and each
// reconnect), so a changing public IP/port is always followed.
//
// onChange is invoked (from a background watcher) whenever the resolved endpoint
// changes while connected; the caller should use it to tear down the current
// control connection so frpc reconnects to the new endpoint immediately.
func ConnectorCreator(base *v1.ClientCommonConfig, opts Options, onChange func()) func(context.Context, *v1.ClientCommonConfig) client.Connector {
	if opts.RefreshInterval <= 0 {
		opts.RefreshInterval = 60 * time.Second
	}
	resolver := &txtdomain.Resolver{Domain: opts.Domain}

	var (
		mu       sync.Mutex
		lastAddr string
	)

	apply := func(ctx context.Context, cfg *v1.ClientCommonConfig) error {
		ep, err := resolver.Resolve(ctx)
		if err != nil {
			return err
		}
		applyEndpoint(cfg, ep, opts.ApplyProtocol)

		mu.Lock()
		changed := lastAddr != "" && lastAddr != ep.Addr()
		lastAddr = ep.Addr()
		mu.Unlock()

		if changed && onChange != nil {
			onChange()
		}
		return nil
	}

	go watch(context.Background(), resolver, opts, &mu, &lastAddr, onChange)

	return func(ctx context.Context, cfg *v1.ClientCommonConfig) client.Connector {
		xl := xlog.FromContextSafe(ctx)
		// Resolve before creating the underlying connector. On failure keep the
		// statically configured address as a fallback so frpc can still try to
		// connect (e.g. when DNS is temporarily unavailable).
		if err := apply(ctx, cfg); err != nil {
			xl.Warnf("[txtdomain] resolve %q failed, fallback to configured %s:%d: %v",
				opts.Domain, cfg.ServerAddr, cfg.ServerPort, err)
		} else {
			xl.Infof("[txtdomain] using endpoint %s:%d (from TXT %q)", cfg.ServerAddr, cfg.ServerPort, opts.Domain)
		}
		return client.NewConnector(ctx, cfg)
	}
}

// applyEndpoint mutates cfg in place with the resolved endpoint.
func applyEndpoint(cfg *v1.ClientCommonConfig, ep txtdomain.Endpoint, applyProtocol bool) {
	cfg.ServerAddr = ep.Host
	cfg.ServerPort = ep.Port
	if applyProtocol && ep.Protocol != "" && isSupportedProtocol(ep.Protocol) {
		cfg.Transport.Protocol = ep.Protocol
	}
}

func isSupportedProtocol(p string) bool {
	switch p {
	case "tcp", "kcp", "quic", "websocket", "wss":
		return true
	default:
		return false
	}
}

// watch periodically re-reads the TXT record and invokes onChange when the
// endpoint changes.
func watch(
	ctx context.Context,
	resolver *txtdomain.Resolver,
	opts Options,
	mu *sync.Mutex,
	lastAddr *string,
	onChange func(),
) {
	ticker := time.NewTicker(opts.RefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		ep, err := resolver.Resolve(ctx)
		if err != nil {
			log.Warnf("[txtdomain] periodic resolve %q failed: %v", opts.Domain, err)
			continue
		}
		mu.Lock()
		prev := *lastAddr
		changed := prev != "" && prev != ep.Addr()
		if changed {
			*lastAddr = ep.Addr()
		}
		mu.Unlock()

		if changed {
			log.Infof("[txtdomain] endpoint changed %s -> %s, forcing reconnect", prev, ep.Addr())
			if onChange != nil {
				onChange()
			}
		}
	}
}

// reconnectableConnector wraps a Connector and lets us abort an in-flight or
// established connection so the service re-dials the freshly resolved endpoint.
type reconnectableConnector struct {
	inner client.Connector

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
}

func newReconnectableConnector(inner client.Connector) *reconnectableConnector {
	return &reconnectableConnector{inner: inner, conns: make(map[net.Conn]struct{})}
}

func (c *reconnectableConnector) Open() error { return c.inner.Open() }

func (c *reconnectableConnector) Connect() (net.Conn, error) {
	conn, err := c.inner.Connect()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = conn.Close()
		return nil, errors.New("connector closed")
	}
	c.conns[conn] = struct{}{}
	c.mu.Unlock()
	return &trackedConn{Conn: conn, owner: c}, nil
}

func (c *reconnectableConnector) Close() error {
	c.mu.Lock()
	c.closed = true
	conns := make([]net.Conn, 0, len(c.conns))
	for conn := range c.conns {
		conns = append(conns, conn)
	}
	c.conns = make(map[net.Conn]struct{})
	c.mu.Unlock()
	for _, conn := range conns {
		_ = conn.Close()
	}
	return c.inner.Close()
}

// Abort closes every tracked connection to force a reconnect.
func (c *reconnectableConnector) Abort() {
	c.mu.Lock()
	conns := make([]net.Conn, 0, len(c.conns))
	for conn := range c.conns {
		conns = append(conns, conn)
	}
	c.conns = make(map[net.Conn]struct{})
	c.mu.Unlock()
	for _, conn := range conns {
		_ = conn.Close()
	}
}

type trackedConn struct {
	net.Conn
	owner *reconnectableConnector
}

func (t *trackedConn) Close() error {
	t.owner.mu.Lock()
	delete(t.owner.conns, t.Conn)
	t.owner.mu.Unlock()
	return t.Conn.Close()
}

var _ = fmt.Sprintf
