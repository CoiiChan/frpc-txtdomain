// Package txtdomain resolves a frps endpoint (serverAddr / serverPort and
// optionally the transport protocol) from the TXT records of a fixed
// second-level domain.
//
// This is designed to work together with a STUN + DDNS writer: a small agent
// keeps publishing the current public IP / port of the frps server into a TXT
// record of a stable domain name. frpc-txtdomain then reads that TXT record and
// overrides the statically configured serverAddr / serverPort, so the client
// always follows the current public endpoint even when the public IP and port
// change over time.
package txtdomain

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Endpoint is the resolved frps endpoint.
type Endpoint struct {
	// Host is the IP or hostname to connect to.
	Host string
	// Port is the port to connect to.
	Port int
	// Protocol is an optional transport protocol hint (tcp/kcp/quic/websocket/wss).
	// Empty means "keep the configured protocol".
	Protocol string
	// Raw is the original TXT record content that produced this endpoint.
	Raw string
}

// Addr returns "host:port".
func (e Endpoint) Addr() string {
	return net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
}

// String returns a human readable representation used in logs.
func (e Endpoint) String() string {
	if e.Protocol != "" {
		return fmt.Sprintf("%s://%s", e.Protocol, e.Addr())
	}
	return e.Addr()
}

// Resolver looks up TXT records for a domain using a *net.Resolver.
type Resolver struct {
	// Domain is the fully qualified domain name whose TXT records are read.
	Domain string
	// NetResolver is the resolver used for the lookup. If nil, net.DefaultResolver
	// is used (which honours frpc's dnsServer setting).
	NetResolver *net.Resolver
	// Timeout bounds a single lookup. Defaults to 5s.
	Timeout time.Duration
}

// Resolve performs the TXT lookup and parses the first usable record.
func (r *Resolver) Resolve(ctx context.Context) (Endpoint, error) {
	if strings.TrimSpace(r.Domain) == "" {
		return Endpoint{}, fmt.Errorf("txtdomain: empty domain")
	}

	timeout := r.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res := r.NetResolver
	if res == nil {
		res = net.DefaultResolver
	}

	records, err := res.LookupTXT(lookupCtx, r.Domain)
	if err != nil {
		return Endpoint{}, fmt.Errorf("txtdomain: lookup TXT %q failed: %w", r.Domain, err)
	}
	if len(records) == 0 {
		return Endpoint{}, fmt.Errorf("txtdomain: no TXT records for %q", r.Domain)
	}

	var lastErr error
	for _, raw := range records {
		ep, err := Parse(raw)
		if err != nil {
			lastErr = err
			continue
		}
		return ep, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no parsable record")
	}
	return Endpoint{}, fmt.Errorf("txtdomain: no usable TXT record for %q: %w", r.Domain, lastErr)
}

// Parse parses a TXT record into an Endpoint.
//
// Accepted forms (whitespace around the value is ignored):
//
//	120.229.3.114:7410            -> host + port, protocol unchanged
//	tcp://120.229.3.114:7410      -> host + port + protocol tcp
//	ws://120.229.3.114:7410       -> host + port + protocol websocket
//	wss://120.229.3.114:7410      -> host + port + protocol wss
//	quic://120.229.3.114:7410     -> host + port + protocol quic
//	kcp://120.229.3.114:7410      -> host + port + protocol kcp
//	[2001:db8::1]:7410            -> IPv6 host + port
//	2001:db8::1                   -> IPv6 host, no port (invalid without port)
func Parse(raw string) (Endpoint, error) {
	s := strings.TrimSpace(raw)
	// A TXT record may be split into multiple quoted strings; drop surrounding
	// quotes and stray whitespace that some providers add.
	s = strings.Trim(s, "\"")
	s = strings.TrimSpace(s)
	if s == "" {
		return Endpoint{}, fmt.Errorf("empty record")
	}

	ep := Endpoint{Raw: raw}

	// Optional protocol prefix.
	if idx := strings.Index(s, "://"); idx >= 0 {
		proto := strings.ToLower(strings.TrimSpace(s[:idx]))
		ep.Protocol = normalizeProtocol(proto)
		s = s[idx+3:]
	}

	host, portStr, err := net.SplitHostPort(s)
	if err != nil {
		return Endpoint{}, fmt.Errorf("invalid host:port %q: %w", s, err)
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return Endpoint{}, fmt.Errorf("empty host in %q", s)
	}
	port, err := strconv.Atoi(strings.TrimSpace(portStr))
	if err != nil {
		return Endpoint{}, fmt.Errorf("invalid port %q: %w", portStr, err)
	}
	if port < 1 || port > 65535 {
		return Endpoint{}, fmt.Errorf("port out of range: %d", port)
	}
	ep.Host = host
	ep.Port = port
	return ep, nil
}

// normalizeProtocol maps common aliases to the values frp understands.
func normalizeProtocol(p string) string {
	switch p {
	case "ws", "websocket":
		return "websocket"
	case "wss":
		return "wss"
	case "tcp":
		return "tcp"
	case "kcp":
		return "kcp"
	case "quic":
		return "quic"
	default:
		// Unknown scheme: keep as-is so the caller can decide to ignore it.
		return p
	}
}
