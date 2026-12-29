package cli

import (
	"bytes"
	"testing"
	"time"
)

func TestParseDefaults(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := Parse([]string{"www.google.com"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Target != "www.google.com" {
		t.Fatalf("Target = %q, want www.google.com", cfg.Target)
	}
	if cfg.Count != 4 {
		t.Fatalf("Count = %d, want 4", cfg.Count)
	}
	if cfg.Continuous {
		t.Fatalf("Continuous = true, want false")
	}
	if cfg.Interval != time.Second {
		t.Fatalf("Interval = %s, want 1s", cfg.Interval)
	}
	if cfg.Timeout != 2*time.Second {
		t.Fatalf("Timeout = %s, want 2s", cfg.Timeout)
	}
	if !cfg.IPv4 || !cfg.IPv6 {
		t.Fatalf("expected both IPv4 and IPv6 enabled")
	}
	if cfg.Engine != EngineAuto {
		t.Fatalf("Engine = %q, want auto", cfg.Engine)
	}
	if !cfg.ShowPublicIP {
		t.Fatalf("ShowPublicIP = false, want true")
	}
}

func TestParseFlagsAfterTarget(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := Parse([]string{"www.google.com", "-c", "6", "-4", "--engine", "system", "--no-public-ip", "--no-color"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Target != "www.google.com" || cfg.Count != 6 || !cfg.IPv4 || cfg.IPv6 || cfg.Engine != EngineSystem || cfg.ShowPublicIP || !cfg.NoColor {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestParseFlagsBeforeAndEquals(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := Parse([]string{"--count=2", "--interval=500ms", "--timeout=3s", "--engine=icmp", "-6", "example.com"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Target != "example.com" || cfg.Count != 2 || cfg.Interval != 500*time.Millisecond || cfg.Timeout != 3*time.Second || cfg.Engine != EngineICMP || cfg.IPv4 || !cfg.IPv6 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestParseContinuousOverridesCount(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := Parse([]string{"-t", "-c", "0", "1.1.1.1"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Continuous {
		t.Fatalf("expected Continuous=true")
	}
}

func TestParseVersionAndHelp(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := Parse([]string{"--version"}, &buf)
	if err != nil || !cfg.ShowVersion {
		t.Fatalf("expected ShowVersion=true, err=%v", err)
	}

	buf.Reset()
	cfg, err = Parse([]string{"-h"}, &buf)
	if err != nil || !cfg.ShowHelp {
		t.Fatalf("expected ShowHelp=true, err=%v", err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"-4", "-6", "www.google.com"},
		{"-c", "0", "www.google.com"},
		{"-i", "0s", "www.google.com"},
		{"-W", "-1s", "www.google.com"},
		{"--engine", "magic", "www.google.com"},
		{"host1", "host2"},
	}

	for _, args := range cases {
		var buf bytes.Buffer
		if _, err := Parse(args, &buf); err == nil {
			t.Errorf("Parse(%v) succeeded, expected error", args)
		}
	}
}
