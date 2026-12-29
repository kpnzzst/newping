package ping

import (
	"context"
	"fmt"
	"net/netip"
	"time"
)

// SelectEngine constructs a Pinger according to mode.
// In EngineAuto mode, permission errors opening native ICMP sockets fall back
// transparently to the OS ping command and return a human-readable notice.
func SelectEngine(mode EngineMode, family Family) (Pinger, string, error) {
	switch mode {
	case EngineSystem:
		return NewSystemPinger(family), "", nil
	case EngineICMP:
		p, err := NewICMPPinger(family)
		if err != nil {
			return nil, "", err
		}
		return p, "", nil
	case EngineAuto:
		p, err := NewICMPPinger(family)
		if err == nil {
			return p, "", nil
		}
		if IsPermissionError(err) {
			notice := fmt.Sprintf("native %s ICMP unavailable (%v); falling back to system ping", family, err)
			return NewSystemPinger(family), notice, nil
		}
		return nil, "", err
	default:
		return nil, "", fmt.Errorf("unknown engine mode %q", mode)
	}
}

// RunSequence executes ping probes according to opts, invoking onResult for each probe
// immediately after it completes. It returns accumulated summary statistics.
func RunSequence(ctx context.Context, pinger Pinger, target netip.Addr, opts Options, onResult func(Result)) Stats {
	var tracker StatsTracker

	for seq := 1; opts.Continuous || seq <= opts.Count; seq++ {
		if ctx.Err() != nil {
			break
		}

		res := pinger.PingOnce(ctx, target, seq, opts.Timeout)
		if ctx.Err() != nil && res.Err == ctx.Err() {
			break
		}

		tracker.Add(res)
		if onResult != nil {
			onResult(res)
		}

		if !opts.Continuous && seq >= opts.Count {
			break
		}

		timer := time.NewTimer(opts.Interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return tracker.Summary()
		case <-timer.C:
		}
	}

	return tracker.Summary()
}
