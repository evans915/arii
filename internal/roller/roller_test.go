package roller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type seqStream struct {
	vals []uint64
	i    int
}

func (s *seqStream) Uint64() (uint64, error) {
	v := s.vals[s.i]
	s.i++
	return v, nil
}

func TestRollDieRejectsBiasedSliver(t *testing.T) {
	s := &seqStream{vals: []uint64{0, math.MaxUint64}}
	v, err := rollDie(s, 3)
	if err != nil {
		t.Fatal(err)
	}
	if s.i != 2 {
		t.Fatalf("expected one rejection, consumed %d values", s.i)
	}
	if v != 3 {
		t.Fatalf("got %d want 3", v)
	}
}

func TestRollDieRangeAndUniformity(t *testing.T) {
	h := NewHybridRoller(NewEntropy())
	for _, sides := range []uint64{2, 4, 6, 8, 10, 12, 20, 100} {
		const n = 60000
		counts := make([]int, sides+1)
		for i := 0; i < n; i++ {
			v, err := h.RollDie(sides)
			if err != nil {
				t.Fatal(err)
			}
			if v < 1 || v > sides {
				t.Fatalf("d%d produced %d", sides, v)
			}
			counts[v]++
		}
		exp := float64(n) / float64(sides)
		chi := 0.0
		for f := uint64(1); f <= sides; f++ {
			d := float64(counts[f]) - exp
			chi += d * d / exp
		}
		df := float64(sides - 1)
		if limit := df + 7*math.Sqrt(2*df) + 10; chi > limit {
			t.Errorf("d%d chi^2=%.1f exceeds %.1f", sides, chi, limit)
		}
	}
}

func TestStreamMixing(t *testing.T) {
	osBytes := bytes.Repeat([]byte{0xAB}, 32)
	var beacon [32]byte
	for i := range beacon {
		beacon[i] = byte(i)
	}
	s := &stream{osRand: bytes.NewReader(osBytes), beacon: beacon}
	got, err := s.Uint64()
	if err != nil {
		t.Fatal(err)
	}
	var mixed [32]byte
	for i := range mixed {
		mixed[i] = 0xAB ^ byte(i)
	}
	sum := sha256.Sum256(mixed[:])
	if want := binary.BigEndian.Uint64(sum[:8]); got != want {
		t.Fatalf("got %x want %x", got, want)
	}
}

