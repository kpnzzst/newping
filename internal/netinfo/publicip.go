package netinfo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const maxIPBodyBytes = 128

// DefaultIPv4Endpoints returns HTTPS endpoints tried in order for public IPv4 lookup.
var DefaultIPv4Endpoints = []string{
	"https://api.ipify.org",
	"https://ipv4.icanhazip.com",
	"https://ifconfig.me/ip",
}

// DefaultIPv6Endpoints returns HTTPS endpoints tried in order for public IPv6 lookup.
var DefaultIPv6Endpoints = []string{
	"https://api6.ipify.org",
	"https://ipv6.icanhazip.com",
	"https://ifconfig.me/ip",
}

// PublicIPResult holds the public IPv4 and IPv6 lookup results.
type PublicIPResult struct {
	IPv4    netip.Addr
	IPv4Err error
	IPv6    netip.Addr
	IPv6Err error
}

// FetchPublicIPs concurrently resolves the machine's public IPv4 and IPv6 addresses.
func FetchPublicIPs(ctx context.Context, timeout time.Duration, wantV4, wantV6 bool) PublicIPResult {
	var (
		res PublicIPResult
		wg  sync.WaitGroup
	)

	if wantV4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ip, err := fetchFromEndpoints(ctx, "tcp4", DefaultIPv4Endpoints, false, timeout)
			res.IPv4 = ip
			res.IPv4Err = err
		}()
	}

	if wantV6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ip, err := fetchFromEndpoints(ctx, "tcp6", DefaultIPv6Endpoints, true, timeout)
			res.IPv6 = ip
			res.IPv6Err = err
		}()
	}

	wg.Wait()
	return res
}

func fetchFromEndpoints(ctx context.Context, network string, endpoints []string, expectV6 bool, timeout time.Duration) (netip.Addr, error) {
	if len(endpoints) == 0 {
		return netip.Addr{}, errors.New("no public IP endpoints configured")
	}

	dialer := &net.Dialer{Timeout: timeout}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(dialCtx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(dialCtx, network, addr)
		},
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}

	overallCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var lastErr error
	for _, endpoint := range endpoints {
		if overallCtx.Err() != nil {
			if lastErr != nil {
				return netip.Addr{}, lastErr
			}
			return netip.Addr{}, overallCtx.Err()
		}

		ip, err := fetchSingleEndpoint(overallCtx, client, endpoint, expectV6)
		if err == nil {
			return ip, nil
		}
		lastErr = err
	}

	if lastErr == nil {
		lastErr = errors.New("unavailable")
	}
	return netip.Addr{}, lastErr
}

func fetchSingleEndpoint(ctx context.Context, client *http.Client, endpoint string, expectV6 bool) (netip.Addr, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return netip.Addr{}, err
	}
	req.Header.Set("User-Agent", "newping/0.1")

	resp, err := client.Do(req)
	if err != nil {
		return netip.Addr{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return netip.Addr{}, fmt.Errorf("%s returned HTTP %d", endpoint, resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIPBodyBytes))
	if err != nil {
		return netip.Addr{}, err
	}

	text := strings.TrimSpace(string(raw))
	addr, err := netip.ParseAddr(text)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("invalid IP %q from %s", text, endpoint)
	}
	addr = addr.Unmap()

	if expectV6 && !addr.Is6() {
		return netip.Addr{}, fmt.Errorf("expected IPv6 address from %s, got %s", endpoint, addr)
	}
	if !expectV6 && !addr.Is4() {
		return netip.Addr{}, fmt.Errorf("expected IPv4 address from %s, got %s", endpoint, addr)
	}

	return addr, nil
}
