package ping

import (
	"errors"
	"fmt"
	"syscall"
	"testing"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func TestIsPermissionError(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("network is unreachable"), false},
		{syscall.EPERM, true},
		{syscall.EACCES, true},
		{fmt.Errorf("wrap: %w", syscall.EACCES), true},
		{errors.New("socket: permission denied"), true},
		{errors.New("An attempt was made to access a socket in a way forbidden by its access permissions."), true},
		{errors.New("Access is denied."), true},
	}

	for _, tc := range cases {
		if got := IsPermissionError(tc.err); got != tc.want {
			t.Errorf("IsPermissionError(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestBuildAndMatchEchoPackets(t *testing.T) {
	pkt4, err := buildEchoRequest(FamilyIPv4, 1234, 7, 56)
	if err != nil {
		t.Fatalf("buildEchoRequest IPv4 error: %v", err)
	}
	parsed4, err := icmp.ParseMessage(ianaProtoICMP, pkt4)
	if err != nil {
		t.Fatalf("ParseMessage IPv4 error: %v", err)
	}
	if parsed4.Type != ipv4.ICMPTypeEcho {
		t.Fatalf("got type %v, want echo request", parsed4.Type)
	}

	reply4 := &icmp.Message{
		Type: ipv4.ICMPTypeEchoReply,
		Body: &icmp.Echo{ID: 1234, Seq: 7},
	}
	if !matchEchoReply(FamilyIPv4, reply4, 1234, 7, false) {
		t.Fatalf("expected raw IPv4 reply to match")
	}
	if matchEchoReply(FamilyIPv4, reply4, 9999, 7, false) {
		t.Fatalf("expected raw IPv4 reply with wrong ID to fail")
	}
	if !matchEchoReply(FamilyIPv4, reply4, 9999, 7, true) {
		t.Fatalf("expected unprivileged IPv4 reply to ignore rewritten ID")
	}
	if matchEchoReply(FamilyIPv4, reply4, 1234, 8, true) {
		t.Fatalf("expected unprivileged IPv4 reply with wrong seq to fail")
	}

	reply6 := &icmp.Message{
		Type: ipv6.ICMPTypeEchoReply,
		Body: &icmp.Echo{ID: 4321, Seq: 3},
	}
	if !matchEchoReply(FamilyIPv6, reply6, 4321, 3, false) {
		t.Fatalf("expected raw IPv6 reply to match")
	}
	if matchEchoReply(FamilyIPv6, reply4, 1234, 7, false) {
		t.Fatalf("expected IPv4 reply type not to match IPv6")
	}
}
