# newping

A cross-platform **Windows / Linux** command-line ping tool written in Go.

Running `newping <host>` displays:
- Your **public IPv4 and IPv6 addresses**
- A stacked **IPv4** section (resolved address, ping replies, and summary stats)
- A stacked **IPv6** section (resolved address, ping replies, and summary stats)

## Example Output

```text
newping — www.google.com

My Public IP
  IPv4 : 203.0.113.42
  IPv6 : Unavailable

[IPv4] www.google.com -> 142.250.199.36
  Reply from 142.250.199.36: seq=1 time=12.4 ms ttl=118 (icmp)
  Reply from 142.250.199.36: seq=2 time=11.9 ms ttl=118 (icmp)
  Reply from 142.250.199.36: seq=3 time=12.8 ms ttl=118 (icmp)
  Reply from 142.250.199.36: seq=4 time=12.1 ms ttl=118 (icmp)
  --- 142.250.199.36 IPv4 summary ---
  Packets: sent=4 received=4 lost=0 (0.0% loss)
  RTT    : min=11.9 ms avg=12.3 ms max=12.8 ms stddev=0.3 ms

[IPv6] www.google.com -> 2404:6800:4001:80f::2004
  Reply from 2404:6800:4001:80f::2004: seq=1 time=13.2 ms ttl=118 (icmp)
  Reply from 2404:6800:4001:80f::2004: seq=2 time=12.9 ms ttl=118 (icmp)
  Reply from 2404:6800:4001:80f::2004: seq=3 time=13.1 ms ttl=118 (icmp)
  Reply from 2404:6800:4001:80f::2004: seq=4 time=13.0 ms ttl=118 (icmp)
  --- 2404:6800:4001:80f::2004 IPv6 summary ---
  Packets: sent=4 received=4 lost=0 (0.0% loss)
  RTT    : min=12.9 ms avg=13.1 ms max=13.2 ms stddev=0.1 ms
```

## Usage

`newping [flags] <host|ip>` (flags accepted both before and after the target).

```bash
newping www.google.com
newping www.google.com -c 6
newping -t www.google.com
newping -4 1.1.1.1
newping -6 www.google.com --engine system
newping www.google.com --no-public-ip --no-color
```

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-c`, `--count <n>` | `4` | Number of echo requests per IP family (must be ≥ 1) |
| `-t`, `--continuous` | `false` | Ping continuously until `Ctrl+C` (overrides `-c`) |
| `-i`, `--interval <dur>` | `1s` | Delay between ping attempts |
| `-W`, `--timeout <dur>` | `2s` | Timeout waiting for each echo reply |
| `-4`, `--ipv4-only` | `false` | Only resolve and ping IPv4 |
| `-6`, `--ipv6-only` | `false` | Only resolve and ping IPv6 |
| `--engine <mode>` | `auto` | Ping engine: `auto`, `icmp`, or `system` |
| `--no-public-ip` | `false` | Skip fetching public IPv4/IPv6 addresses |
| `--no-color` | `false` | Disable ANSI colors (also auto-disabled when non-TTY or `NO_COLOR` is set) |
| `-v`, `--version` | `false` | Print version and exit |
| `-h`, `--help` | `false` | Print usage and exit |

### Exit Codes

- `0`: at least one ping reply received.
- `1`: all pings failed/timed out or target could not be resolved.
- `2`: invalid CLI usage/flags.

In continuous mode (`-t`) with both IPv4 and IPv6 enabled, live replies interleave with `[IPv4]` / `[IPv6]` prefixes and stacked summaries print when you press `Ctrl+C`.

## Ping Engines & Permissions

- **`auto` (default)**: tries native ICMP first, then transparently falls back to the OS `ping` command if the OS denies socket permission.
  - **Linux**: tries unprivileged ICMP datagram sockets (`udp4`/`udp6`, controlled by `net.ipv4.ping_group_range`), then raw ICMP (`ip4:icmp`/`ip6:ipv6-icmp`, requires root or `CAP_NET_RAW`), then system `ping` / `ping6`.
  - **Windows**: raw ICMP requires Administrator privileges; non-admin terminals automatically fall back to `ping.exe`.
- **`icmp`**: require native ICMP sockets.
- **`system`**: always use the OS `ping` command.

## Build from Source

Requires Go 1.26+ (or automatic Go toolchain download).

```bash
# Current platform
go build -o bin/newping ./cmd/newping

# Cross-compile for Linux and Windows
make build-all
```

Or directly:

```bash
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o bin/newping ./cmd/newping
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o bin/newping.exe ./cmd/newping
```

## Testing

```bash
go vet ./...
go test -v -race ./...
```
