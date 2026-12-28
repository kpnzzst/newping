CLI Interface & Flags

Usage: newping [flags] <host|ip> (flags accepted both before and after the target).

Flag	Default	Description
-c, --count	4	Number of echo requests per IP family (must be ≥ 1)
-t, --continuous	false	Ping continuously until Ctrl+C (overrides -c)
-i, --interval	1s	Delay between ping attempts
-W, --timeout	2s	Timeout waiting for each echo reply
-4, --ipv4-only	false	Only resolve and ping IPv4
-6, --ipv6-only	false	Only resolve and ping IPv6
--engine	auto	Ping engine: auto, icmp, or system
--no-public-ip	false	Skip fetching public IPv4/IPv6 addresses
--no-color	false	Disable ANSI colors (also auto-disabled when non-TTY or NO_COLOR is set)
-v, --version	false	Print version and exit
-h, --help	false	Print usage and exit

Exit codes:

0: at least one ping reply received.
1: all pings failed/timed out or target could not be resolved.
2: invalid CLI usage/flags.
