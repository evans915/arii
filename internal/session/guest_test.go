package session

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func dropConnection(m *Manager) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ws, ok := m.up.w.conn.(*wsConn); ok {
		ws.ws.NetConn().Close()
	} else {
		m.up.w.conn.Close()
	}
}

func waitState(t *testing.T, rec *recorder, what string, ok func(State) bool) State {
	t.Helper()
	return waitFor(t, func() (State, bool) { s := rec.lastState(); return s, ok(s) })
}

func dropAndWait(t *testing.T, m *Manager) {
	t.Helper()
	dropConnection(m)
	waitFor(t, func() (State, bool) { s := m.State(); return s, s.Reconnecting })
}

func waitBack(t *testing.T, m *Manager) State {
	t.Helper()
	return waitFor(t, func() (State, bool) { s := m.State(); return s, s.Role == RoleGuest && !s.Reconnecting })
}

func connection(m *Manager) *peer {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.up
}

func waitNewConnection(t *testing.T, m *Manager, old *peer) {
	t.Helper()
	waitFor(t, func() (bool, bool) { up := connection(m); return false, up != nil && up != old })
}

func count(list []string, want string) (n int) {
	for _, s := range list {
		if s == want {
			n++
		}
	}
	return n
}

func waitConfirmed(t *testing.T, m *Manager) {
	t.Helper()
	waitFor(t, func() (int, bool) {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.outbox.waiting), len(m.outbox.waiting) == 0
	})
}

func TestReconnect(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	testReconnect(t, RelaySettings{}, host, hostRec, st)
}

func TestRelayReconnect(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			host := NewManager(rec.emit, cfg)
			st, err := host.Host("Host", ModeRelay)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Leave)
			testReconnect(t, cfg, host, rec, st)
		})
	}
}

func testReconnect(t *testing.T, cfg RelaySettings, host *Manager, hostRec *recorder, st State) {
	alice, aliceRec, res := joinWith(t, cfg, st.Code, "Alice")
	_, bobRec, _ := joinWith(t, cfg, st.Code, "Bob")
	setDM(t, host, alice.State().SelfID, aliceRec, bobRec)
	share(t, alice, "before", AudienceEveryone)
	bobRec.waitRolls(t, 1)
	waitConfirmed(t, alice)

	dropAndWait(t, alice)
	if s := alice.State(); s.Role != RoleGuest || s.DMID != s.SelfID {
		t.Fatalf("while reconnecting: %+v", s)
	}
	share(t, alice, "while away", AudienceEveryone)
	share(t, host, "missed", AudienceEveryone)
	if err := alice.AskForRoll("too late", d20, AudienceEveryone, nil); err != errReconnecting {
		t.Errorf("asking for a roll while reconnecting: %v", err)
	}
	if err := alice.SetDM(""); err != errReconnecting {
		t.Errorf("stepping down while reconnecting: %v", err)
	}

	s := waitBack(t, alice)
	if s.SelfID != res.State.SelfID || s.Name != "Alice" || s.DMID != s.SelfID || len(s.Members) != 3 {
		t.Fatalf("lost their place: %+v", s)
	}
	waitConfirmed(t, alice)
	waitFor(t, func() ([]string, bool) { l := bobRec.labels(); return l, count(l, "while away") == 1 })
	missed := waitFor(t, func() ([]string, bool) {
		aliceRec.mu.Lock()
		defer aliceRec.mu.Unlock()
		var labels []string
		for _, ev := range aliceRec.missed {
			labels = append(labels, ev.Label)
		}
		return labels, slices.Contains(labels, "missed")
	})
	if slices.Contains(missed, "before") {
		t.Errorf("got their own roll back: %v", missed)
	}

	var sent []string
	for i := range 4 {
		label := "burst " + string(rune('a'+i))
		sent = append(sent, label)
		share(t, alice, label, AudienceEveryone)
		dropConnection(alice)
		waitFor(t, func() (bool, bool) {
			alice.mu.Lock()
			defer alice.mu.Unlock()
			return false, len(alice.outbox.waiting) == 0 && alice.up != nil
		})
	}
	waitBack(t, alice)
	waitConfirmed(t, alice)
	settle(t, host, alice, hostRec, bobRec)
	for who, rec := range map[string]*recorder{"host": hostRec, "Bob": bobRec} {
		for _, label := range append(sent, "before", "while away") {
			if n := count(rec.labels(), label); n != 1 {
				t.Errorf("%s saw %q %d times", who, label, n)
			}
		}
	}
}

