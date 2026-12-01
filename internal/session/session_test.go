package session

import (
	"net"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"arii/internal/roller"
)

type recorder struct {
	mu     sync.Mutex
	states []State
	rolls  []RollEvent
	errs   []string

	asks     []RollAsk
	blinds   []BlindRequest
	revealed []string
	missed   []RollEvent
	links    []string
}

func (r *recorder) emit(ev string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch ev {
	case EventState:
		r.states = append(r.states, data.(State))
	case EventRoll:
		r.rolls = append(r.rolls, data.(RollEvent))
	case EventError:
		r.errs = append(r.errs, data.(string))
	case EventAsk:
		r.asks = append(r.asks, data.(RollAsk))
	case EventBlind:
		r.blinds = append(r.blinds, data.(BlindRequest))
	case EventRevealed:
		r.revealed = append(r.revealed, data.(string))
	case EventHistory:
		r.missed = append(r.missed, data.([]RollEvent)...)
	case EventLink:
		r.links = append(r.links, data.(string))
	}
}

func (r *recorder) waitRolls(t *testing.T, n int) []RollEvent {
	t.Helper()
	return waitFor(t, func() ([]RollEvent, bool) {
		r.mu.Lock()
		defer r.mu.Unlock()
		return append([]RollEvent(nil), r.rolls...), len(r.rolls) >= n
	})
}

func (r *recorder) lastState() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.states) == 0 {
		return State{}
	}
	return r.states[len(r.states)-1]
}

