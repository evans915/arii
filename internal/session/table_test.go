package session

import (
	"slices"
	"strings"
	"testing"
	"time"

	"arii/internal/roller"
)

func (r *recorder) labels() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, ev := range r.rolls {
		out = append(out, ev.Label)
	}
	return out
}

func (r *recorder) counts() (asks, blinds, revealed, errs int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.asks), len(r.blinds), len(r.revealed), len(r.errs)
}

func (r *recorder) waitErr(t *testing.T, want string) {
	t.Helper()
	waitFor(t, func() ([]string, bool) {
		r.mu.Lock()
		defer r.mu.Unlock()
		return slices.Clone(r.errs), slices.ContainsFunc(r.errs, func(e string) bool { return strings.Contains(e, want) })
	})
}

func share(t *testing.T, m *Manager, label string, audience Audience) {
	t.Helper()
	if err := m.ShareRoll(d20Roll(t, label), audience, m.State().DMID); err != nil {
		t.Fatalf("share %q with %s: %v", label, audience, err)
	}
}

func d20Roll(t *testing.T, label string) SharedRoll {
	t.Helper()
	return SharedRoll{Label: label, Request: d20, Response: roll(t, d20)}
}

func sendRaw(m *Manager, typ string, data any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.up.send(newEnvelope(typ, data))
}

func settle(t *testing.T, host *Manager, from *Manager, hostRec *recorder, guests ...*recorder) {
	t.Helper()
	marker := "marker " + newID()
	share(t, from, marker, AudienceEveryone)
	if from != host {
		waitFor(t, func() ([]string, bool) { l := hostRec.labels(); return l, slices.Contains(l, marker) })
	}
	marker2 := "marker " + newID()
	share(t, host, marker2, AudienceEveryone)
	for _, g := range guests {
		waitFor(t, func() ([]string, bool) { l := g.labels(); return l, slices.Contains(l, marker2) })
	}
}

func setDM(t *testing.T, host *Manager, id string, watch ...*recorder) {
	t.Helper()
	if err := host.SetDM(id); err != nil {
		t.Fatal(err)
	}
	for _, rec := range watch {
		waitFor(t, func() (string, bool) { s := rec.lastState(); return s.DMID, s.DMID == id })
	}
}

