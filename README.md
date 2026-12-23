# frpc-txtdomain

> An [frp](https://github.com/fatedier/frp) client (`frpc`) that resolves its **server endpoint from a domain's TXT record** instead of a static `serverAddr` / `serverPort`.
>
> Wire-compatible with the official, **unmodified `frps`**. Drop-in replacement for `frpc`.

---

## Why

When you expose an `frps` server on a **dynamic public IP and port** (e.g. behind CGNAT, a home broadband line that changes IP, or a STUN-discovered port that changes on every restart), you cannot hard-code `serverAddr` / `serverPort` in `frpc`.

A common pattern is:

1. A **STUN + DDNS agent** running next to `frps` discovers the current public `IP:port`.
2. It writes that value into a **TXT record** of a **fixed second-level domain** (e.g. `frps.example.com`).
3. `frpc-txtdomain` reads that TXT record and uses it as the server endpoint.

The result: the client always follows the current public endpoint through a **stable domain name**, giving you a **dynamic public fallback path** without ever editing the client config.

```
          (changes over time)                (fixed)
  public IP:port  ──►  TXT record of frps.example.com  ──►  frpc-txtdomain
  120.229.3.114:7410      "120.229.3.114:7410"              connects here
```

## How it works

- On **every dial** (initial connect *and* each reconnect) `frpc-txtdomain` looks up the TXT record of the configured domain and overrides `serverAddr` / `serverPort` (and optionally `transport.protocol`) in memory before connecting.
- While connected, a **background watcher** re-reads the TXT record periodically. If the endpoint changes, it **aborts the current control connection**, which makes `frpc`'s built-in reconnect loop dial the **new** endpoint immediately.
- If the TXT lookup fails, it **falls back** to the statically configured `serverAddr` / `serverPort`, so a temporary DNS outage does not take the client down.
- Everything else (auth, TLS, proxies, visitors, admin API, metrics…) is the **stock frp client** — only the endpoint resolution is changed.

## TXT record format

The TXT record may contain any of the following forms (whitespace and surrounding quotes are ignored):

| TXT content                       | Resulting endpoint                | Notes                                   |
| --------------------------------- | --------------------------------- | --------------------------------------- |
| `120.229.3.114:7410`              | `120.229.3.114:7410`              | host + port, protocol unchanged         |
| `tcp://120.229.3.114:7410`        | `120.229.3.114:7410`, proto `tcp` | protocol applied only with `--txt-domain-protocol` |
| `ws://120.229.3.114:7410`         | `120.229.3.114:7410`, proto `websocket` | `ws` is normalized to `websocket` |
| `wss://120.229.3.114:7410`        | `120.229.3.114:7410`, proto `wss` |                                         |
| `quic://120.229.3.114:7410`       | `120.229.3.114:7410`, proto `quic`|                                         |
| `kcp://120.229.3.114:7410`        | `120.229.3.114:7410`, proto `kcp` |                                         |
| `[2001:db8::1]:7410`              | `[2001:db8::1]:7410`              | IPv6 supported                          |

**Recommendation:** write the **plain `IP:port`** form (e.g. `120.229.3.114:7410`) if you only want to override the address. Use the `scheme://IP:port` form only if you also want the transport protocol to follow the record (and run with `--txt-domain-protocol`).

> The IP/port above are examples only.

## Install / build

### Prebuilt binaries (recommended)

Download the archive for your platform from the [Releases](https://github.com/CoiiChan/frpc-txtdomain/releases) page:

| Platform | Archive |
| --- | --- |
| Windows x86-64 | `frpc-txtdomain_<version>_windows_amd64.zip` |
| Linux x86-64 | `frpc-txtdomain_<version>_linux_amd64.tar.gz` |
| Linux ARM64 (Raspberry Pi 4/5, ARM64 Debian/Ubuntu) | `frpc-txtdomain_<version>_linux_arm64.tar.gz` |
| Linux ARMv7 (Raspberry Pi 2/3, 32-bit Debian/Ubuntu) | `frpc-txtdomain_<version>_linux_armv7.tar.gz` |

Each archive contains the binary, `frpc.toml.example`, `README.md` and `LICENSE`. A `checksums.txt` with SHA-256 hashes is published alongside the archives.

```bash
# Linux example
tar -xzf frpc-txtdomain_<version>_linux_amd64.tar.gz
cd frpc-txtdomain_<version>_linux_amd64
cp frpc.toml.example frpc.toml
./frpc-txtdomain -c frpc.toml --txt-domain frphome.coiichan.com
```

### Build from source

Requires Go 1.26+.

```bash
git clone https://github.com/CoiiChan/frpc-txtdomain.git
cd frpc-txtdomain
make build          # -> bin/frpc-txtdomain
```

Or:

```bash
go build -tags noweb -o bin/frpc-txtdomain ./cmd/frpc-txtdomain
```

### Cross-compile all release archives

```bash
VERSION=0.72.1 ./hack/build-release.sh   # -> dist/*.zip, dist/*.tar.gz, dist/checksums.txt
```

The release version tracks the frp tag it is built against (currently `v0.72.1`), so it is easy to match when upstream frp updates.

## Usage

`frpc-txtdomain` accepts the same flags and config files as `frpc`, plus a few TXT-domain flags:

| Flag                     | Default | Description                                                              |
| ------------------------ | ------- | ------------------------------------------------------------------------ |
| `--txt-domain`           | `""`    | Fixed domain whose TXT record holds the endpoint. Empty disables the feature (behaves like stock `frpc`). |
| `--txt-domain-interval`  | `60s`   | How often to re-read the TXT record while connected.                     |
| `--txt-domain-protocol`  | `false` | Also override `transport.protocol` from the TXT scheme (`tcp://`, `ws://`, …). |

```bash
# Use the TXT record for the endpoint
./bin/frpc-txtdomain -c frpc.toml --txt-domain frps.example.com

# Also follow the transport protocol from the record, refresh every 30s
./bin/frpc-txtdomain -c frpc.toml \
  --txt-domain frps.example.com \
  --txt-domain-interval 30s \
  --txt-domain-protocol
```

### Config file

A ready-to-edit example lives at [`conf/frpc.toml.example`](conf/frpc.toml.example):

```bash
cp conf/frpc.toml.example frpc.toml
```

`frpc.toml` is a normal frp client config. `serverAddr` / `serverPort` become **fallbacks** used only when the TXT lookup fails:

```toml
serverAddr = "127.0.0.1"   # fallback only
serverPort = 7000          # fallback only
loginFailExit = false

auth.method = "token"
auth.token = "your-token"

[[proxies]]
name = "ssh"
type = "tcp"
localIP = "127.0.0.1"
localPort = 22
remotePort = 6000
```

The TXT lookup uses the same DNS resolver as frp, so `dnsServer` in the config (or `--dns_server`) is honoured:

```toml
dnsServer = "223.5.5.5"
```

## Publishing the TXT record (example)

Any DDNS provider that supports TXT records works. For example, with a generic DNS API you would set:

```
frps.example.com.  TXT  "120.229.3.114:7410"
```

Your STUN/DDNS agent should update this record whenever the public IP or port changes. `frpc-txtdomain` will pick up the change within `--txt-domain-interval`.

## Compatibility

- **frps:** works against the official `frps` (tested against frp `v0.73.0`). No server-side changes.
- **Protocols:** `tcp`, `websocket`, `wss`, `kcp`, `quic` (whatever the underlying frp client supports).
- **Config formats:** TOML / YAML / JSON (same as frp). Legacy INI is accepted with a deprecation warning.

## How it is built

The project is a thin wrapper around the upstream `github.com/fatedier/frp` client:

- `internal/txtdomain` — parses TXT records into an endpoint (`host`, `port`, optional `protocol`).
- `internal/client` — a custom `ConnectorCreator` that resolves the endpoint before each dial, plus a watcher that aborts the current connections when the endpoint changes.
- `cmd/frpc-txtdomain` — a CLI mirroring `frpc` with the extra TXT-domain flags.

Because it reuses the upstream client package, all frp features and the frps wire protocol remain intact.

## License

[Apache-2.0](LICENSE). `frpc-txtdomain` is an independent project and is **not** affiliated with the frp project, though it builds on it.
