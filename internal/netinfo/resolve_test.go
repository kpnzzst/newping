package netinfo

import (
	"context"
	"testing"
)

func TestNormalizeTarget(t *testing.T) {
	tests := []struct {
		in        string
		wantHost  string
		isLiteral bool
		wantV4    bool
		wantErr   bool
	}{
		{in: "www.google.com", wantHost: "www.google.com"},
		{in: "https://www.google.com/search?q=test", wantHost: "www.google.com"},
		{in: "http://example.com:8080/path", wantHost: "example.com"},
		{in: "example.com:443", wantHost: "example.com"},
		{in: "www.google.com/path", wantHost: "www.google.com"},
		{in: "8.8.8.8", wantHost: "8.8.8.8", isLiteral: true, wantV4: true},
		{in: "2001:4860:4860::8888", wantHost: "2001:4860:4860::8888", isLiteral: true},
		{in: "[::1]", wantHost: "::1", isLiteral: true},
		{in: "https://[2001:db8::1]:443/x", wantHost: "2001:db8::1", isLiteral: true},
		{in: "", wantErr: true},
		{in: "   ", wantErr: true},
		{in: "bad host name", wantErr: true},
	}

	for _, tc := range tests {
		host, lit, isLit, err := NormalizeTarget(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeTarget(%q) succeeded, expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeTarget(%q) error: %v", tc.in, err)
			continue
		}
		if host != tc.wantHost || isLit != tc.isLiteral {
			t.Errorf("NormalizeTarget(%q) = (%q, %v), want (%q, %v)", tc.in, host, isLit, tc.wantHost, tc.isLiteral)
		}
		if tc.isLiteral && tc.wantV4 && !lit.Is4() {
			t.Errorf("NormalizeTarget(%q) expected IPv4 literal, got %s", tc.in, lit)
		}
	}
}

func TestResolveTargetLiterals(t *testing.T) {
	info, err := ResolveTarget(context.Background(), "127.0.0.1", true, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.IPv4.IsValid() || info.IPv4.String() != "127.0.0.1" {
		t.Fatalf("expected IPv4 127.0.0.1, got %v", info.IPv4)
	}
	if info.IPv6.IsValid() {
		t.Fatalf("expected invalid IPv6 for IPv4 literal, got %v", info.IPv6)
	}

	info6, err := ResolveTarget(context.Background(), "::1", true, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info6.IPv6.IsValid() || info6.IPv6.String() != "::1" {
		t.Fatalf("expected IPv6 ::1, got %v", info6.IPv6)
	}
	if info6.IPv4.IsValid() {
		t.Fatalf("expected invalid IPv4 for IPv6 literal, got %v", info6.IPv4)
	}
}