func TestExecuteRollKeep(t *testing.T) {
	h := NewHybridRoller(NewEntropy())
	for i := 0; i < 2000; i++ {
		resp, err := h.ExecuteRoll(RollRequest{
			Dice: []DieGroup{{Count: 4, Sides: 6}}, KeepMode: "highest", KeepCount: 3, Modifier: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		dropped, sum, minKept := 0, 2, uint64(99)
		var droppedVal uint64
		for _, d := range resp.Dice {
			if d.Dropped {
				dropped++
				droppedVal = d.Value
			} else {
				sum += int(d.Value)
				minKept = min(minKept, d.Value)
			}
		}
		if dropped != 1 || sum != resp.Total || droppedVal > minKept {
			t.Fatalf("bad keep result: %+v", resp)
		}
		if resp.EntropyStatus != "OS CSPRNG (Offline)" || resp.DrandRound != 0 {
			t.Fatalf("expected offline status, got %q", resp.EntropyStatus)
		}
	}

	resp, err := h.ExecuteRoll(RollRequest{Dice: []DieGroup{{Count: 2, Sides: 20}}, KeepMode: "lowest", KeepCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	a, b := resp.Dice[0], resp.Dice[1]
	if a.Dropped == b.Dropped {
		t.Fatalf("exactly one die should drop: %+v", resp.Dice)
	}
	kept := a
	if a.Dropped {
		kept = b
	}
	if resp.Total != int(kept.Value) || kept.Value > max(a.Value, b.Value) || kept.Value != min(a.Value, b.Value) {
		t.Fatalf("disadvantage wrong: %+v", resp)
	}
}

func TestExecuteRollValidation(t *testing.T) {
	h := NewHybridRoller(NewEntropy())
	bad := []RollRequest{
		{},
		{KeepMode: KeepAll},
		{Dice: []DieGroup{{Count: 1, Sides: 1}}, KeepMode: KeepAll},
		{Dice: []DieGroup{{Count: 1, Sides: 6}}},
		{Dice: []DieGroup{{Count: 2, Sides: 6}}, KeepMode: "HIGHEST", KeepCount: 1},
		{Dice: []DieGroup{{Count: 1, Sides: 6}, {Count: 0, Sides: 6}}, KeepMode: KeepAll},
		{Dice: []DieGroup{{Count: 1, Sides: 6}, {Count: math.MaxInt, Sides: 6}}, KeepMode: KeepAll},
		{Dice: []DieGroup{{Count: 1, Sides: 6}}, KeepMode: "highest", KeepCount: 2},
		{Dice: []DieGroup{{Count: 1, Sides: 6}}, KeepMode: "middle", KeepCount: 1},
		{Dice: []DieGroup{{Count: MaxDicePerRoll + 1, Sides: 6}}, KeepMode: KeepAll},
		{Dice: []DieGroup{{Count: -1, Sides: 6}, {Count: 2, Sides: 6}}, KeepMode: KeepAll},
	}
	for i, r := range bad {
		if _, err := h.ExecuteRoll(r); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestBeaconPollingAndFallback(t *testing.T) {
	var hits atomic.Int32
	randomness := hex.EncodeToString(bytes.Repeat([]byte{7}, 32))
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprintf(w, `{"round":12345,"randomness":%q,"signature":"00"}`, randomness)
	}))
	defer good.Close()
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer broken.Close()

	e := NewEntropy()
	e.urls = []string{broken.URL, good.URL}
	h := NewHybridRoller(e)

	e.Start(context.Background())
	deadline := time.Now().Add(3 * time.Second)
	for e.beacon.Load().Round == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	e.Stop()
	e.Stop()

	resp, err := h.ExecuteRoll(RollRequest{Dice: []DieGroup{{Count: 1, Sides: 20}}, KeepMode: KeepAll})
	if err != nil {
		t.Fatal(err)
	}
	if resp.DrandRound != 12345 || resp.EntropyStatus != "OS CSPRNG ⊕ drand #12345" {
		t.Fatalf("beacon not used: %+v", resp)
	}
	if st := h.GetEntropyStatus(); !st.Online || st.Source != good.URL {
		t.Fatalf("status: %+v", st)
	}

	e.now = func() time.Time { return time.Now().Add(time.Minute) }
	resp, _ = h.ExecuteRoll(RollRequest{Dice: []DieGroup{{Count: 1, Sides: 20}}, KeepMode: KeepAll})
	if resp.DrandRound != 0 || resp.EntropyStatus != "OS CSPRNG (Offline)" {
		t.Fatalf("stale beacon should be ignored: %+v", resp)
	}
}

func TestStuckBeaconSource(t *testing.T) {
	serve := func(round *atomic.Int64) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"round":%d,"randomness":%q}`, round.Load(), hex.EncodeToString(make([]byte, 32)))
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	var stuck, backup atomic.Int64
	stuck.Store(100)
	backup.Store(101)
	now := time.Now()
	e := NewEntropy()
	e.now = func() time.Time { return now }
	e.urls = []string{serve(&stuck), serve(&backup)}
	poll := func() {
		now = now.Add(pollInterval)
		e.refresh(context.Background())
	}

	for i := 0; i < 20; i++ {
		poll()
		backup.Add(1)
	}
	if st := e.status(); !st.Online || st.DrandRound != uint64(backup.Load()-1) || st.Source != e.urls[1] || st.LastError != "" {
		t.Fatalf("backup source not used: %+v", st)
	}

	poll()
	for waited := time.Duration(0); waited <= staleAfter; waited += pollInterval {
		poll()
	}
	if st := e.status(); st.Online || st.Label != EntropyLabel(0) || st.LastError == "" {
		t.Fatalf("stuck sources still look live: %+v", st)
	}
}