func joinOld(t *testing.T, code, name string) string {
	t.Helper()
	tg, err := ParseCode(code)
	if err != nil {
		t.Fatal(err)
	}
	conn := dialDirect(t, tg)
	w, err := guestHandshake(conn, tg.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.write(newEnvelope("hello", helloMsg{Version: protocolVersion, Name: name})); err != nil {
		t.Fatal(err)
	}
	if env, err := w.read(); err != nil || env.Type != "welcome" {
		t.Fatalf("old app's welcome: %v, %v", env.Type, err)
	}
	return name
}

func memberID(t *testing.T, m *Manager, name string) string {
	t.Helper()
	for _, p := range m.State().Members {
		if p.Name == name {
			return p.ID
		}
	}
	t.Fatalf("%s isn't at the table", name)
	return ""
}

func TestOnlyTheHostChoosesOneDM(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Bob")
	oneDM := func(id string) {
		t.Helper()
		for _, rec := range []*recorder{hostRec, aliceRec, bobRec} {
			s := waitFor(t, func() (State, bool) { s := rec.lastState(); return s, s.DMID == id && len(s.Members) >= 3 })
			n := 0
			for _, p := range s.Members {
				if p.DM {
					n++
				}
			}
			if want := min(len(id), 1); n != want {
				t.Fatalf("%d DMs, want %d: %+v", n, want, s.Members)
			}
		}
	}

	if err := alice.SetDM(alice.State().SelfID); err == nil {
		t.Fatal("a guest made themselves the DM")
	}
	setDM(t, host, alice.State().SelfID)
	oneDM(alice.State().SelfID)
	setDM(t, host, bob.State().SelfID)
	oneDM(bob.State().SelfID)

	if err := alice.SetDM(""); err == nil {
		t.Fatal("a guest removed someone else as DM")
	}
	sendRaw(alice, "stepDown", nil)
	settle(t, host, alice, hostRec, aliceRec, bobRec)
	oneDM(bob.State().SelfID)

	if err := bob.SetDM(""); err != nil {
		t.Fatal(err)
	}
	oneDM("")
	setDM(t, host, host.State().SelfID)
	oneDM(host.State().SelfID)
	setDM(t, host, "")
	oneDM("")

	joinOld(t, st.Code, "Old")
	if err := host.SetDM(memberID(t, host, "Old")); err == nil || !strings.Contains(err.Error(), "update") {
		t.Fatalf("older app as DM: %v", err)
	}
}

func TestRollsForTheDMStayWithTheDM(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	_, carolRec, _ := joinAs(t, st.Code, "Carol")
	setDM(t, host, dm.State().SelfID, aliceRec, dmRec)

	share(t, alice, "secret", AudienceDM)
	share(t, host, "host secret", AudienceDM)
	waitFor(t, func() ([]string, bool) {
		l := dmRec.labels()
		return l, slices.Contains(l, "secret") && slices.Contains(l, "host secret")
	})
	settle(t, host, alice, hostRec, carolRec, aliceRec)
	for who, rec := range map[string]*recorder{"host": hostRec, "Carol": carolRec, "Alice": aliceRec} {
		if slices.ContainsFunc(rec.labels(), func(l string) bool { return strings.Contains(l, "secret") }) {
			t.Errorf("%s saw a roll for the DM: %v", who, rec.labels())
		}
	}

	secrets := func(h []RollEvent) (n int) {
		for _, ev := range h {
			if ev.Audience == AudienceDM {
				n++
			}
		}
		return n
	}
	_, _, late := joinAs(t, st.Code, "Late")
	if n := secrets(late.History); n != 0 {
		t.Errorf("a new player got %d rolls for the DM", n)
	}
	setDM(t, host, alice.State().SelfID, aliceRec)
	alice.Leave()
	dm.Leave()
	waitFor(t, func() (int, bool) { n := len(host.State().Members); return n, n == 3 })
	res, err := alice.Join(st.Code, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if n := secrets(res.History); n != 0 {
		t.Errorf("the new DM got %d of the old DM's rolls", n)
	}
	if res, err = dm.Join(st.Code, "DM"); err != nil {
		t.Fatal(err)
	}
	if n := secrets(res.History); n != 2 {
		t.Errorf("the DM they were for got %d back, want 2", n)
	}
}

func TestRollsForTheHostAsDM(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, host.State().SelfID, aliceRec)
	share(t, alice, "secret", AudienceDM)
	if ev := hostRec.waitRolls(t, 1)[0]; ev.Audience != AudienceDM || ev.Player != "Alice" {
		t.Fatalf("host got %+v", ev)
	}
	old := NewManager(nil, RelaySettings{})
	old.playerKey = ""
	res, err := old.Join(st.Code, "Old")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(old.Leave)
	if len(res.History) != 0 {
		t.Fatalf("a player without a key got %+v", res.History)
	}
}

func TestNothingForTheDMGoesOutWithoutOne(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	_, bobRec, _ := joinAs(t, st.Code, "Bob")

	for who, m := range map[string]*Manager{"host": host, "guest": alice} {
		if err := m.ShareRoll(d20Roll(t, "secret"), AudienceDM, ""); err == nil {
			t.Errorf("%s: rolled for a DM who isn't there", who)
		}
		if err := m.BlindRoll("secret", d20, ""); err == nil {
			t.Errorf("%s: made a blind roll without a DM", who)
		}
		if err := m.ShareRoll(d20Roll(t, "secret"), AudienceBlind, ""); err == nil {
			t.Errorf("%s: shared the result of a blind roll", who)
		}
		if err := m.ShareRoll(d20Roll(t, "secret"), "", ""); err == nil {
			t.Errorf("%s: shared a roll without saying who with", who)
		}
	}
	sendRaw(alice, "whisper", d20Roll(t, "secret"))
	aliceRec.waitErr(t, errNoDM.Error())
	settle(t, host, alice, hostRec, bobRec)
	for who, rec := range map[string]*recorder{"host": hostRec, "Bob": bobRec} {
		if slices.Contains(rec.labels(), "secret") {
			t.Errorf("%s saw it", who)
		}
	}

	if err := NewManager(nil, RelaySettings{}).ShareRoll(d20Roll(t, "alone"), AudienceEveryone, ""); err != nil {
		t.Errorf("rolling outside a session: %v", err)
	}
}

func TestReveal(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, dm.State().SelfID, dmRec, aliceRec)

	if err := alice.RevealRoll("a1", "", d20Roll(t, "fake")); err != nil {
		t.Fatal(err)
	}
	aliceRec.waitErr(t, errNotDM.Error())

	r := d20Roll(t, "ambush")
	r.As = "Goblin"
	for i := 0; i < 2; i++ {
		if err := dm.RevealRoll("r1", "Alice", r); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() (int, bool) { _, _, n, _ := dmRec.counts(); return n, n == 2 })
	settle(t, host, dm, hostRec, aliceRec)
	for who, rec := range map[string]*recorder{"host": hostRec, "Alice": aliceRec} {
		var got []RollEvent
		for _, ev := range rec.waitRolls(t, 1) {
			if !strings.HasPrefix(ev.Label, "marker") {
				got = append(got, ev)
			}
		}
		if len(got) != 1 || !got[0].Revealed || !got[0].DM || got[0].As != "Goblin" || got[0].For != "Alice" || got[0].Player != "DM" {
			t.Errorf("%s got %+v", who, got)
		}
	}

	setDM(t, host, host.State().SelfID, aliceRec)
	if err := host.RevealRoll("r1", "", r); err != nil {
		t.Fatal(err)
	}
	if _, _, n, _ := hostRec.counts(); n != 1 {
		t.Errorf("host got %d confirmations, want 1", n)
	}
	waitFor(t, func() (int, bool) {
		n := 0
		for _, l := range aliceRec.labels() {
			if l == "ambush" {
				n++
			}
		}
		return n, n == 2
	})
}

