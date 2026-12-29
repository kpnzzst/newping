package netinfo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchFromEndpointsPrimaryAndFallback(t *testing.T) {
	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer failServer.Close()

	invalidServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not-an-ip\n"))
	}))
	defer invalidServer.Close()

	wrongFamilyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("2001:db8::1\n"))
	}))
	defer wrongFamilyServer.Close()

	goodServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("203.0.113.42\n"))
	}))
	defer goodServer.Close()

	endpoints := []string{
		failServer.URL,
		invalidServer.URL,
		wrongFamilyServer.URL,
		goodServer.URL,
	}

	ip, err := fetchFromEndpoints(context.Background(), "tcp4", endpoints, false, 2*time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ip.String() != "203.0.113.42" {
		t.Fatalf("got %s, want 203.0.113.42", ip)
	}
}

func TestFetchFromEndpointsIPv6Mismatch(t *testing.T) {
	v4Only := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("203.0.113.42"))
	}))
	defer v4Only.Close()

	_, err := fetchFromEndpoints(context.Background(), "tcp4", []string{v4Only.URL}, true, time.Second)
	if err == nil {
		t.Fatalf("expected error when IPv4 returned for IPv6 request")
	}
}

func TestFetchFromEndpointsTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(500 * time.Millisecond):
			_, _ = w.Write([]byte("203.0.113.1"))
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()

	_, err := fetchFromEndpoints(context.Background(), "tcp4", []string{slow.URL}, false, 50*time.Millisecond)
	if err == nil {
		t.Fatalf("expected timeout error")
	}
}

func TestFetchSingleEndpointUnmapsV4MappedV6(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("::ffff:203.0.113.9\n"))
	}))
	defer srv.Close()

	ip, err := fetchSingleEndpoint(context.Background(), srv.Client(), srv.URL, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ip.Is4() || ip.String() != "203.0.113.9" {
		t.Fatalf("got %s (is4=%v), want 203.0.113.9", ip, ip.Is4())
	}
}
