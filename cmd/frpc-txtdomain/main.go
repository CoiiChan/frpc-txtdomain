// Command frpc-txtdomain is a drop-in frpc that resolves its frps endpoint
// (serverAddr / serverPort, and optionally transport protocol) from the TXT
// records of a fixed domain name. It stays wire-compatible with the official
// frps, so it can be used against any unmodified frps.
//
// The typical use case: a STUN + DDNS agent keeps publishing the current public
// IP:port of an frps server into a TXT record of a stable second-level domain.
// frpc-txtdomain reads that record and follows the endpoint as it changes,
// providing a dynamic public fallback path for the client.
package main

import (
	"github.com/fatedier/frp/pkg/util/system"

	"github.com/CoiiChan/frpc-txtdomain/cmd/frpc-txtdomain/sub"
)

func main() {
	system.EnableCompatibilityMode()
	sub.Execute()
}