func TestOnlyTheDMRollsAsNPCs(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	alice, _, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, dm.State().SelfID, dmRec)
	for _, m := range []*Manager{dm, alice} {
		r := d20Roll(t, "attack")
		r.As = strings.Repeat("Goblin ", 20)
		if err := m.ShareRoll(r, AudienceEveryone, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, ev := range hostRec.waitRolls(t, 2) {
		isDM := ev.Player == "DM"
		if ev.DM != isDM || (ev.As != "") != isDM || len([]rune(ev.As)) > maxNameLen {
			t.Errorf("%s: dm=%v as=%q", ev.Player, ev.DM, ev.As)
		}
	}
}

func TestBlindRolls(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, dm.State().SelfID, dmRec, aliceRec)

	if err := alice.BlindRoll("stealth", d20, alice.State().DMID); err != nil {
		t.Fatal(err)
	}
	b := waitFor(t, func() ([]BlindRequest, bool) {
		dmRec.mu.Lock()
		defer dmRec.mu.Unlock()
		return slices.Clone(dmRec.blinds), len(dmRec.blinds) == 1
	})[0]
	if b.Player != "Alice" || b.Label != "stealth" || len(b.Request.Dice) != 1 {
		t.Fatalf("DM got %+v", b)
	}
	if err := alice.BlindRoll("bad", roller.RollRequest{}, alice.State().DMID); err == nil {
		t.Error("an empty blind roll was sent")
	}
	sendRaw(alice, "blind", BlindRequest{Label: "bad"})
	aliceRec.waitErr(t, "at least one die")
	settle(t, host, alice, hostRec, aliceRec, dmRec)
	_, hostBlinds, _, _ := hostRec.counts()
	_, dmBlinds, _, _ := dmRec.counts()
	if hostBlinds != 0 || dmBlinds != 1 {
		t.Errorf("host got %d blind rolls and the DM %d, want 0 and 1", hostBlinds, dmBlinds)
	}

	dmSeatID := dm.State().SelfID
	dm.Leave()
	waitFor(t, func() (string, bool) { s := host.State(); return s.DMAway, s.DMAway == "DM" })
	if err := host.BlindRoll("stealth", d20, dmSeatID); err == nil || !strings.Contains(err.Error(), "disconnected") {
		t.Errorf("blind roll while the DM is away: %v", err)
	}
	setDM(t, host, host.State().SelfID, aliceRec)
	if err := alice.BlindRoll("stealth", d20, alice.State().DMID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() (int, bool) { _, n, _, _ := hostRec.counts(); return n, n == 1 })
}

