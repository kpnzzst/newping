package ping

import (
	"context"
	"net/netip"
	"time"
)

// Family identifies an IP address family.
type Family string

const (
	FamilyIPv4 Family = "IPv4"
	FamilyIPv6 Family = "IPv6"
)

// EngineMode selects how echo requests are sent.
type EngineMode string

const (
	EngineAuto   EngineMode = "auto"
	EngineICMP   EngineMode = "icmp"
	EngineSystem EngineMode = "system"
)

// Result represents the outcome of a single ping attempt.
type Result struct {
	Family   Family
	Target   netip.Addr
	Seq      int
	RTT      time.Duration
	TTL      int // -1 when unavailable
	Engine   string
	TimedOut bool
	Err      error
}

// Stats summarizes a series of ping results.
type Stats struct {
	Sent     int
	Received int
	Lost     int
	LossPct  float64
	Min      time.Duration
	Avg      time.Duration
	Max      time.Duration
	StdDev   time.Duration
}

// Options configures a ping sequence.
type Options struct {
	Family     Family
	Count      int
	Continuous bool
	Interval   time.Duration
	Timeout    time.Duration
}

// Pinger sends single echo probes to an IP address.
type Pinger interface {
	PingOnce(ctx context.Context, target netip.Addr, seq int, timeout time.Duration) Result
	Name() string
	Close() error
}