func TestRelayHostDropsCompletely(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			host := NewManager(nil, cfg)
			st, err := host.Host("GM", ModeRelay)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Leave)
			alice, aliceRec, _ := joinWith(t, cfg, st.Code, "Alice")
			bob, _, _ := joinWith(t, cfg, st.Code, "Bob")
			aliceOld, bobOld := connection(alice), connection(bob)

			host.mu.Lock()
			rh := host.relay
			for _, g := range host.guests {
				g.w.conn.(*wsConn).ws.NetConn().Close()
			}
			host.mu.Unlock()
			rh.mu.Lock()
			rh.ws.NetConn().Close()
			rh.mu.Unlock()

			// Nobody may have noticed yet, so checking the state isn't enough.
			waitNewConnection(t, alice, aliceOld)
			waitNewConnection(t, bob, bobOld)
			waitFor(t, func() (int, bool) { n := len(host.State().Members); return n, n == 3 })
			share(t, host, "we're back", AudienceEveryone)
			waitFor(t, func() ([]string, bool) { l := aliceRec.labels(); return l, count(l, "we're back") == 1 })
		})
	}
}

func TestRepeatsAreOnlyActedOnOnce(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, host.State().SelfID, aliceRec)

	for _, env := range []envelope{
		newEnvelope("roll", d20Roll(t, "once")),
		newEnvelope("whisper", d20Roll(t, "secret once")),
		newEnvelope("blind", BlindRequest{Label: "blind once", Request: d20}),
		newEnvelope("ask", askMsg{RollAsk: RollAsk{Request: d20, Audience: AudienceEveryone}}),
	} {
		env.ID = newID()
		alice.mu.Lock()
		for range 3 {
			alice.up.send(env)
		}
		alice.mu.Unlock()
	}
	settle(t, host, alice, hostRec, aliceRec)
	_, blinds, _, _ := hostRec.counts()
	if l := hostRec.labels(); count(l, "once") != 1 || count(l, "secret once") != 1 || blinds != 1 {
		t.Errorf("host got rolls %v and %d blind rolls", l, blinds)
	}
	if _, _, _, errs := aliceRec.counts(); errs != 3 {
		t.Errorf("Alice got %d errors, want 3", errs)
	}
}

func TestNothingWaitingGoesToANewDM(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Bob")
	carol, carolRec, _ := joinAs(t, st.Code, "Carol")
	bobID, carolID := bob.State().SelfID, carol.State().SelfID
	setDM(t, host, bobID, aliceRec, bobRec, carolRec)

	dropAndWait(t, alice)
	share(t, alice, "for bob", AudienceDM)
	setDM(t, host, carolID, carolRec)
	waitBack(t, alice)
	aliceRec.waitErr(t, errDMChanged.Error())

	if err := alice.ShareRoll(d20Roll(t, "for bob"), AudienceDM, bobID); err != nil {
		t.Fatal(err)
	}
	if err := alice.BlindRoll("for bob", d20, bobID); err != nil {
		t.Fatal(err)
	}
	waitConfirmed(t, alice)
	if err := host.ShareRoll(d20Roll(t, "for bob"), AudienceDM, bobID); err != errDMChanged {
		t.Errorf("from the host: %v", err)
	}
	settle(t, host, alice, hostRec, aliceRec, bobRec, carolRec)
	for who, rec := range map[string]*recorder{"host": hostRec, "Bob": bobRec, "Carol": carolRec} {
		if _, blinds, _, _ := rec.counts(); count(rec.labels(), "for bob") != 0 || blinds != 0 {
			t.Errorf("%s saw something meant for an earlier DM", who)
		}
	}

	dropAndWait(t, carol)
	waitBack(t, carol)
	share(t, alice, "for carol", AudienceDM)
	waitFor(t, func() ([]string, bool) { l := carolRec.labels(); return l, count(l, "for carol") == 1 })
}

