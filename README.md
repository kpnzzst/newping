# newping

**newping** is a cross-platform IPv4 and IPv6 ping tool for Windows and Linux. It resolves a hostname, probes its available IP addresses, and reports replies and network statistics in a readable terminal interface.

## Features

- Ping IPv4 and IPv6 addresses, together or separately
- Resolve hostnames and display the resolved address for each family
- Show your public IPv4 and IPv6 addresses
- Use native ICMP sockets or the operating system's `ping` command
- Automatically fall back to system ping if native ICMP access is denied
- Run a fixed number of probes or ping continuously
- Display packet loss and round-trip time statistics

## Supported Systems

| Operating system | Architectures in release builds |
| :--- | :--- |
| Linux | AMD64 (`amd64`), ARM64 (`arm64`) |
| Windows | AMD64 (`amd64`), ARM64 (`arm64`) |

These are the official release targets. macOS is not currently a supported release target.

## How It Works

Run `newping` with a hostname or IP address. By default, it:

1. Resolves available IPv4 and IPv6 addresses for the target.
2. Looks up your public IPv4 and IPv6 addresses.
3. Chooses an ICMP engine for each enabled IP family.
4. Sends echo requests and prints each reply or timeout.
5. Summarizes sent, received, lost packets and round-trip times.

IPv4 and IPv6 are handled independently: if the target has no address for one family, or that family cannot be reached, the other can still be tested. Public IP lookup can be disabled with `--no-public-ip`.

## Installation

Download the binary for your operating system and architecture from [GitHub Releases](../../releases).

On Linux, make the downloaded file executable and run it:

```bash
chmod +x newping-linux-amd64
./newping-linux-amd64 --help
```

Use `newping-linux-arm64` for ARM64 Linux. On Windows, run `newping-windows-amd64.exe` or `newping-windows-arm64.exe`. Add the binary's directory to `PATH` to invoke it as `newping`.

## Usage

```text
newping [flags] <host|ip>
```

Flags can be placed before or after the target:

```bash
newping example.com
newping example.com -c 6
newping -t 1.1.1.1
newping -4 example.com
newping -6 example.com --engine system
newping example.com --no-public-ip --no-color
```

### Options

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-c`, `--count <n>` | `4` | Requests per IP family; must be at least `1` |
| `-t`, `--continuous` | `false` | Ping until interrupted with `Ctrl+C` |
| `-i`, `--interval <dur>` | `1s` | Delay between requests |
| `-W`, `--timeout <dur>` | `2s` | Wait time for each reply |
| `-4`, `--ipv4-only` | `false` | Resolve and ping IPv4 only |
| `-6`, `--ipv6-only` | `false` | Resolve and ping IPv6 only |
| `--engine <mode>` | `auto` | Ping engine: `auto`, `icmp`, or `system` |
| `--no-public-ip` | `false` | Skip public IP lookup |
| `--no-color` | `false` | Disable ANSI-colored output |
| `-v`, `--version` | | Print version and exit |
| `-h`, `--help` | | Print help and exit |

Duration values use Go duration syntax, such as `500ms`, `1s`, or `2m`.

## Ping Engines and Permissions

- **`auto` (default):** Tries native ICMP first and falls back to the system ping command when socket permissions are unavailable.
- **`icmp`:** Requires native ICMP socket access; does not fall back.
- **`system`:** Runs the operating system's ping command (`ping`/`ping6` on Linux, `ping.exe` on Windows). The command must be available on `PATH`.

On Linux, native ICMP first attempts unprivileged datagram sockets; raw sockets may require root or `CAP_NET_RAW`. On Windows, native ICMP may require elevated privileges. The `auto` engine can use system ping instead when native access is denied.

## Example Output

```text
newping — example.com

My Public IP
  IPv4 : 203.0.113.42
  IPv6 : Unavailable

[IPv4] example.com -> 192.0.2.10
  Reply from 192.0.2.10: seq=1 time=12.4 ms ttl=118 (icmp)
  Reply from 192.0.2.10: seq=2 time=11.9 ms ttl=118 (icmp)
  --- 192.0.2.10 IPv4 summary ---
  Packets: sent=2 received=2 lost=0 (0.0% loss)
  RTT    : min=11.9 ms avg=12.2 ms max=12.4 ms stddev=0.2 ms

[IPv6] example.com -> 2001:db8::10
  Reply from 2001:db8::10: seq=1 time=13.2 ms ttl=118 (icmp)
```

## Exit Codes

| Code | Meaning |
| :---: | :--- |
| `0` | At least one ping reply was received |
| `1` | All ping probes failed or timed out |
| `2` | Invalid command-line usage or target resolution failed |

In continuous mode, press `Ctrl+C` to stop. If both families are active, replies interleave and final summaries are printed when the run ends.

## Build from Source

Requires Go `1.26` or newer.

```bash
git clone https://github.com/kpnzzst/newping.git
cd newping
go build -o bin/newping ./cmd/newping
```

Build all official Linux and Windows release binaries:

```bash
make build-all
```

## Development

```bash
go vet ./...
go test -v -race ./...
```
