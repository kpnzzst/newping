package output

import (
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/kpnzzst/newping/internal/netinfo"
	"github.com/kpnzzst/newping/internal/ping"
)

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
)

// Formatter renders newping output in stacked IPv4/IPv6 sections.
type Formatter struct {
	w     io.Writer
	color bool
}

// NewFormatter creates a Formatter writing to w.
func NewFormatter(w io.Writer, color bool) *Formatter {
	return &Formatter{w: w, color: color}
}

// ShouldUseColor returns true when ANSI colors are appropriate for out.
func ShouldUseColor(out *os.File, noColorFlag bool) bool {
	if noColorFlag {
		return false
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	term := os.Getenv("TERM")
	if strings.EqualFold(term, "dumb") {
		return false
	}
	if out == nil {
		return false
	}
	info, err := out.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func (f *Formatter) paint(code, text string) string {
	if !f.color || code == "" {
		return text
	}
	return code + text + ansiReset
}

// PrintBanner prints the command title line.
func (f *Formatter) PrintBanner(target string) {
	fmt.Fprintf(f.w, "%s — %s\n\n", f.paint(ansiBold+ansiCyan, "newping"), f.paint(ansiBold, target))
}

// PrintPublicIPs prints the machine's public IPv4 and IPv6 addresses.
func (f *Formatter) PrintPublicIPs(res netinfo.PublicIPResult, wantV4, wantV6 bool) {
	fmt.Fprintln(f.w, f.paint(ansiBold, "My Public IP"))
	if wantV4 {
		fmt.Fprintf(f.w, "  IPv4 : %s\n", f.formatPublicIP(res.IPv4, res.IPv4Err))
	}
	if wantV6 {
		fmt.Fprintf(f.w, "  IPv6 : %s\n", f.formatPublicIP(res.IPv6, res.IPv6Err))
	}
	fmt.Fprintln(f.w)
}

func (f *Formatter) formatPublicIP(ip netip.Addr, err error) string {
	if ip.IsValid() {
		return f.paint(ansiGreen, ip.String())
	}
	if err != nil {
		return f.paint(ansiYellow, "Unavailable")
	}
	return f.paint(ansiDim, "Skipped")
}

// PrintSectionHeader prints `[IPv4] host -> ip` or `[IPv6] host -> ip`.
func (f *Formatter) PrintSectionHeader(family ping.Family, host string, ip netip.Addr) {
	tag := f.paint(ansiBold+ansiCyan, fmt.Sprintf("[%s]", family))
	fmt.Fprintf(f.w, "%s %s -> %s\n", tag, host, f.paint(ansiBold, ip.String()))
}

// PrintSectionUnavailable prints a section header with a reason when a family
// cannot be resolved or probed.
func (f *Formatter) PrintSectionUnavailable(family ping.Family, host, reason string) {
	tag := f.paint(ansiBold+ansiYellow, fmt.Sprintf("[%s]", family))
	fmt.Fprintf(f.w, "%s %s -> %s\n\n", tag, host, f.paint(ansiYellow, reason))
}

// PrintNotice prints a dimmed informational note (e.g. engine fallback).
func (f *Formatter) PrintNotice(msg string) {
	fmt.Fprintf(f.w, "  %s\n", f.paint(ansiDim, "note: "+msg))
}

// PrintResult prints a single ping reply, timeout, or error line.
// When withFamilyPrefix is true, lines are prefixed with `[IPv4]` or `[IPv6]`
// (used when interleaving both families in continuous mode).
func (f *Formatter) PrintResult(r ping.Result, withFamilyPrefix bool) {
	prefix := "  "
	if withFamilyPrefix {
		prefix = fmt.Sprintf("  %s ", f.paint(ansiCyan, fmt.Sprintf("[%s]", r.Family)))
	}

	engineTag := f.paint(ansiDim, fmt.Sprintf("(%s)", r.Engine))

	switch {
	case r.TimedOut:
		fmt.Fprintf(f.w, "%s%s seq=%d %s\n",
			prefix,
			f.paint(ansiYellow, fmt.Sprintf("Request timed out for %s:", r.Target)),
			r.Seq,
			engineTag,
		)
	case r.Err != nil:
		fmt.Fprintf(f.w, "%s%s seq=%d %v %s\n",
			prefix,
			f.paint(ansiRed, fmt.Sprintf("Error from %s:", r.Target)),
			r.Seq,
			r.Err,
			engineTag,
		)
	default:
		ttlPart := ""
		if r.TTL >= 0 {
			ttlPart = fmt.Sprintf(" ttl=%d", r.TTL)
		}
		fmt.Fprintf(f.w, "%s%s %s: seq=%d time=%s%s %s\n",
			prefix,
			f.paint(ansiGreen, "Reply from"),
			r.Target,
			r.Seq,
			formatMS(r.RTT),
			ttlPart,
			engineTag,
		)
	}
}

// PrintSummary prints the summary statistics block for one IP family.
func (f *Formatter) PrintSummary(family ping.Family, target netip.Addr, st ping.Stats) {
	fmt.Fprintf(f.w, "  --- %s %s summary ---\n", target, family)

	lossColor := ansiGreen
	if st.Received == 0 && st.Sent > 0 {
		lossColor = ansiRed
	} else if st.Lost > 0 {
		lossColor = ansiYellow
	}
	lossStr := f.paint(lossColor, fmt.Sprintf("%.1f%% loss", st.LossPct))
	fmt.Fprintf(f.w, "  Packets: sent=%d received=%d lost=%d (%s)\n", st.Sent, st.Received, st.Lost, lossStr)

	if st.Received > 0 {
		fmt.Fprintf(f.w, "  RTT    : min=%s avg=%s max=%s stddev=%s\n",
			formatMS(st.Min),
			formatMS(st.Avg),
			formatMS(st.Max),
			formatMS(st.StdDev),
		)
	}
	fmt.Fprintln(f.w)
}

func formatMS(d time.Duration) string {
	ms := float64(d) / float64(time.Millisecond)
	return fmt.Sprintf("%.1f ms", ms)
}