func TestBlindRollsWaitForTheDM(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	dmID := dm.State().SelfID
	lost := func(label string) {
		host.mu.Lock()
		defer host.mu.Unlock()
		env := newEnvelope("blind", BlindRequest{ID: newID(), Player: "Alice", Label: label, Request: d20})
		env.DM = dmID
		host.guests[dmID].known.outbox.add(env)
	}

	setDM(t, host, dmID, dmRec)
	lost("stealth")
	for range 2 {
		dropAndWait(t, dm)
		waitBack(t, dm)
		waitFor(t, func() (int, bool) { _, n, _, _ := dmRec.counts(); return n, n == 1 })
	}

	lost("after the DM changed")
	setDM(t, host, host.State().SelfID, dmRec)
	dropAndWait(t, dm)
	waitBack(t, dm)
	share(t, host, "marker", AudienceEveryone)
	waitFor(t, func() ([]string, bool) { l := dmRec.labels(); return l, count(l, "marker") == 1 })
	if _, n, _, _ := dmRec.counts(); n != 1 {
		t.Errorf("a former DM got %d blind rolls, want 1", n)
	}
}

func TestReconnectingStops(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")

	alice, _, _ := joinAs(t, st.Code, "Alice")
	dropAndWait(t, alice)
	alice.Leave()
	if s := alice.State(); s.Role != RoleNone || s.Reconnecting || s.Ended != "" {
		t.Fatalf("after leaving: %+v", s)
	}
	time.Sleep(2 * reconnectFirst)
	if s := alice.State(); s.Role != RoleNone {
		t.Fatalf("rejoined after leaving: %+v", s)
	}

	bob, bobRec, res := joinAs(t, st.Code, "Bob")
	host.mu.Lock()
	host.guests[res.State.SelfID].known.removed = true
	host.mu.Unlock()
	dropConnection(bob)
	if s := waitState(t, bobRec, "ended", func(s State) bool { return s.Ended != "" }); !strings.Contains(s.Ended, "removed you") {
		t.Errorf("Bob was told %q", s.Ended)
	}

	old, oldRec, _ := joinAs(t, st.Code, "Old")
	old.mu.Lock()
	old.reliable = false
	old.mu.Unlock()
	dropConnection(old)
	waitState(t, oldRec, "ended", func(s State) bool { return s.Role == RoleNone && s.Ended == "Lost connection to the host." })

	carol, carolRec, _ := joinAs(t, st.Code, "Carol")
	carol.mu.Lock()
	carol.reconnectFor = 0
	carol.mu.Unlock()
	host.mu.Lock()
	host.ln.Close()
	host.mu.Unlock()
	dropAndWait(t, carol)
	share(t, carol, "unsent", AudienceEveryone)
	if s := waitState(t, carolRec, "gave up", func(s State) bool { return s.Ended != "" }); !strings.Contains(s.Ended, "Not confirmed as sent: 1") {
		t.Errorf("Carol was told %q", s.Ended)
	}
}

func TestOutboxLimit(t *testing.T) {
	_, _, st := hostLoopback(t, "Host")
	alice, _, _ := joinAs(t, st.Code, "Alice")
	dropAndWait(t, alice)
	alice.mu.Lock()
	for len(alice.outbox.waiting) < outboxMax {
		alice.outbox.add(newEnvelope("roll", d20Roll(t, "full")))
	}
	err := alice.sendLocked(newEnvelope("roll", d20Roll(t, "one more")))
	alice.mu.Unlock()
	if err != errOutboxFull {
		t.Errorf("one roll too many: %v", err)
	}
	waitBack(t, alice)
	waitConfirmed(t, alice)
}

func TestInboxForgetsTheOldest(t *testing.T) {
	var b inbox
	for i := range inboxMax + 10 {
		b.record(string(rune(i+1000)), "")
	}
	if _, seen := b.find(string(rune(1000))); seen || len(b.ids) != inboxMax || len(b.errors) != inboxMax {
		t.Errorf("remembers %d IDs", len(b.ids))
	}
	if _, seen := b.find(string(rune(1000 + inboxMax + 9))); !seen {
		t.Error("forgot the newest")
	}
}

func TestReconnectAfterNewCodeDirect(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	alice, _, _ := joinAs(t, st.Code, "Alice")
	if err := host.NewCode(); err != nil {
		t.Fatal(err)
	}
	want, _ := ParseCode(host.State().Code)
	waitFor(t, func() (string, bool) {
		alice.mu.Lock()
		defer alice.mu.Unlock()
		got := string(alice.route.target.Secret)
		return got, got == string(want.Secret)
	})
	dropAndWait(t, alice)
	waitBack(t, alice)
}
