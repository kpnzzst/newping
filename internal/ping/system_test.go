package ping

import (
	"net/netip"
	"testing"
	"time"
)

func TestParseSystemOutput(t *testing.T) {
	tests := []struct {
		name        string
		out         string
		wantOK      bool
		wantRTT     time.Duration
		wantTTL     int
		wantTimeout bool
		wantErr     bool
	}{
		{
			name: "linux ipv4",
			out: `PING 142.250.199.36 (142.250.199.36) 56(84) bytes of data.
64 bytes from 142.250.199.36: icmp_seq=1 ttl=118 time=12.4 ms

--- 142.250.199.36 ping statistics ---
1 packets transmitted, 1 received, 0% packet loss, time 0ms
rtt min/avg/max/mdev = 12.400/12.400/12.400/0.000 ms`,
			wantOK:  true,
			wantRTT: 12400 * time.Microsecond,
			wantTTL: 118,
		},
		{
			name: "linux ipv6",
			out: `PING 2404:6800:4001:80f::2004(2404:6800:4001:80f::2004) 56 data bytes
64 bytes from 2404:6800:4001:80f::2004: icmp_seq=1 ttl=117 time=0.82 ms`,
			wantOK:  true,
			wantRTT: 820 * time.Microsecond,
			wantTTL: 117,
		},
		{
			name: "windows ipv4",
			out: `Pinging 142.250.199.36 with 32 bytes of data:
Reply from 142.250.199.36: bytes=32 time=14ms TTL=118

Ping statistics for 142.250.199.36:
    Packets: Sent = 1, Received = 1, Lost = 0 (0% loss),
Approximate round trip times in milli-seconds:
    Minimum = 14ms, Maximum = 14ms, Average = 14ms`,
			wantOK:  true,
			wantRTT: 14 * time.Millisecond,
			wantTTL: 118,
		},
		{
			name: "windows sub-millisecond",
			out: `Reply from 127.0.0.1: bytes=32 time<1ms TTL=128`,
			wantOK:  true,
			wantRTT: 500 * time.Microsecond,
			wantTTL: 128,
		},
		{
			name: "windows ipv6 no ttl",
			out: `Reply from ::1: time<1ms`,
			wantOK:  true,
			wantRTT: 500 * time.Microsecond,
			wantTTL: -1,
		},
		{
			name: "german windows locale",
			out: `Antwort von 8.8.8.8: Bytes=32 Zeit=19ms TTL=115`,
			wantOK:  true,
			wantRTT: 19 * time.Millisecond,
			wantTTL: 115,
		},
		{
			name:        "windows timeout",
			out:         `Request timed out.`,
			wantTimeout: true,
		},
		{
			name: "linux timeout",
			out: `PING 192.0.2.1 (192.0.2.1) 56(84) bytes of data.

--- 192.0.2.1 ping statistics ---
1 packets transmitted, 0 received, 100% packet loss, time 0ms`,
			wantTimeout: true,
		},
		{
			name:    "linux unreachable",
			out:     `ping: connect: Network is unreachable`,
			wantErr: true,
		},
		{
			name:    "windows transmit failed",
			out:     `PING: transmit failed. General failure.`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rtt, ttl, ok, timedOut, errMsg := parseSystemOutput(tc.out)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (rtt=%v ttl=%d timeout=%v err=%q)", ok, tc.wantOK, rtt, ttl, timedOut, errMsg)
			}
			if tc.wantOK {
				if rtt != tc.wantRTT {
					t.Fatalf("rtt = %v, want %v", rtt, tc.wantRTT)
				}
				if ttl != tc.wantTTL {
					t.Fatalf("ttl = %d, want %d", ttl, tc.wantTTL)
				}
			}
			if tc.wantTimeout && !timedOut {
				t.Fatalf("expected timedOut=true")
			}
			if tc.wantErr && errMsg == "" {
				t.Fatalf("expected non-empty errMsg")
			}
		})
	}
}

func TestBuildSystemPingCommand(t *testing.T) {
	ip4 := netip.MustParseAddr("1.1.1.1")
	bin, args := buildSystemPingCommand("linux", FamilyIPv4, ip4, 1500*time.Millisecond)
	if bin != "ping" || len(args) != 7 || args[0] != "-4" || args[5] != "2" {
		t.Fatalf("unexpected linux command: %s %v", bin, args)
	}

	ip6 := netip.MustParseAddr("::1")
	bin, args = buildSystemPingCommand("windows", FamilyIPv6, ip6, 1500*time.Millisecond)
	if bin != "ping" || len(args) != 6 || args[0] != "-6" || args[4] != "1500" {
		t.Fatalf("unexpected windows command: %s %v", bin, args)
	}
}
