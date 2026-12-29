package ping

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

const (
	icmpPayloadSize = 56
	ianaProtoICMP   = 1
	ianaProtoICMPv6 = 58
)

// ICMPPinger sends native ICMPv4 or ICMPv6 echo requests using golang.org/x/net/icmp.
// It tries unprivileged datagram ICMP sockets first (Linux ping_group_range) and
// falls back to raw ICMP sockets when permitted.
type ICMPPinger struct {
	family       Family
	conn         *icmp.PacketConn
	unprivileged bool
	hasTTLFlag   bool
	id           int
}

// NewICMPPinger opens an ICMP socket for the given IP family.
func NewICMPPinger(family Family) (*ICMPPinger, error) {
	var (
		conn         *icmp.PacketConn
		unprivileged bool
		err          error
	)

	var (
		udpNet, rawNet, listenAddr string
	)
	if family == FamilyIPv6 {
		udpNet = "udp6"
		rawNet = "ip6:ipv6-icmp"
		listenAddr = "::"
	} else {
		udpNet = "udp4"
		rawNet = "ip4:icmp"
		listenAddr = "0.0.0.0"
	}

	udpConn, udpErr := icmp.ListenPacket(udpNet, listenAddr)
	if udpErr == nil {
		conn = udpConn
		unprivileged = true
	} else {
		rawConn, rawErr := icmp.ListenPacket(rawNet, listenAddr)
		if rawErr == nil {
			conn = rawConn
			unprivileged = false
		} else {
			if IsPermissionError(rawErr) || IsPermissionError(udpErr) {
				return nil, fmt.Errorf("open %s ICMP socket: %w", family, rawErr)
			}
			return nil, fmt.Errorf("open %s ICMP socket (udp: %v; raw: %w)", family, udpErr, rawErr)
		}
	}

	hasTTLFlag := false
	if family == FamilyIPv6 {
		if pc := conn.IPv6PacketConn(); pc != nil {
			if err = pc.SetControlMessage(ipv6.FlagHopLimit, true); err == nil {
				hasTTLFlag = true
			}
		}
	} else {
		if pc := conn.IPv4PacketConn(); pc != nil {
			if err = pc.SetControlMessage(ipv4.FlagTTL, true); err == nil {
				hasTTLFlag = true
			}
		}
	}

	return &ICMPPinger{
		family:       family,
		conn:         conn,
		unprivileged: unprivileged,
		hasTTLFlag:   hasTTLFlag,
		id:           randomICMPID(),
	}, nil
}

func (p *ICMPPinger) Name() string {
	return "icmp"
}

func (p *ICMPPinger) Close() error {
	if p.conn == nil {
		return nil
	}
	return p.conn.Close()
}

func (p *ICMPPinger) PingOnce(ctx context.Context, target netip.Addr, seq int, timeout time.Duration) Result {
	res := Result{
		Family: p.family,
		Target: target,
		Seq:    seq,
		TTL:    -1,
		Engine: p.Name(),
	}

	seq16 := seq & 0xffff
	pkt, err := buildEchoRequest(p.family, p.id, seq16, icmpPayloadSize)
	if err != nil {
		res.Err = err
		return res
	}

	var dst net.Addr
	ip := net.IP(target.AsSlice())
	if p.unprivileged {
		dst = &net.UDPAddr{IP: ip}
	} else {
		dst = &net.IPAddr{IP: ip}
	}

	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := p.conn.SetDeadline(deadline); err != nil {
		res.Err = err
		return res
	}

	// Cancel blocked ReadFrom immediately if ctx is cancelled (e.g. Ctrl+C).
	stopCancel := context.AfterFunc(ctx, func() {
		_ = p.conn.SetDeadline(time.Now())
	})
	defer stopCancel()

	start := time.Now()
	if _, err := p.conn.WriteTo(pkt, dst); err != nil {
		if ctx.Err() != nil {
			res.Err = ctx.Err()
			return res
		}
		if isTimeoutErr(err) {
			res.TimedOut = true
			return res
		}
		res.Err = err
		return res
	}

	buf := make([]byte, 1500)
	proto := ianaProtoICMP
	if p.family == FamilyIPv6 {
		proto = ianaProtoICMPv6
	}

	for {
		n, ttl, peerAddr, readErr := p.readPacket(buf)
		if readErr != nil {
			if ctx.Err() != nil {
				res.Err = ctx.Err()
				return res
			}
			if isTimeoutErr(readErr) {
				res.TimedOut = true
				return res
			}
			res.Err = readErr
			return res
		}

		peerIP, ok := extractPeerIP(peerAddr)
		if !ok || peerIP != target.Unmap() {
			continue
		}

		msg, parseErr := icmp.ParseMessage(proto, buf[:n])
		if parseErr != nil {
			continue
		}

		if matchEchoReply(p.family, msg, p.id, seq16, p.unprivileged) {
			res.RTT = time.Since(start)
			res.TTL = ttl
			return res
		}
	}
}

