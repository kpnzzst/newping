package output

import (
	"bytes"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/kpnzzst/newping/internal/netinfo"
	"github.com/kpnzzst/newping/internal/ping"
)

func TestFormatterPlainStackedOutput(t *testing.T) {
	var buf bytes.Buffer
	f := NewFormatter(&buf, false)

	f.PrintBanner("www.google.com")
	f.PrintPublicIPs(netinfo.PublicIPResult{
		IPv4:    netip.MustParseAddr("203.0.113.42"),
		IPv6Err: errors.New("no route"),
	}, true, true)

	ip4 := netip.MustParseAddr("142.250.199.36")
	f.PrintSectionHeader(ping.FamilyIPv4, "www.google.com", ip4)
	f.PrintResult(ping.Result{
		Family: ping.FamilyIPv4,
		Target: ip4,
		Seq:    1,
		RTT:    12400 * time.Microsecond,
		TTL:    118,
		Engine: "icmp",
	}, false)
	f.PrintResult(ping.Result{
		Family:   ping.FamilyIPv4,
		Target:   ip4,
		Seq:      2,
		TTL:      -1,
		Engine:   "system",
		TimedOut: true,
	}, false)
	f.PrintSummary(ping.FamilyIPv4, ip4, ping.Stats{
		Sent:     2,
		Received: 1,
		Lost:     1,
		LossPct:  50.0,
		Min:      12400 * time.Microsecond,
		Avg:      12400 * time.Microsecond,
		Max:      12400 * time.Microsecond,
		StdDev:   0,
	})
	f.PrintSectionUnavailable(ping.FamilyIPv6, "www.google.com", "No IPv6 (AAAA) record found")

	out := buf.String()
	expected := []string{
		"newping — www.google.com",
		"My Public IP",
		"IPv4 : 203.0.113.42",
		"IPv6 : Unavailable",
		"[IPv4] www.google.com -> 142.250.199.36",
		"Reply from 142.250.199.36: seq=1 time=12.4 ms ttl=118 (icmp)",
		"Request timed out for 142.250.199.36: seq=2 (system)",
		"--- 142.250.199.36 IPv4 summary ---",
		"Packets: sent=2 received=1 lost=1 (50.0% loss)",
		"RTT    : min=12.4 ms avg=12.4 ms max=12.4 ms stddev=0.0 ms",
		"[IPv6] www.google.com -> No IPv6 (AAAA) record found",
	}

	for _, want := range expected {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\nfull output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Errorf("plain output should not contain ANSI escape codes")
	}
}

func TestFormatterInterleavedAndColor(t *testing.T) {
	var buf bytes.Buffer
	f := NewFormatter(&buf, true)
	ip6 := netip.MustParseAddr("::1")
	f.PrintResult(ping.Result{
		Family: ping.FamilyIPv6,
		Target: ip6,
		Seq:    1,
		RTT:    500 * time.Microsecond,
		TTL:    -1,
		Engine: "icmp",
	}, true)

	out := buf.String()
	if !strings.Contains(out, "[IPv6]") || !strings.Contains(out, "0.5 ms") || !strings.Contains(out, "\x1b[") {
		t.Fatalf("unexpected colored interleaved output: %q", out)
	}
	if strings.Contains(out, "ttl=") {
		t.Fatalf("expected ttl to be omitted when TTL=-1, got: %q", out)
	}
}