func waitFor[T any](t *testing.T, f func() (T, bool)) T {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		v, ok := f()
		if ok {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting; last value: %+v", v)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func dialDirect(t *testing.T, tg Target) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp4", tg.Addr.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func hostLoopback(t *testing.T, name string) (*Manager, *recorder, State) {
	t.Helper()
	rec := &recorder{}
	m := NewManager(rec.emit, RelaySettings{})
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	st, err := m.startHost(ln, name, netip.MustParseAddr("127.0.0.1"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Leave)
	return m, rec, st
}

func joinAs(t *testing.T, code, name string) (*Manager, *recorder, JoinResult) {
	t.Helper()
	return joinWith(t, RelaySettings{}, code, name)
}

func roll(t *testing.T, req roller.RollRequest) roller.RollResponse {
	t.Helper()
	resp, err := roller.NewHybridRoller(roller.NewEntropy()).ExecuteRoll(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

var d20 = roller.RollRequest{Dice: []roller.DieGroup{{Count: 1, Sides: 20}}, KeepMode: "all"}

func TestCodeRoundTrip(t *testing.T) {
	ip := netip.MustParseAddr("192.168.1.42")
	secret := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	code := EncodeCode(ip, 41234, secret)
	if len(code) != 24+5 || strings.Count(code, "-") != 5 {
		t.Fatalf("unexpected code shape %q", code)
	}
	sloppy := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	sloppy = strings.ReplaceAll(strings.ReplaceAll(sloppy, "0", "o"), "1", "i")
	tg, err := ParseCode(sloppy)
	if err != nil {
		t.Fatal(err)
	}
	if tg.Relay || tg.Addr.Addr() != ip || tg.Addr.Port() != 41234 || string(tg.Secret) != string(secret) {
		t.Fatalf("round trip mismatch: %+v", tg)
	}
}

func TestCodeRejectsTypos(t *testing.T) {
	code := EncodeCode(netip.MustParseAddr("10.0.0.5"), 41234, []byte("abcdefgh"))
	b := []byte(code)
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	for _, bad := range []string{string(b), code[:len(code)-1], code + "X", "hello", ""} {
		if _, err := ParseCode(bad); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
}

func TestHostAndGuestShareRolls(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Gloria the GM")
	alice, aliceRec, res := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Alice")

	want := []string{"Gloria the GM", "Alice", "Alice (2)"}
	waitFor(t, func() ([]Member, bool) {
		ms := aliceRec.lastState().Members
		if len(ms) != 3 {
			return ms, false
		}
		for i, m := range ms {
			if m.Name != want[i] {
				return ms, false
			}
		}
		return ms, true
	})
	if res.State.Role != RoleGuest || !res.State.Members[0].Host {
		t.Fatalf("bad join state: %+v", res.State)
	}
	if bob.State().Name != "Alice (2)" {
		t.Fatalf("guest should learn its de-duplicated name, got %q", bob.State().Name)
	}
	if n := len(host.State().Members); n != 3 {
		t.Fatalf("host sees %d members", n)
	}

	if err := host.ShareRoll(SharedRoll{Label: "Initiative", Request: d20, Response: roll(t, d20)}, AudienceEveryone, ""); err != nil {
		t.Fatal(err)
	}
	a := aliceRec.waitRolls(t, 1)
	bobRec.waitRolls(t, 1)
	if a[0].Player != "Gloria the GM" || a[0].Label != "Initiative" {
		t.Fatalf("bad host roll event: %+v", a[0])
	}

	stats := roller.RollRequest{Dice: []roller.DieGroup{{Count: 4, Sides: 6}}, KeepMode: "highest", KeepCount: 3}
	if err := alice.ShareRoll(SharedRoll{Label: "", Request: stats, Response: roll(t, stats)}, AudienceEveryone, ""); err != nil {
		t.Fatal(err)
	}
	h := hostRec.waitRolls(t, 1)
	b := bobRec.waitRolls(t, 2)
	if h[0].Player != "Alice" || b[1].Player != "Alice" || b[1].PlayerID != alice.State().SelfID {
		t.Fatalf("roll not attributed to Alice: host=%+v bob=%+v", h[0], b[1])
	}
	time.Sleep(100 * time.Millisecond)
	if n := len(aliceRec.waitRolls(t, 1)); n != 1 {
		t.Fatalf("alice got %d rolls, expected only the host's", n)
	}

	_, _, late := joinAs(t, st.Code, "Late")
	if len(late.History) != 2 {
		t.Fatalf("late joiner got %d history rolls, want 2", len(late.History))
	}
}

func TestHostRejectsDoctoredRoll(t *testing.T) {
	_, hostRec, st := hostLoopback(t, "Host")
	guest, guestRec, _ := joinAs(t, st.Code, "Cheater")

	resp := roll(t, d20)
	resp.Dice[0].Value = 20
	resp.Total = 25

	if err := guest.ShareRoll(SharedRoll{Label: "", Request: d20, Response: resp}, AudienceEveryone, ""); err == nil {
		t.Fatal("expected local rejection")
	}
	guest.mu.Lock()
	guest.up.send(newEnvelope("roll", SharedRoll{Request: d20, Response: resp}))
	guest.mu.Unlock()
	waitFor(t, func() ([]string, bool) {
		guestRec.mu.Lock()
		defer guestRec.mu.Unlock()
		return guestRec.errs, len(guestRec.errs) == 1
	})
	hostRec.mu.Lock()
	defer hostRec.mu.Unlock()
	if len(hostRec.rolls) != 0 {
		t.Fatal("host accepted a doctored roll")
	}
}

func TestWrongSecretIsRefused(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	tg, _ := ParseCode(st.Code)
	bad := EncodeCode(tg.Addr.Addr(), tg.Addr.Port(), []byte("wrongkey"))

	m := NewManager(nil, RelaySettings{})
	if _, err := m.Join(bad, "Mallory"); err == nil {
		t.Fatal("joined with the wrong secret")
	}
	if m.State().Role != RoleNone {
		t.Fatal("failed join should leave the manager idle")
	}
	time.Sleep(100 * time.Millisecond)
	if n := len(host.State().Members); n != 1 {
		t.Fatalf("host has %d members after a bad join", n)
	}
}

func TestHostEndingNotifiesGuests(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	_, guestRec, _ := joinAs(t, st.Code, "Guest")

	host.Leave()
	s := waitFor(t, func() (State, bool) {
		s := guestRec.lastState()
		return s, s.Role == RoleNone && s.Ended != ""
	})
	if s.Ended != "The host ended the session." {
		t.Fatalf("unexpected end reason %q", s.Ended)
	}
}

func TestGuestLeavingUpdatesMembers(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	guest, _, _ := joinAs(t, st.Code, "Guest")
	waitFor(t, func() (int, bool) { n := len(host.State().Members); return n, n == 2 })

	guest.Leave()
	waitFor(t, func() (int, bool) { n := len(hostRec.lastState().Members); return n, n == 1 })
	if guest.State().Role != RoleNone || guest.State().Ended != "" {
		t.Fatalf("leaving on purpose shouldn't report an end reason: %+v", guest.State())
	}
}

func TestRejoinHistoryLeavesOutOwnRolls(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	if err := host.ShareRoll(SharedRoll{Label: "seen", Request: d20, Response: roll(t, d20)}, AudienceEveryone, ""); err != nil {
		t.Fatal(err)
	}
	seen := aliceRec.waitRolls(t, 1)[0]
	if err := alice.ShareRoll(SharedRoll{Label: "own", Request: d20, Response: roll(t, d20)}, AudienceEveryone, ""); err != nil {
		t.Fatal(err)
	}
	hostRec.waitRolls(t, 1)

	alice.Leave()
	waitFor(t, func() (int, bool) { n := len(host.State().Members); return n, n == 1 })
	if err := host.ShareRoll(SharedRoll{Label: "missed", Request: d20, Response: roll(t, d20)}, AudienceEveryone, ""); err != nil {
		t.Fatal(err)
	}
	res, err := alice.Join(st.Code, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if h := res.History; len(h) != 2 || h[0].ID != seen.ID || h[1].Label != "missed" {
		t.Fatalf("rejoin history = %+v", h)
	}

	_, _, other := joinAs(t, st.Code, "Alice")
	if len(other.History) != 3 {
		t.Fatalf("another player got %d rolls, want 3", len(other.History))
	}
	oldApp := NewManager(nil, RelaySettings{})
	oldApp.playerKey = ""
	old, err := oldApp.Join(st.Code, "Old")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(oldApp.Leave)
	if len(old.History) != 3 {
		t.Fatalf("older app got %d rolls, want 3", len(old.History))
	}
}

func TestPaddedRollsAreCleaned(t *testing.T) {
	_, hostRec, st := hostLoopback(t, "Host")
	padder, _, _ := joinAs(t, st.Code, "Padder")
	_, otherRec, _ := joinAs(t, st.Code, "Other")
	for i := 0; i < 3; i++ {
		resp := roll(t, d20)
		resp.DrandRound = 7
		resp.EntropyStatus = strings.Repeat("x", maxFrame-300)
		if err := padder.ShareRoll(SharedRoll{Label: "", Request: d20, Response: resp}, AudienceEveryone, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, rec := range []*recorder{hostRec, otherRec} {
		for _, ev := range rec.waitRolls(t, 3) {
			if ev.Response.EntropyStatus != roller.EntropyLabel(7) {
				t.Fatalf("passed on %d bytes of status", len(ev.Response.EntropyStatus))
			}
		}
	}
	if _, _, res := joinAs(t, st.Code, "New"); len(res.History) != 3 {
		t.Fatalf("new player got %d rolls, want 3", len(res.History))
	}
}

func TestBigHistoryStillFits(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	var req roller.RollRequest
	req.KeepMode = roller.KeepAll
	for i := 0; i < roller.MaxDicePerRoll; i++ {
		req.Dice = append(req.Dice, roller.DieGroup{Count: 1, Sides: roller.MaxSides})
	}
	for i := 0; i < historyKeep; i++ {
		if err := host.ShareRoll(SharedRoll{Label: strconv.Itoa(i), Request: req, Response: roll(t, req)}, AudienceEveryone, ""); err != nil {
			t.Fatal(err)
		}
	}
	_, _, res := joinAs(t, st.Code, "New")
	n := len(res.History)
	if n == 0 || n >= historySend {
		t.Fatalf("got %d rolls, want some but fewer than %d", n, historySend)
	}
	if last := res.History[n-1].Label; last != strconv.Itoa(historyKeep-1) {
		t.Fatalf("newest roll sent is %q", last)
	}
}

type blockedConn struct {
	net.Conn
	release chan struct{}
}

func (c blockedConn) Close() error { <-c.release; return nil }

func TestStuckPeerDoesNotBlock(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	p := newPeer("id", "Stuck", &wire{conn: blockedConn{release: release}})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i <= cap(p.out); i++ {
			p.send(newEnvelope("ping", nil))
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("send blocked on a stuck peer")
	}
	select {
	case <-p.done:
	default:
		t.Fatal("stuck peer wasn't disconnected")
	}
}

func TestShutdownTellsGuests(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	_, guestRec, _ := joinAs(t, st.Code, "Guest")
	start := time.Now()
	Shutdown(host)
	if took := time.Since(start); took < flushDelay {
		t.Fatalf("returned after %v, before the goodbyes had time to go out", took)
	}
	s := waitFor(t, func() (State, bool) { s := guestRec.lastState(); return s, s.Ended != "" })
	if s.Ended != "The host ended the session." {
		t.Fatalf("end reason %q", s.Ended)
	}
	Shutdown(host)
}

func TestUILimitsMatch(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/limits.ts")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, m := range regexp.MustCompile(`(?m)^export const (\w+) = ([\d_]+);`).FindAllStringSubmatch(string(src), -1) {
		if got[m[1]], err = strconv.Atoi(strings.ReplaceAll(m[2], "_", "")); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]int{
		"MAX_DICE_PER_ROLL": roller.MaxDicePerRoll,
		"MAX_SIDES":         roller.MaxSides,
		"MAX_MODIFIER":      roller.MaxModifier,
		"MAX_NAME_LENGTH":   maxNameLen,
		"MAX_LABEL_LENGTH":  maxLabelLen,
	}
	if len(got) != len(want) {
		t.Errorf("limits.ts has %d limits, want %d", len(got), len(want))
	}
	for name, n := range want {
		if got[name] != n {
			t.Errorf("%s is %d in limits.ts but %d in Go", name, got[name], n)
		}
	}
}
