package ping

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestStatsTrackerEmpty(t *testing.T) {
	var tr StatsTracker
	st := tr.Summary()
	if st.Sent != 0 || st.Received != 0 || st.Lost != 0 || st.LossPct != 0 {
		t.Fatalf("unexpected empty stats: %+v", st)
	}
}

func TestStatsTrackerMultipleWithLoss(t *testing.T) {
	var tr StatsTracker
	tr.Add(Result{RTT: 10 * time.Millisecond})
	tr.Add(Result{RTT: 20 * time.Millisecond})
	tr.Add(Result{TimedOut: true})
	tr.Add(Result{RTT: 30 * time.Millisecond})
	tr.Add(Result{Err: errors.New("unreachable")})

	st := tr.Summary()
	if st.Sent != 5 || st.Received != 3 || st.Lost != 2 {
		t.Fatalf("counts = (%d,%d,%d), want (5,3,2)", st.Sent, st.Received, st.Lost)
	}
	if math.Abs(st.LossPct-40.0) > 0.01 {
		t.Fatalf("LossPct = %.2f, want 40.0", st.LossPct)
	}
	if st.Min != 10*time.Millisecond || st.Max != 30*time.Millisecond || st.Avg != 20*time.Millisecond {
		t.Fatalf("RTT min/avg/max = %v/%v/%v, want 10ms/20ms/30ms", st.Min, st.Avg, st.Max)
	}
	// Population stddev of [10, 20, 30] is sqrt(200/3) ≈ 8.165ms
	wantStd := time.Duration(math.Round(math.Sqrt(200.0/3.0) * float64(time.Millisecond)))
	if diff := st.StdDev - wantStd; diff < -time.Microsecond || diff > time.Microsecond {
		t.Fatalf("StdDev = %v, want ~%v", st.StdDev, wantStd)
	}
}

func TestStatsTrackerSingleReply(t *testing.T) {
	var tr StatsTracker
	tr.Add(Result{RTT: 15 * time.Millisecond})
	st := tr.Summary()
	if st.Min != 15*time.Millisecond || st.Avg != 15*time.Millisecond || st.Max != 15*time.Millisecond || st.StdDev != 0 {
		t.Fatalf("unexpected single stats: %+v", st)
	}
}