func TestAskForRoll(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	_, bobRec, _ := joinAs(t, st.Code, "Bob")
	setDM(t, host, dm.State().SelfID, dmRec, aliceRec, bobRec)

	if err := dm.AskForRoll("Perception", d20, AudienceBlind, nil); err != nil {
		t.Fatal(err)
	}
	for who, rec := range map[string]*recorder{"host": hostRec, "Alice": aliceRec, "Bob": bobRec} {
		asks := waitFor(t, func() ([]RollAsk, bool) {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			return slices.Clone(rec.asks), len(rec.asks) == 1
		})
		if a := asks[0]; a.From != "DM" || a.Label != "Perception" || a.Audience != AudienceBlind || a.ID == "" {
			t.Errorf("%s got %+v", who, a)
		}
	}
	if err := dm.AskForRoll("Save", d20, AudienceEveryone, []string{alice.State().SelfID}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() (int, bool) { n, _, _, _ := aliceRec.counts(); return n, n == 2 })

	if err := alice.AskForRoll("nope", d20, AudienceEveryone, nil); err != nil {
		t.Fatal(err)
	}
	aliceRec.waitErr(t, errNotDM.Error())
	sendRaw(dm, "ask", askMsg{RollAsk: RollAsk{Request: d20, Audience: "nobody"}})
	dmRec.waitErr(t, errBadMessage.Error())

	settle(t, host, dm, hostRec, aliceRec, bobRec, dmRec)
	for who, rec := range map[string]*recorder{"host": hostRec, "Bob": bobRec} {
		if n, _, _, _ := rec.counts(); n != 1 {
			t.Errorf("%s got %d requests, want 1", who, n)
		}
	}
	if n, _, _, _ := dmRec.counts(); n != 0 {
		t.Errorf("the DM got %d of their own requests", n)
	}

	joinOld(t, st.Code, "Old")
	if err := dm.AskForRoll("Save", d20, AudienceEveryone, []string{memberID(t, host, "Old")}); err != nil {
		t.Fatal(err)
	}
	dmRec.waitErr(t, "nobody got that request")
}

