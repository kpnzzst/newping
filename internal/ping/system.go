package ping

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// SystemPinger executes the operating system's native `ping` binary as a fallback
// when unprivileged/raw ICMP sockets are unavailable.
type SystemPinger struct {
	family Family
	goos   string
}

// NewSystemPinger creates a SystemPinger for the specified IP family.
func NewSystemPinger(family Family) *SystemPinger {
	return &SystemPinger{
		family: family,
		goos:   runtime.GOOS,
	}
}

func (p *SystemPinger) Name() string {
	return "system"
}

func (p *SystemPinger) Close() error {
	return nil
}

func (p *SystemPinger) PingOnce(ctx context.Context, target netip.Addr, seq int, timeout time.Duration) Result {
	res := Result{
		Family: p.family,
		Target: target,
		Seq:    seq,
		TTL:    -1,
		Engine: p.Name(),
	}

	cmdCtx, cancel := context.WithTimeout(ctx, timeout+2*time.Second)
	defer cancel()

	binary, args := buildSystemPingCommand(p.goos, p.family, target, timeout)
	out, runErr := runSystemPing(cmdCtx, binary, args)

	// Older Linux distributions provide ping6 instead of `ping -6`.
	if p.goos != "windows" && p.family == FamilyIPv6 && runErr != nil && shouldRetryPing6(out, runErr) {
		altArgs := []string{"-n", "-c", "1", "-W", strconv.Itoa(ceilSeconds(timeout)), target.String()}
		if altOut, altErr := runSystemPing(cmdCtx, "ping6", altArgs); altErr == nil || len(altOut) > 0 {
			out = altOut
			runErr = altErr
		}
	}

	if ctx.Err() != nil {
		res.Err = ctx.Err()
		return res
	}

	rtt, ttl, ok, isTimeout, parseErrMsg := parseSystemOutput(out)
	if ok {
		res.RTT = rtt
		res.TTL = ttl
		return res
	}

	if isTimeout || cmdCtx.Err() == context.DeadlineExceeded {
		res.TimedOut = true
		return res
	}

	if runErr != nil {
		if parseErrMsg != "" {
			res.Err = errors.New(parseErrMsg)
			return res
		}
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 {
			res.TimedOut = true
			return res
		}
		res.Err = fmt.Errorf("system ping failed: %w", runErr)
		return res
	}

	if parseErrMsg != "" {
		res.Err = errors.New(parseErrMsg)
		return res
	}
	res.TimedOut = true
	return res
}

func runSystemPing(ctx context.Context, binary string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	err := cmd.Run()
	return buf.String(), err
}

func buildSystemPingCommand(goos string, family Family, target netip.Addr, timeout time.Duration) (string, []string) {
	if goos == "windows" {
		flagFam := "-4"
		if family == FamilyIPv6 {
			flagFam = "-6"
		}
		ms := int(math.Ceil(float64(timeout) / float64(time.Millisecond)))
		if ms < 1 {
			ms = 1
		}
		return "ping", []string{flagFam, "-n", "1", "-w", strconv.Itoa(ms), target.String()}
	}

	flagFam := "-4"
	if family == FamilyIPv6 {
		flagFam = "-6"
	}
	return "ping", []string{flagFam, "-n", "-c", "1", "-W", strconv.Itoa(ceilSeconds(timeout)), target.String()}
}

func ceilSeconds(d time.Duration) int {
	sec := int(math.Ceil(d.Seconds()))
	if sec < 1 {
		return 1
	}
	return sec
}

func shouldRetryPing6(out string, err error) bool {
	if errors.Is(err, exec.ErrNotFound) {
		return false
	}
	lower := strings.ToLower(out)
	return strings.Contains(lower, "invalid option") || strings.Contains(lower, "usage: ping")
}

var (
	reRTTNamed = regexp.MustCompile(`(?i)\b(?:time|zeit|temps|tiempo|tempo|tijd|tid|czas|시간|時間)\s*([=<])\s*(\d+(?:[.,]\d+)?)\s*ms\b`)
	reRTTAny   = regexp.MustCompile(`([=<])\s*(\d+(?:[.,]\d+)?)\s*ms\b`)
	reTTL      = regexp.MustCompile(`(?i)\b(?:ttl|hlim)\s*=\s*(\d+)\b`)
)

// parseSystemOutput parses stdout/stderr of a single-packet Linux or Windows ping run.
func parseSystemOutput(out string) (rtt time.Duration, ttl int, ok bool, timedOut bool, errMsg string) {
	ttl = -1
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)

		// Skip summary/statistics lines so we never confuse min/avg/max with a reply.
		if strings.HasPrefix(lower, "rtt ") ||
			strings.HasPrefix(lower, "round-trip ") ||
			strings.Contains(lower, "minimum =") ||
			strings.Contains(lower, "average =") ||
			strings.Contains(lower, "maximum =") {
			continue
		}

		if m := reRTTNamed.FindStringSubmatch(line); m != nil {
			rtt = parseMatchedRTT(m[1], m[2])
			if tm := reTTL.FindStringSubmatch(line); tm != nil {
				if v, err := strconv.Atoi(tm[1]); err == nil {
					ttl = v
				}
			}
			return rtt, ttl, true, false, ""
		}

		// Locale-resilient fallback for reply lines containing `=<num>ms` or `<<num>ms`.
		if strings.Contains(lower, "ttl=") || strings.Contains(lower, "hlim=") || strings.Contains(lower, "bytes") || strings.Contains(line, ":") {
			if m := reRTTAny.FindStringSubmatch(line); m != nil {
				rtt = parseMatchedRTT(m[1], m[2])
				if tm := reTTL.FindStringSubmatch(line); tm != nil {
					if v, err := strconv.Atoi(tm[1]); err == nil {
						ttl = v
					}
				}
				return rtt, ttl, true, false, ""
			}
		}

		if strings.Contains(lower, "timed out") ||
			strings.Contains(lower, "100% packet loss") ||
			strings.Contains(lower, "100% loss") ||
			strings.Contains(lower, "0 received") {
			timedOut = true
		}

		if errMsg == "" {
			if strings.Contains(lower, "network is unreachable") ||
				strings.Contains(lower, "destination host unreachable") ||
				strings.Contains(lower, "destination net unreachable") ||
				strings.Contains(lower, "transmit failed") ||
				strings.Contains(lower, "general failure") ||
				strings.Contains(lower, "address family not supported") ||
				strings.Contains(lower, "cannot assign requested address") {
				errMsg = line
			}
		}
	}

	return 0, -1, false, timedOut && errMsg == "", errMsg
}

func parseMatchedRTT(op, numStr string) time.Duration {
	normalized := strings.ReplaceAll(numStr, ",", ".")
	ms, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return 0
	}
	if op == "<" && ms == 1 {
		return 500 * time.Microsecond
	}
	return time.Duration(math.Round(ms * float64(time.Millisecond)))
}
