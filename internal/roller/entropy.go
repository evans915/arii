package roller

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const quicknetChainHash = "52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971"

var DefaultBeaconURLs = []string{
	"https://drand.cloudflare.com/" + quicknetChainHash + "/public/latest",
	"https://api.drand.sh/" + quicknetChainHash + "/public/latest",
}

const (
	pollInterval = 5 * time.Second
	fetchTimeout = 4 * time.Second
	staleAfter   = 30 * time.Second
)

type beaconSnapshot struct {
	Bytes     [32]byte
	Round     uint64
	FetchedAt time.Time
	Source    string
}

type Entropy struct {
	beacon    atomic.Pointer[beaconSnapshot]
	lastError atomic.Value

	urls   []string
	client *http.Client
	osRand io.Reader
	now    func() time.Time

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func NewEntropy() *Entropy {
	e := &Entropy{
		urls:   DefaultBeaconURLs,
		client: &http.Client{Timeout: fetchTimeout},
		osRand: rand.Reader,
		now:    time.Now,
	}
	e.beacon.Store(&beaconSnapshot{})
	e.lastError.Store("")
	return e
}

func (e *Entropy) Start(parent context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	e.cancel = cancel
	e.done = make(chan struct{})
	go e.poll(ctx, e.done)
}

func (e *Entropy) Stop() {
	e.mu.Lock()
	cancel, done := e.cancel, e.done
	e.cancel, e.done = nil, nil
	e.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

func (e *Entropy) poll(ctx context.Context, done chan struct{}) {
	defer close(done)
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		e.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type drandResponse struct {
	Round      uint64 `json:"round"`
	Randomness string `json:"randomness"`
}

func (e *Entropy) refresh(ctx context.Context) {
	var errs []error
	for _, u := range e.urls {
		snap, err := e.fetch(ctx, u)
		if err == nil {
			cur := e.beacon.Load().Round
			// The same round again could mean the source is stuck, so try the next one.
			if snap.Round > cur {
				e.beacon.Store(&snap)
				e.lastError.Store("")
				return
			}
			err = fmt.Errorf("%s: nothing newer than round %d", u, cur)
		}
		if ctx.Err() != nil {
			return
		}
		errs = append(errs, err)
	}
	e.lastError.Store(errors.Join(errs...).Error())
}

func (e *Entropy) fetch(ctx context.Context, url string) (beaconSnapshot, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return beaconSnapshot{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return beaconSnapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return beaconSnapshot{}, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	var dr drandResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&dr); err != nil {
		return beaconSnapshot{}, fmt.Errorf("%s: %w", url, err)
	}
	raw, err := hex.DecodeString(dr.Randomness)
	if err != nil || len(raw) != 32 || dr.Round == 0 {
		return beaconSnapshot{}, fmt.Errorf("%s: malformed beacon", url)
	}
	snap := beaconSnapshot{Round: dr.Round, FetchedAt: e.now(), Source: url}
	copy(snap.Bytes[:], raw)
	return snap, nil
}

func (e *Entropy) current() beaconSnapshot {
	snap := *e.beacon.Load()
	if e.now().Sub(snap.FetchedAt) > staleAfter {
		return beaconSnapshot{}
	}
	return snap
}

type stream struct {
	osRand io.Reader
	beacon [32]byte
}

// SHA-256(OS bytes XOR beacon). With no beacon it's still OS randomness.
func (s *stream) Uint64() (uint64, error) {
	var osBytes [32]byte
	if _, err := io.ReadFull(s.osRand, osBytes[:]); err != nil {
		return 0, fmt.Errorf("os entropy: %w", err)
	}
	var mixed [32]byte
	for i := range mixed {
		mixed[i] = osBytes[i] ^ s.beacon[i]
	}
	sum := sha256.Sum256(mixed[:])
	return binary.BigEndian.Uint64(sum[:8]), nil
}

type Status struct {
	Online      bool   `json:"online"`
	DrandRound  uint64 `json:"drandRound"`
	Label       string `json:"label"`
	AgeSeconds  int    `json:"ageSeconds"`
	Source      string `json:"source"`
	LastError   string `json:"lastError"`
	ChainHash   string `json:"chainHash"`
	PollSeconds int    `json:"pollSeconds"`
}

func (e *Entropy) status() Status {
	st := Status{
		ChainHash:   quicknetChainHash,
		PollSeconds: int(pollInterval / time.Second),
		LastError:   e.lastError.Load().(string),
		DrandRound:  e.beacon.Load().Round,
	}
	snap := e.current()
	if snap.Round != 0 {
		st.Online = true
		st.Source = snap.Source
		st.AgeSeconds = int(e.now().Sub(snap.FetchedAt) / time.Second)
	}
	st.Label = EntropyLabel(snap.Round)
	return st
}

func EntropyLabel(round uint64) string {
	if round == 0 {
		return "OS CSPRNG (Offline)"
	}
	return fmt.Sprintf("OS CSPRNG ⊕ drand #%d", round)
}