func (p *ICMPPinger) readPacket(buf []byte) (int, int, net.Addr, error) {
	if p.hasTTLFlag {
		if p.family == FamilyIPv6 {
			if pc := p.conn.IPv6PacketConn(); pc != nil {
				n, cm, peer, err := pc.ReadFrom(buf)
				ttl := -1
				if cm != nil && cm.HopLimit > 0 {
					ttl = cm.HopLimit
				}
				return n, ttl, peer, err
			}
		} else {
			if pc := p.conn.IPv4PacketConn(); pc != nil {
				n, cm, peer, err := pc.ReadFrom(buf)
				ttl := -1
				if cm != nil && cm.TTL > 0 {
					ttl = cm.TTL
				}
				return n, ttl, peer, err
			}
		}
	}

	n, peer, err := p.conn.ReadFrom(buf)
	return n, -1, peer, err
}

func buildEchoRequest(family Family, id, seq, payloadSize int) ([]byte, error) {
	var msgType icmp.Type
	if family == FamilyIPv6 {
		msgType = ipv6.ICMPTypeEchoRequest
	} else {
		msgType = ipv4.ICMPTypeEcho
	}

	payload := make([]byte, payloadSize)
	for i := range payload {
		payload[i] = byte('a' + (i % 26))
	}
	if len(payload) >= 8 {
		binary.BigEndian.PutUint64(payload[:8], uint64(time.Now().UnixNano()))
	}

	msg := icmp.Message{
		Type: msgType,
		Code: 0,
		Body: &icmp.Echo{
			ID:   id,
			Seq:  seq,
			Data: payload,
		},
	}
	return msg.Marshal(nil)
}

func matchEchoReply(family Family, msg *icmp.Message, id, seq int, unprivileged bool) bool {
	if family == FamilyIPv6 {
		if msg.Type != ipv6.ICMPTypeEchoReply {
			return false
		}
	} else {
		if msg.Type != ipv4.ICMPTypeEchoReply {
			return false
		}
	}

	echo, ok := msg.Body.(*icmp.Echo)
	if !ok {
		return false
	}
	if echo.Seq != seq {
		return false
	}
	// On Linux unprivileged ICMP datagram sockets, the kernel replaces Echo.ID
	// with the socket's ephemeral port, so only raw sockets check ID.
	if !unprivileged && echo.ID != id {
		return false
	}
	return true
}

func extractPeerIP(addr net.Addr) (netip.Addr, bool) {
	var ip net.IP
	switch a := addr.(type) {
	case *net.IPAddr:
		ip = a.IP
	case *net.UDPAddr:
		ip = a.IP
	default:
		return netip.Addr{}, false
	}
	parsed, ok := netip.AddrFromSlice(ip)
	if !ok {
		return netip.Addr{}, false
	}
	return parsed.Unmap(), true
}

func isTimeoutErr(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// IsPermissionError reports whether err indicates insufficient OS privileges
// to open an ICMP socket.
func IsPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if os.IsPermission(err) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "operation not permitted") ||
		strings.Contains(lower, "access is denied") ||
		strings.Contains(lower, "forbidden by its access permissions") ||
		strings.Contains(lower, "requires elevation")
}

func randomICMPID() int {
	var b [2]byte
	if _, err := rand.Read(b[:]); err == nil {
		return int(binary.BigEndian.Uint16(b[:]))
	}
	return os.Getpid() & 0xffff
}
