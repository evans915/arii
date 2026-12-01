package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func openPhone(t *testing.T, cfg RelaySettings, path string) (*Manager, *recorder) {
	t.Helper()
	rec := &recorder{}
	m := NewManager(rec.emit, cfg)
	if err := UseSeatFile(m, path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Shutdown(m) })
	return m, rec
}

// Drops the connection without saying goodbye, like the phone killing the app.
func kill(m *Manager) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.up.w.conn.Close()
	m.resetLocked()
}

func seatExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func historyLabels(res JoinResult) (labels []string) {
	for _, ev := range res.History {
		labels = append(labels, ev.Label)
	}
	return labels
}

func TestRejoinAfterClosing(t *testing.T) {
	for how, stop := range map[string]func(*Manager){"closed": Shutdown, "killed": kill} {
		t.Run(how, func(t *testing.T) {
			host, _, st := hostLoopback(t, "Host")
			path := filepath.Join(t.TempDir(), "session.json")
			phone, phoneRec := openPhone(t, RelaySettings{}, path)
			if phone.State().CanRejoin {
				t.Fatal("nothing to rejoin yet")
			}
			first, err := phone.Join(st.Code, "Alice")
			if err != nil {
				t.Fatal(err)
			}
			id := first.State.SelfID
			bob, bobRec, _ := joinAs(t, st.Code, "Bob")
			setDM(t, host, bob.State().SelfID, phoneRec, bobRec)
			phone.KeepRollTo("dm")
			share(t, phone, "mine", AudienceEveryone)
			share(t, phone, "my secret", AudienceDM)
			waitConfirmed(t, phone)
			share(t, bob, "theirs", AudienceEveryone)
			share(t, host, "not for Alice", AudienceDM)
			waitConfirmed(t, bob)

			stop(phone)
			if !seatExists(path) {
				t.Fatal("the seat wasn't kept")
			}

			again, _ := openPhone(t, RelaySettings{}, path)
			if s := again.State(); !s.CanRejoin || s.Role != RoleNone {
				t.Fatalf("after opening again: %+v", s)
			}
			res, err := again.Rejoin()
			if err != nil {
				t.Fatal(err)
			}
			s := res.State
			if s.SelfID != id || s.Name != "Alice" || s.RollTo != "dm" || s.CanRejoin || len(s.Members) != 3 {
				t.Errorf("rejoined as %+v", s)
			}
			if got := historyLabels(res); !slices.Equal(got, []string{"mine", "my secret", "theirs"}) {
				t.Errorf("history = %v", got)
			}

			dropAndWait(t, again)
			if s := waitBack(t, again); s.SelfID != id || s.RollTo != "dm" {
				t.Errorf("after reconnecting: %+v", s)
			}
			again.Leave()
			if seatExists(path) || again.State().CanRejoin {
				t.Error("leaving should forget the seat")
			}
		})
	}
}

func TestRejoinedDMKeepsTheirSeat(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	path := filepath.Join(t.TempDir(), "session.json")
	phone, phoneRec := openPhone(t, RelaySettings{}, path)
	res, err := phone.Join(st.Code, "DM")
	if err != nil {
		t.Fatal(err)
	}
	setDM(t, host, res.State.SelfID, phoneRec)
	phone.KeepRollTo("private")
	kill(phone)

	again, _ := openPhone(t, RelaySettings{}, path)
	if res, err = again.Rejoin(); err != nil {
		t.Fatal(err)
	}
	if s := res.State; s.DMID != s.SelfID || s.RollTo != "private" {
		t.Errorf("rejoined as %+v", s)
	}
}

func TestSeatIsForgotten(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	dir := t.TempDir()
	join := func(name string) (*Manager, *recorder, string) {
		path := filepath.Join(dir, name+".json")
		m, rec := openPhone(t, RelaySettings{}, path)
		if _, err := m.Join(st.Code, name); err != nil {
			t.Fatal(err)
		}
		if !seatExists(path) {
			t.Fatalf("%s has no saved seat", name)
		}
		return m, rec, path
	}

	removed, removedRec, path := join("Removed")
	if err := host.RemovePlayer(removed.State().SelfID); err != nil {
		t.Fatal(err)
	}
	waitState(t, removedRec, "removed", func(s State) bool { return s.Ended != "" })
	if seatExists(path) || removed.State().CanRejoin {
		t.Error("kept the seat after being removed")
	}

	declined, _, path := join("Declined")
	kill(declined)
	again, rec := openPhone(t, RelaySettings{}, path)
	again.Leave()
	if seatExists(path) || rec.lastState().CanRejoin || len(rec.states) != 1 {
		t.Error("leaving without rejoining should forget the seat and tell the UI")
	}

	ended, endedRec, path := join("Ended")
	host.Leave()
	waitState(t, endedRec, "ended", func(s State) bool { return s.Ended != "" })
	if seatExists(path) || ended.State().CanRejoin {
		t.Error("kept the seat after the session ended")
	}
}

func TestBadSeatFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	good := savedSeat{Code: "code", Name: "Alice", PlayerKey: randomHex(playerKeyBytes), Saved: time.Now()}
	old, badKey := good, good
	old.Saved = time.Now().Add(-rejoinWithin - time.Minute)
	badKey.PlayerKey = "short"
	for name, s := range map[string]any{"old": old, "bad key": badKey, "empty": savedSeat{}, "not a seat": "text"} {
		b, _ := json.Marshal(s)
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		m := NewManager(nil, RelaySettings{})
		UseSeatFile(m, path)
		if m.State().CanRejoin || seatExists(path) || !isHex(m.playerKey, 2*playerKeyBytes) {
			t.Errorf("%s: used it or kept it", name)
		}
		if _, err := m.Rejoin(); err == nil {
			t.Errorf("%s: rejoined", name)
		}
	}
}

func TestSeatIsKeptWhenRetriesRunOut(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	path := filepath.Join(t.TempDir(), "session.json")
	phone, rec := openPhone(t, RelaySettings{}, path)
	if _, err := phone.Join(st.Code, "Alice"); err != nil {
		t.Fatal(err)
	}
	phone.KeepRollTo("blind")
	phone.mu.Lock()
	phone.reconnectFor = 0
	phone.mu.Unlock()
	host.mu.Lock()
	host.ln.Close()
	host.mu.Unlock()
	dropAndWait(t, phone)
	s := waitState(t, rec, "gave up", func(s State) bool { return s.Ended != "" })
	if !s.CanRejoin || !seatExists(path) {
		t.Fatalf("lost the seat: %+v", s)
	}
	if _, err := phone.Rejoin(); err == nil {
		t.Fatal("rejoined a host that's gone")
	}
	if s := phone.State(); !s.CanRejoin || s.Role != RoleNone || !seatExists(path) {
		t.Errorf("a failed rejoin should keep the seat: %+v", s)
	}
}

func TestRejoinWithNewDirectCode(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	path := filepath.Join(t.TempDir(), "session.json")
	phone, _ := openPhone(t, RelaySettings{}, path)
	if _, err := phone.Join(st.Code, "Alice"); err != nil {
		t.Fatal(err)
	}
	if err := host.NewCode(); err != nil {
		t.Fatal(err)
	}
	want := host.State().Code
	waitFor(t, func() (string, bool) {
		b, _ := os.ReadFile(path)
		return string(b), strings.Contains(string(b), want)
	})
	kill(phone)
	again, _ := openPhone(t, RelaySettings{}, path)
	if _, err := again.Rejoin(); err != nil {
		t.Fatal(err)
	}
}

func TestRelayRejoin(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			host := NewManager(nil, cfg)
			st, err := host.Host("GM", ModeRelay)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Leave)
			path := filepath.Join(t.TempDir(), "session.json")
			phone, _ := openPhone(t, RelaySettings{}, path)
			first, err := phone.Join(st.Invite, "Alice")
			if err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(path)
			if cfg.Key != "" && strings.Contains(string(b), cfg.Key) {
				t.Error("the access key was saved with the seat")
			}
			OpenLink(phone, st.Invite)
			if link := phone.TakeLink(); link != "" {
				t.Error("asked to join the session they're already in")
			}
			kill(phone)

			again, _ := openPhone(t, RelaySettings{}, path)
			OpenLink(again, st.Invite)
			if link := again.TakeLink(); link != "" {
				t.Error("asked to join the session they're about to rejoin")
			}
			other := newInvite(cfg, newSecret(relaySecretLen), time.Now().Add(time.Hour)).link()
			OpenLink(again, other)
			if link := again.TakeLink(); link != other {
				t.Errorf("an invite to another session gave %q", link)
			}
			// They can still use the old code, even if it changed while arii was closed.
			if err := host.NewCode(); err != nil {
				t.Fatal(err)
			}
			res, err := again.Rejoin()
			if err != nil {
				t.Fatal(err)
			}
			if res.State.SelfID != first.State.SelfID {
				t.Error("rejoined as someone else")
			}
		})
	}
}
