package ping

import (
	"math"
	"time"
)

// StatsTracker accumulates ping results and computes summary statistics.
type StatsTracker struct {
	sent     int
	received int
	min      time.Duration
	max      time.Duration
	sum      float64
	sumSq    float64
}

// Add records a single ping result.
func (s *StatsTracker) Add(r Result) {
	s.sent++
	if r.Err != nil || r.TimedOut {
		return
	}

	s.received++
	rtt := r.RTT
	if s.received == 1 || rtt < s.min {
		s.min = rtt
	}
	if s.received == 1 || rtt > s.max {
		s.max = rtt
	}

	ns := float64(rtt)
	s.sum += ns
	s.sumSq += ns * ns
}

// Summary returns computed ping statistics.
func (s *StatsTracker) Summary() Stats {
	lost := s.sent - s.received
	var lossPct float64
	if s.sent > 0 {
		lossPct = (float64(lost) / float64(s.sent)) * 100
	}

	st := Stats{
		Sent:     s.sent,
		Received: s.received,
		Lost:     lost,
		LossPct:  lossPct,
	}

	if s.received > 0 {
		mean := s.sum / float64(s.received)
		variance := (s.sumSq / float64(s.received)) - (mean * mean)
		if variance < 0 {
			variance = 0
		}
		st.Min = s.min
		st.Max = s.max
		st.Avg = time.Duration(math.Round(mean))
		st.StdDev = time.Duration(math.Round(math.Sqrt(variance)))
	}

	return st
}