func TestDMKeepsTheRoleWhenReconnecting(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	dm, _, _ := joinAs(t, st.Code, "DM")
	setDM(t, host, dm.State().SelfID)
	rejoin := func() State {
		t.Helper()
		dm.Leave()
		waitFor(t, func() (int, bool) { n := len(host.State().Members); return n, n == 1 })
		if s := host.State(); s.DMID != "" {
			t.Fatalf("someone else is the DM: %+v", s)
		}
		res, err := dm.Join(st.Code, "DM")
		if err != nil {
			t.Fatal(err)
		}
		return res.State
	}
	if s := rejoin(); s.DMID != s.SelfID || host.State().DMAway != "" {
		t.Fatalf("not the DM after rejoining: %+v", s)
	}

	dm.mu.Lock()
	dm.reliable = false
	dm.mu.Unlock()
	second := NewManager(nil, RelaySettings{})
	second.playerKey = dm.playerKey
	res, err := second.Join(st.Code, "DM")
	if err != nil {
		t.Fatal(err)
	}
	if s := res.State; s.DMID != s.SelfID || s.Name != "DM" || len(s.Members) != 2 {
		t.Fatalf("rejoining early: %+v", s)
	}
	waitFor(t, func() (Role, bool) { r := dm.State().Role; return r, r == RoleNone })
	time.Sleep(50 * time.Millisecond)
	if s := host.State(); s.DMID != res.State.SelfID {
		t.Fatalf("lost the role: %+v", s)
	}

	second.Leave()
	waitFor(t, func() (string, bool) { a := host.State().DMAway; return a, a == "DM" })
	setDM(t, host, "")
	if res, err = dm.Join(st.Code, "DM"); err != nil {
		t.Fatal(err)
	}
	if res.State.DMID != "" || host.State().DMAway != "" {
		t.Fatalf("got the role back: %+v", res.State)
	}
}

func TestRemovePlayer(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Bob")
	setDM(t, host, alice.State().SelfID, aliceRec, bobRec)

	if err := bob.RemovePlayer(alice.State().SelfID); err == nil {
		t.Fatal("a guest removed a player")
	}
	if err := host.RemovePlayer(alice.State().SelfID); err != nil {
		t.Fatal(err)
	}
	s := waitFor(t, func() (State, bool) { s := aliceRec.lastState(); return s, s.Ended != "" })
	if !strings.Contains(s.Ended, "removed you") {
		t.Errorf("Alice was told %q", s.Ended)
	}
	waitFor(t, func() (State, bool) { s := bobRec.lastState(); return s, len(s.Members) == 2 && s.DMID == "" })
	if _, err := alice.Join(st.Code, "Alice again"); err == nil || !strings.Contains(err.Error(), "removed you") {
		t.Errorf("rejoining after being removed: %v", err)
	}
	if err := host.RemovePlayer("nobody"); err != nil {
		t.Errorf("removing someone who already left: %v", err)
	}
}

func TestNewCodeDirect(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	testNewCode(t, RelaySettings{}, host, hostRec, st, "didn't accept that code")
}

func TestRelayNewCode(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			host := NewManager(rec.emit, cfg)
			st, err := host.Host("Host", ModeRelay)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Leave)
			testNewCode(t, cfg, host, rec, st, "code has changed")
		})
	}
}

func testNewCode(t *testing.T, cfg RelaySettings, host *Manager, hostRec *recorder, st State, refusal string) {
	alice, aliceRec, _ := joinWith(t, cfg, st.Code, "Alice")
	if err := alice.NewCode(); err == nil {
		t.Fatal("a guest changed the code")
	}
	if err := host.NewCode(); err != nil {
		t.Fatal(err)
	}
	code := host.State().Code
	if code == st.Code || hostRec.lastState().Code != code {
		t.Fatalf("code is %q, was %q", code, st.Code)
	}
	if _, err := NewManager(nil, cfg).Join(st.Code, "Mallory"); err == nil || !strings.Contains(err.Error(), refusal) {
		t.Errorf("joining with the old code: %v", err)
	}

	_, bobRec, _ := joinWith(t, cfg, code, "Bob")
	share(t, alice, "from alice", AudienceEveryone)
	bobRec.waitRolls(t, 1)
	share(t, host, "from host", AudienceEveryone)
	aliceRec.waitRolls(t, 1)
	if n := len(host.State().Members); n != 3 {
		t.Fatalf("%d players, want 3", n)
	}

	Shutdown(host)
	for _, rec := range []*recorder{aliceRec, bobRec} {
		waitFor(t, func() (State, bool) { s := rec.lastState(); return s, s.Ended != "" })
	}
	for _, c := range []string{st.Code, code} {
		if _, err := NewManager(nil, cfg).Join(c, "Late"); err == nil {
			t.Errorf("joined with %s after the session ended", c)
		}
	}
}
