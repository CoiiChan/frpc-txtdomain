package txtdomain

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in       string
		host     string
		port     int
		protocol string
		wantErr  bool
	}{
		{"120.229.3.114:7410", "120.229.3.114", 7410, "", false},
		{" 120.229.3.114:7410 ", "120.229.3.114", 7410, "", false},
		{"tcp://120.229.3.114:7410", "120.229.3.114", 7410, "tcp", false},
		{"ws://120.229.3.114:7410", "120.229.3.114", 7410, "websocket", false},
		{"websocket://120.229.3.114:7410", "120.229.3.114", 7410, "websocket", false},
		{"wss://120.229.3.114:7410", "120.229.3.114", 7410, "wss", false},
		{"quic://120.229.3.114:7410", "120.229.3.114", 7410, "quic", false},
		{"kcp://example.com:7000", "example.com", 7000, "kcp", false},
		{"[2001:db8::1]:7410", "2001:db8::1", 7410, "", false},
		{"\"120.229.3.114:7410\"", "120.229.3.114", 7410, "", false},
		{"", "", 0, "", true},
		{"120.229.3.114", "", 0, "", true},
		{"120.229.3.114:99999", "", 0, "", true},
		{"120.229.3.114:abc", "", 0, "", true},
	}
	for _, c := range cases {
		ep, err := Parse(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("Parse(%q): expected error, got %+v", c.in, ep)
			}
			continue
		}
		if err != nil {
			t.Errorf("Parse(%q): unexpected error: %v", c.in, err)
			continue
		}
		if ep.Host != c.host || ep.Port != c.port || ep.Protocol != c.protocol {
			t.Errorf("Parse(%q) = %+v, want host=%q port=%d proto=%q", c.in, ep, c.host, c.port, c.protocol)
		}
	}
}

func TestEndpointAddr(t *testing.T) {
	ep := Endpoint{Host: "120.229.3.114", Port: 7410}
	if got := ep.Addr(); got != "120.229.3.114:7410" {
		t.Fatalf("Addr() = %q", got)
	}
	ep6 := Endpoint{Host: "2001:db8::1", Port: 7410}
	if got := ep6.Addr(); got != "[2001:db8::1]:7410" {
		t.Fatalf("Addr() v6 = %q", got)
	}
}
