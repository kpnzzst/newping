package netinfo

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync"
)

// TargetInfo contains normalized target metadata and resolved IPv4/IPv6 addresses.
type TargetInfo struct {
	Raw       string
	Host      string
	IsLiteral bool
	Literal   netip.Addr

	IPv4    netip.Addr
	IPv4All []netip.Addr
	IPv4Err error

	IPv6    netip.Addr
	IPv6All []netip.Addr
	IPv6Err error
}

// NormalizeTarget cleans user input (stripping accidental URL schemes, paths,
// and IPv6 brackets) and detects IP literals.
func NormalizeTarget(raw string) (host string, literal netip.Addr, isLiteral bool, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", netip.Addr{}, false, errors.New("target host cannot be empty")
	}

	if strings.Contains(s, "://") {
		u, parseErr := url.Parse(s)
		if parseErr != nil || u.Hostname() == "" {
			return "", netip.Addr{}, false, errors.New("invalid target URL or host")
		}
		s = u.Hostname()
	} else {
		// Strip trailing path/query if user passed e.g. www.google.com/foo
		if idx := strings.IndexAny(s, "/?#"); idx != -1 {
			s = s[:idx]
		}
		// Strip brackets around bare IPv6 literal, e.g. [::1]
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
		}
	}

	s = strings.TrimSpace(s)
	if s == "" {
		return "", netip.Addr{}, false, errors.New("target host cannot be empty")
	}

	if addr, parseErr := netip.ParseAddr(s); parseErr == nil {
		addr = addr.Unmap()
		return addr.String(), addr, true, nil
	}

	// If host:port was passed (not a bare IPv6 address), extract host.
	if strings.Count(s, ":") == 1 {
		if h, _, splitErr := net.SplitHostPort(s); splitErr == nil && h != "" {
			s = h
			if addr, parseErr := netip.ParseAddr(s); parseErr == nil {
				addr = addr.Unmap()
				return addr.String(), addr, true, nil
			}
		}
	}

	if strings.ContainsAny(s, " \t\r\n") {
		return "", netip.Addr{}, false, errors.New("target host cannot contain whitespace")
	}

	return s, netip.Addr{}, false, nil
}

// ResolveTarget normalizes raw and resolves IPv4/IPv6 addresses concurrently.
func ResolveTarget(ctx context.Context, raw string, wantV4, wantV6 bool) (TargetInfo, error) {
	host, literal, isLiteral, err := NormalizeTarget(raw)
	if err != nil {
		return TargetInfo{}, err
	}

	info := TargetInfo{
		Raw:       raw,
		Host:      host,
		IsLiteral: isLiteral,
		Literal:   literal,
	}

	if isLiteral {
		if literal.Is4() && wantV4 {
			info.IPv4 = literal
			info.IPv4All = []netip.Addr{literal}
		} else if literal.Is6() && wantV6 {
			info.IPv6 = literal
			info.IPv6All = []netip.Addr{literal}
		}
		return info, nil
	}

	resolver := net.DefaultResolver
	var wg sync.WaitGroup

	if wantV4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			addrs, lookupErr := resolver.LookupNetIP(ctx, "ip4", host)
			if lookupErr != nil {
				info.IPv4Err = lookupErr
				return
			}
			for _, a := range addrs {
				a = a.Unmap()
				if a.Is4() {
					info.IPv4All = append(info.IPv4All, a)
				}
			}
			if len(info.IPv4All) > 0 {
				info.IPv4 = info.IPv4All[0]
			} else {
				info.IPv4Err = errors.New("no IPv4 (A) record found")
			}
		}()
	}

	if wantV6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			addrs, lookupErr := resolver.LookupNetIP(ctx, "ip6", host)
			if lookupErr != nil {
				info.IPv6Err = lookupErr
				return
			}
			for _, a := range addrs {
				if a.Is6() && !a.Is4In6() {
					info.IPv6All = append(info.IPv6All, a)
				}
			}
			if len(info.IPv6All) > 0 {
				info.IPv6 = info.IPv6All[0]
			} else {
				info.IPv6Err = errors.New("no IPv6 (AAAA) record found")
			}
		}()
	}

	wg.Wait()
	return info, nil
}
