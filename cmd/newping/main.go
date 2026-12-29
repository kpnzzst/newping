package main

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/kpnzzst/newping/internal/cli"
	"github.com/kpnzzst/newping/internal/netinfo"
	"github.com/kpnzzst/newping/internal/output"
	"github.com/kpnzzst/newping/internal/ping"
)

var version = "0.1.0"

const publicIPTimeout = 3500 * time.Millisecond

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	cfg, err := cli.Parse(args, os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "newping: %v\n\n", err)
		cli.PrintUsage(os.Stderr)
		return 2
	}
	if cfg.ShowHelp {
		cli.PrintUsage(os.Stdout)
		return 0
	}
	if cfg.ShowVersion {
		fmt.Printf("newping %s\n", version)
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	formatter := output.NewFormatter(os.Stdout, output.ShouldUseColor(os.Stdout, cfg.NoColor))

	var (
		pubRes  netinfo.PublicIPResult
		tgtInfo netinfo.TargetInfo
		tgtErr  error
		wg      sync.WaitGroup
	)

	if cfg.ShowPublicIP {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pubRes = netinfo.FetchPublicIPs(ctx, publicIPTimeout, cfg.IPv4, cfg.IPv6)
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		tgtInfo, tgtErr = netinfo.ResolveTarget(ctx, cfg.Target, cfg.IPv4, cfg.IPv6)
	}()

	wg.Wait()

	if tgtErr != nil {
		fmt.Fprintf(os.Stderr, "newping: %v\n", tgtErr)
		return 2
	}

	formatter.PrintBanner(tgtInfo.Host)
	if cfg.ShowPublicIP {
		formatter.PrintPublicIPs(pubRes, cfg.IPv4, cfg.IPv6)
	}

	type familyPlan struct {
		family ping.Family
		addr   netip.Addr
		pinger ping.Pinger
		notice string
		reason string
	}

	buildPlan := func(fam ping.Family) familyPlan {
		plan := familyPlan{family: fam}
		if fam == ping.FamilyIPv4 {
			if tgtInfo.IsLiteral && tgtInfo.Literal.Is6() {
				plan.reason = "N/A (target is an IPv6 literal)"
				return plan
			}
			if !tgtInfo.IPv4.IsValid() {
				if tgtInfo.IPv4Err != nil {
					plan.reason = fmt.Sprintf("No IPv4 address (%v)", tgtInfo.IPv4Err)
				} else {
					plan.reason = "No IPv4 (A) record found"
				}
				return plan
			}
			plan.addr = tgtInfo.IPv4
		} else {
			if tgtInfo.IsLiteral && tgtInfo.Literal.Is4() {
				plan.reason = "N/A (target is an IPv4 literal)"
				return plan
			}
			if !tgtInfo.IPv6.IsValid() {
				if tgtInfo.IPv6Err != nil {
					plan.reason = fmt.Sprintf("No IPv6 address (%v)", tgtInfo.IPv6Err)
				} else {
					plan.reason = "No IPv6 (AAAA) record found"
				}
				return plan
			}
			plan.addr = tgtInfo.IPv6
		}

		p, notice, err := ping.SelectEngine(ping.EngineMode(cfg.Engine), fam)
		if err != nil {
			plan.reason = fmt.Sprintf("Engine error: %v", err)
			return plan
		}
		plan.pinger = p
		plan.notice = notice
		return plan
	}

	var plans []familyPlan
	if cfg.IPv4 {
		plans = append(plans, buildPlan(ping.FamilyIPv4))
	}
	if cfg.IPv6 {
		plans = append(plans, buildPlan(ping.FamilyIPv6))
	}

	defer func() {
		for _, pl := range plans {
			if pl.pinger != nil {
				_ = pl.pinger.Close()
			}
		}
	}()

	var active []familyPlan
	for _, pl := range plans {
		if pl.pinger != nil {
			active = append(active, pl)
		}
	}

	totalReceived := 0

	// Continuous mode with both families active interleaves live replies so
	// IPv6 is not starved behind an infinite IPv4 loop, then prints stacked summaries.
	if cfg.Continuous && len(active) > 1 {
		for _, pl := range plans {
			if pl.pinger == nil {
				formatter.PrintSectionUnavailable(pl.family, tgtInfo.Host, pl.reason)
				continue
			}
			formatter.PrintSectionHeader(pl.family, tgtInfo.Host, pl.addr)
			if pl.notice != "" {
				formatter.PrintNotice(pl.notice)
			}
		}
		fmt.Println()

		resultsCh := make(chan ping.Result, 16)
		statsMap := make(map[ping.Family]ping.Stats, len(active))
		var (
			statsMu sync.Mutex
			pingWG  sync.WaitGroup
		)

		for _, pl := range active {
			pl := pl
			pingWG.Add(1)
			go func() {
				defer pingWG.Done()
				opts := ping.Options{
					Family:     pl.family,
					Continuous: true,
					Interval:   cfg.Interval,
					Timeout:    cfg.Timeout,
				}
				st := ping.RunSequence(ctx, pl.pinger, pl.addr, opts, func(r ping.Result) {
					resultsCh <- r
				})
				statsMu.Lock()
				statsMap[pl.family] = st
				statsMu.Unlock()
			}()
		}

		go func() {
			pingWG.Wait()
			close(resultsCh)
		}()

		for r := range resultsCh {
			formatter.PrintResult(r, true)
		}
		fmt.Println()

		for _, pl := range active {
			st := statsMap[pl.family]
			totalReceived += st.Received
			formatter.PrintSummary(pl.family, pl.addr, st)
		}
	} else {
		for _, pl := range plans {
			if pl.pinger == nil {
				formatter.PrintSectionUnavailable(pl.family, tgtInfo.Host, pl.reason)
				continue
			}
			formatter.PrintSectionHeader(pl.family, tgtInfo.Host, pl.addr)
			if pl.notice != "" {
				formatter.PrintNotice(pl.notice)
			}

			opts := ping.Options{
				Family:     pl.family,
				Count:      cfg.Count,
				Continuous: cfg.Continuous,
				Interval:   cfg.Interval,
				Timeout:    cfg.Timeout,
			}
			st := ping.RunSequence(ctx, pl.pinger, pl.addr, opts, func(r ping.Result) {
				formatter.PrintResult(r, false)
			})
			totalReceived += st.Received
			formatter.PrintSummary(pl.family, pl.addr, st)

			if ctx.Err() != nil {
				break
			}
		}
	}

	if totalReceived == 0 {
		return 1
	}
	return 0
}
