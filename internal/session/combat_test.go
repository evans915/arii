package session

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"arii/internal/roller"
)

func order(c *Combat) string {
	if c == nil {
		return "none"
	}
	s := fmt.Sprintf("r%d:", c.Round)
	for _, x := range c.Order {
		s += " "
		if x.ID == c.Turn {
			s += "*"
		}
		s += x.Name + "="
		switch {
		case !x.Ready:
			s += "?"
		case x.Initiative == nil:
			s += "-"
		default:
			s += fmt.Sprint(*x.Initiative)
		}
	}
	return s
}

func waitOrder(t *testing.T, m *Manager, want string) *Combat {
	t.Helper()
	var last *Combat
	waitFor(t, func() (string, bool) {
		last = m.State().Combat
		got := order(last)
		return got, got == want
	})
	return last
}

func change(t *testing.T, m *Manager, ch CombatChange) {
	t.Helper()
	if c := m.State().Combat; c != nil && ch.Combat == "" {
		ch.Combat = c.ID
	}
	if err := m.ChangeCombat(ch); err != nil {
		t.Fatalf("%s: %v", ch.Op, err)
	}
}

func fighterID(t *testing.T, m *Manager, name string) string {
	t.Helper()
	for _, x := range m.State().Combat.Order {
		if x.Name == name {
			return x.ID
		}
	}
	t.Fatalf("%s isn't in %s", name, order(m.State().Combat))
	return ""
}

func initiative(d20, bonus int) SharedRoll {
	return SharedRoll{
		Request:  roller.RollRequest{Dice: []roller.DieGroup{{Count: 1, Sides: 20}}, Modifier: bonus, KeepMode: roller.KeepAll},
		Response: roller.RollResponse{Total: d20 + bonus, Modifier: bonus, Dice: []roller.DieResult{{Sides: 20, Value: uint64(d20)}}},
	}
}

func rollFor(t *testing.T, m *Manager, d20, bonus int) {
	t.Helper()
	c := waitFor(t, func() (*Combat, bool) { c := m.State().Combat; return c, c != nil })
	for _, x := range c.Order {
		if x.PlayerID == m.State().SelfID {
			if err := m.RollInitiative(c.ID, x.Try, initiative(d20, bonus)); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("not in %s", order(c))
}

func endTurn(t *testing.T, m *Manager) {
	t.Helper()
	c := m.State().Combat
	change(t, m, CombatChange{Op: CombatNext, ID: c.Turn, Round: c.Round})
}

func TestCombat(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, dm.State().SelfID, dmRec, aliceRec)

	change(t, dm, CombatChange{Op: CombatStart})
	waitOrder(t, dm, "r0: Host=? Alice=?")
	waitOrder(t, alice, "r0: Host=? Alice=?")

	change(t, dm, CombatChange{Op: CombatBegin})
	dmRec.waitErr(t, "still waiting for initiative from Host, Alice")

	rollFor(t, host, 10, 2)
	rollFor(t, alice, 8, 4)
	waitOrder(t, dm, "r0: Alice=12 Host=12")
	for who, rec := range map[string]*recorder{"host": hostRec, "Alice": aliceRec, "DM": dmRec} {
		want := 1
		if who == "DM" {
			want = 2
		}
		waitFor(t, func() ([]string, bool) { l := rec.labels(); return l, count(l, initiativeLabel) == want })
	}

	change(t, dm, CombatChange{Op: CombatAdd, Add: []NewCombatant{
		{Name: "Goblin", Initiative: 15}, {Name: "Assassin", Initiative: 13, Hidden: true}, {Name: "Ooze", Initiative: 2},
	}})
	waitOrder(t, dm, "r0: Goblin=15 Assassin=13 Alice=12 Host=12 Ooze=2")
	change(t, dm, CombatChange{Op: CombatBegin})
	waitOrder(t, dm, "r1: *Goblin=15 Assassin=13 Alice=12 Host=12 Ooze=2")
	waitOrder(t, alice, "r1: *Goblin=- Alice=12 Host=12 Ooze=-")
	waitOrder(t, host, "r1: *Goblin=- Alice=12 Host=12 Ooze=-")

	endTurn(t, dm)
	waitOrder(t, alice, "r1: Goblin=- Alice=12 Host=12 Ooze=-")
	endTurn(t, dm)
	waitOrder(t, alice, "r1: Goblin=- *Alice=12 Host=12 Ooze=-")
	endTurn(t, alice)
	waitOrder(t, host, "r1: Goblin=- Alice=12 *Host=12 Ooze=-")
	endTurn(t, host)
	waitOrder(t, dm, "r1: Goblin=15 Assassin=13 Alice=12 Host=12 *Ooze=2")

	change(t, dm, CombatChange{Op: CombatAdd, Add: []NewCombatant{{Name: "Dragon", Initiative: 20}}})
	waitOrder(t, dm, "r1: Dragon=20 Goblin=15 Assassin=13 Alice=12 Host=12 *Ooze=2")
	endTurn(t, dm)
	waitOrder(t, dm, "r2: *Dragon=20 Goblin=15 Assassin=13 Alice=12 Host=12 Ooze=2")
	c := dm.State().Combat
	change(t, dm, CombatChange{Op: CombatPrevious, ID: c.Turn, Round: c.Round})
	waitOrder(t, dm, "r1: Dragon=20 Goblin=15 Assassin=13 Alice=12 Host=12 *Ooze=2")

	change(t, dm, CombatChange{Op: CombatHide, ID: fighterID(t, dm, "Assassin"), Hidden: false})
	waitOrder(t, alice, "r1: Dragon=- Goblin=- Assassin=- Alice=12 Host=12 *Ooze=-")

	change(t, dm, CombatChange{Op: CombatEnd})
	for _, m := range []*Manager{host, dm, alice} {
		waitOrder(t, m, "none")
	}
}

func TestHiddenCombatantsAreNeverSent(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Bob")
	setDM(t, host, alice.State().SelfID, aliceRec, bobRec)
	change(t, alice, CombatChange{Op: CombatStart})
	waitOrder(t, alice, "r0: Host=? Bob=?")
	change(t, alice, CombatChange{Op: CombatAdd, Add: []NewCombatant{
		{Name: "Secret", Initiative: 4321, Hidden: true}, {Name: "Guard", Initiative: 8765},
	}})
	waitOrder(t, alice, "r0: Guard=8765 Secret=4321 Host=? Bob=?")
	rollFor(t, bob, 10, 0)
	rollFor(t, host, 9, 0)
	waitOrder(t, alice, "r0: Guard=8765 Secret=4321 Bob=10 Host=9")
	change(t, alice, CombatChange{Op: CombatBegin})
	waitOrder(t, bob, "r1: *Guard=- Bob=10 Host=9")

	check := func(who string, v any) {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"Secret", "4321", "8765"} {
			if strings.Contains(string(b), secret) {
				t.Errorf("%s got %s: %s", who, secret, b)
			}
		}
	}
	endTurn(t, alice)
	waitOrder(t, alice, "r1: Guard=8765 *Secret=4321 Bob=10 Host=9")
	waitOrder(t, bob, "r1: Guard=- Bob=10 Host=9")
	check("host UI", host.State())
	check("new player", first(joinAs(t, st.Code, "Carol")).State())
	for who, rec := range map[string]*recorder{"Bob": bobRec} {
		rec.mu.Lock()
		check(who, rec.states)
		rec.mu.Unlock()
	}
	host.mu.Lock()
	check("what's sent to Bob", host.combatForLocked(bob.selfID))
	host.mu.Unlock()

	setDM(t, host, bob.State().SelfID, aliceRec, bobRec)
	waitOrder(t, bob, "r1: Guard=8765 *Secret=4321 Bob=10 Host=9 Carol=? Alice=?")
	waitOrder(t, alice, "r1: Guard=- Bob=10 Host=9 Carol=? Alice=?")
	check("former DM", alice.State())
}

func first[A, B, C any](a A, _ B, _ C) A { return a }

func TestOnlyTheDMRunsCombat(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Bob")

	if err := host.ChangeCombat(CombatChange{Op: CombatStart}); err != errNotDM {
		t.Errorf("started without a DM: %v", err)
	}
	setDM(t, host, host.State().SelfID, aliceRec, bobRec)
	change(t, host, CombatChange{Op: CombatStart})
	id := host.State().Combat.ID
	change(t, host, CombatChange{Op: CombatStart})
	if got := host.State().Combat.ID; got != id {
		t.Fatal("starting twice replaced the combat")
	}
	waitOrder(t, alice, "r0: Alice=? Bob=?")
	rollFor(t, alice, 15, 0)
	rollFor(t, bob, 10, 0)
	waitOrder(t, host, "r0: Alice=15 Bob=10")
	change(t, host, CombatChange{Op: CombatBegin})
	waitOrder(t, bob, "r1: *Alice=15 Bob=10")

	aliceIs, bobIs := fighterID(t, host, "Alice"), fighterID(t, host, "Bob")
	for i, ch := range []CombatChange{
		{Op: CombatStart}, {Op: CombatBegin}, {Op: CombatEnd},
		{Op: CombatAdd, Add: []NewCombatant{{Name: "Fake"}}},
		{Op: CombatSet, ID: bobIs, Initiative: 99}, {Op: CombatReroll, ID: bobIs}, {Op: CombatHide, ID: bobIs, Hidden: true},
		{Op: CombatMove, ID: bobIs, By: -1}, {Op: CombatRemove, ID: aliceIs},
		{Op: CombatNext, ID: aliceIs, Round: 1}, {Op: CombatPrevious, ID: bobIs, Round: 1},
		{Op: "nonsense", ID: bobIs},
	} {
		ch.Combat = id
		sendRaw(bob, "combat", ch)
		waitFor(t, func() (int, bool) { _, _, _, n := bobRec.counts(); return n, n == i+1 })
	}
	if got := order(host.State().Combat); got != "r1: *Alice=15 Bob=10" {
		t.Errorf("a player changed it to %s", got)
	}

	for name, ch := range map[string]CombatChange{
		"no name":      {Op: CombatAdd, Add: []NewCombatant{{Name: "  "}}},
		"too many":     {Op: CombatAdd, Add: make([]NewCombatant, maxCombatants+1)},
		"over limit":   {Op: CombatAdd, Add: slices.Repeat([]NewCombatant{{Name: "Rat"}}, maxCombatants)},
		"huge number":  {Op: CombatSet, ID: bobIs, Initiative: roller.MaxModifier + 1},
		"hide player":  {Op: CombatHide, ID: bobIs, Hidden: true},
		"nobody":       {Op: CombatRemove, ID: "nobody"},
		"no ID":        {Op: CombatRemove},
		"other combat": {Op: CombatEnd, Combat: "another"},
		"nonsense":     {Op: "nonsense", ID: bobIs},
	} {
		if ch.Combat == "" {
			ch.Combat = id
		}
		if err := host.ChangeCombat(ch); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	setDM(t, host, "", aliceRec, bobRec)
	if err := host.ChangeCombat(CombatChange{Op: CombatBegin, Combat: id}); err != errNotDM {
		t.Errorf("the host ran it without being the DM: %v", err)
	}
	change(t, host, CombatChange{Op: CombatEnd})
	waitOrder(t, bob, "none")
}

func TestEndingATurnTwice(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, host.State().SelfID, aliceRec)
	change(t, host, CombatChange{Op: CombatStart})
	rollFor(t, alice, 20, 0)
	waitOrder(t, host, "r0: Alice=20")
	change(t, host, CombatChange{Op: CombatAdd, Add: []NewCombatant{{Name: "A", Initiative: 10}, {Name: "B", Initiative: 5}}})
	change(t, host, CombatChange{Op: CombatBegin})
	c := waitOrder(t, alice, "r1: *Alice=20 A=- B=-")

	same := CombatChange{Op: CombatNext, Combat: c.ID, ID: c.Turn, Round: c.Round}
	change(t, host, same)
	change(t, host, same)
	change(t, alice, same)
	waitConfirmed(t, alice)
	waitOrder(t, host, "r1: Alice=20 *A=10 B=5")
	same.Op = CombatPrevious
	change(t, host, same)
	waitOrder(t, host, "r1: Alice=20 *A=10 B=5")

	for _, name := range []string{"A", "B"} {
		change(t, host, CombatChange{Op: CombatRemove, ID: fighterID(t, host, name)})
	}
	c = waitOrder(t, host, "r2: *Alice=20")
	same = CombatChange{Op: CombatNext, Combat: c.ID, ID: c.Turn, Round: c.Round}
	change(t, host, same)
	change(t, host, same)
	waitOrder(t, host, "r3: *Alice=20")
}

func TestInitiativeRollsOnlyCountOnce(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	outsider, outsiderRec, _ := joinAs(t, st.Code, "Out")
	setDM(t, host, host.State().SelfID, aliceRec, outsiderRec)
	change(t, host, CombatChange{Op: CombatStart})
	change(t, host, CombatChange{Op: CombatRemove, ID: fighterID(t, host, "Out")})
	old := waitOrder(t, alice, "r0: Alice=?")

	send := func(m *Manager, combat string, try int, r SharedRoll) {
		t.Helper()
		if err := m.RollInitiative(combat, try, r); err != nil {
			t.Fatal(err)
		}
		waitConfirmed(t, m)
	}
	for name, r := range map[string]SharedRoll{
		"2d6": {Request: roller.RollRequest{Dice: []roller.DieGroup{{Count: 2, Sides: 6}}, KeepMode: roller.KeepAll},
			Response: roller.RollResponse{Total: 12, Dice: []roller.DieResult{{Sides: 6, Value: 6}, {Sides: 6, Value: 6}}}},
		"2d20": {Request: roller.RollRequest{Dice: []roller.DieGroup{{Count: 2, Sides: 20}}, KeepMode: roller.KeepAll},
			Response: roller.RollResponse{Total: 40, Dice: []roller.DieResult{{Sides: 20, Value: 20}, {Sides: 20, Value: 20}}}},
		"wrong total": {Request: initiative(1, 0).Request, Response: initiative(20, 0).Response},
	} {
		if name == "wrong total" {
			r.Response.Total = 99
		}
		if err := alice.RollInitiative(old.ID, 1, r); err == nil {
			t.Errorf("%s was sent", name)
		}
	}
	send(outsider, old.ID, 1, initiative(20, 0))
	outsiderRec.waitErr(t, "not in this combat")

	send(alice, old.ID, 1, initiative(5, 0))
	send(alice, old.ID, 1, initiative(20, 0))
	waitOrder(t, host, "r0: Alice=5")
	aliceRec.waitErr(t, "already set")

	change(t, host, CombatChange{Op: CombatReroll, ID: fighterID(t, host, "Alice")})
	again := waitOrder(t, alice, "r0: Alice=?")
	if again.Order[0].Try != 2 {
		t.Fatalf("try = %d, want 2", again.Order[0].Try)
	}
	send(alice, old.ID, 1, initiative(19, 0))
	waitOrder(t, host, "r0: Alice=?")
	send(alice, old.ID, 2, initiative(7, 0))
	waitOrder(t, host, "r0: Alice=7")

	change(t, host, CombatChange{Op: CombatEnd})
	change(t, host, CombatChange{Op: CombatStart})
	waitFor(t, func() (string, bool) { c := alice.State().Combat; s := order(c); return s, c != nil && c.ID != old.ID })
	send(alice, old.ID, 1, initiative(20, 0))
	aliceRec.waitErr(t, errCombatOver.Error())
	if got := order(host.State().Combat); got != "r0: Alice=? Out=?" {
		t.Errorf("new combat is %s", got)
	}
}

func TestCombatAndReconnecting(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, dm.State().SelfID, dmRec, aliceRec)
	change(t, dm, CombatChange{Op: CombatStart})
	rollFor(t, host, 10, 0)
	waitOrder(t, alice, "r0: Host=10 Alice=?")

	dropAndWait(t, alice)
	waitFor(t, func() (bool, bool) {
		c := dm.State().Combat
		away := len(c.Order) == 2 && c.Order[1].Away
		return away, away
	})
	rollFor(t, alice, 18, 0)
	waitBack(t, alice)
	waitOrder(t, alice, "r0: Alice=18 Host=10")
	waitConfirmed(t, alice)
	if n := count(hostRec.labels(), initiativeLabel); n != 1 {
		t.Errorf("the host saw Alice's roll %d times", n)
	}

	change(t, dm, CombatChange{Op: CombatBegin})
	c := waitOrder(t, alice, "r1: *Alice=18 Host=10")
	dropAndWait(t, alice)
	if err := alice.ChangeCombat(CombatChange{Op: CombatNext, Combat: c.ID, ID: c.Turn, Round: 1}); err != errReconnecting {
		t.Errorf("ended a turn while reconnecting: %v", err)
	}
	waitBack(t, alice)

	change(t, dm, CombatChange{Op: CombatAdd, Add: []NewCombatant{{Name: "Ghost", Initiative: 12, Hidden: true}}})
	waitOrder(t, dm, "r1: *Alice=18 Ghost=12 Host=10")
	dropAndWait(t, dm)
	endTurn(t, alice)
	waitBack(t, dm)
	waitOrder(t, dm, "r1: Alice=18 *Ghost=12 Host=10")

	change(t, dm, CombatChange{Op: CombatRemove, ID: fighterID(t, dm, "Alice")})
	waitOrder(t, alice, "r1: Host=10")
	dropAndWait(t, alice)
	waitBack(t, alice)
	waitOrder(t, dm, "r1: *Ghost=12 Host=10")
}

func TestPlayersJoiningAndLeavingCombat(t *testing.T) {
	host, _, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	setDM(t, host, host.State().SelfID, aliceRec)
	change(t, host, CombatChange{Op: CombatStart})
	rollFor(t, alice, 10, 0)
	waitOrder(t, host, "r0: Alice=10")
	change(t, host, CombatChange{Op: CombatBegin})

	late, _, _ := joinAs(t, st.Code, "Late")
	waitOrder(t, late, "r1: *Alice=10 Late=?")
	endTurn(t, host)
	waitOrder(t, host, "r2: *Alice=10 Late=?")
	rollFor(t, late, 15, 0)
	waitOrder(t, host, "r2: Late=15 *Alice=10")

	joinOld(t, st.Code, "Old")
	waitFor(t, func() (int, bool) { n := len(host.State().Members); return n, n == 4 })
	waitOrder(t, host, "r2: Late=15 *Alice=10")

	if err := host.RemovePlayer(alice.State().SelfID); err != nil {
		t.Fatal(err)
	}
	waitOrder(t, late, "r3: *Late=15")

	bob, bobRec, _ := joinAs(t, st.Code, "Bob")
	waitOrder(t, bob, "r3: *Late=15 Bob=?")
	setDM(t, host, bob.State().SelfID, bobRec)
	waitOrder(t, bob, "r3: *Late=15 Host=?")
	if err := bob.SetDM(""); err != nil {
		t.Fatal(err)
	}
	waitOrder(t, bob, "r3: *Late=15 Host=? Bob=?")
}

func TestCombatNeedsAnUpdatedHost(t *testing.T) {
	m := NewManager(nil, RelaySettings{})
	m.role = RoleGuest
	m.members = []Member{{ID: "host", Host: true, DMMode: true}, {ID: "me", DM: true, DMMode: true, Combat: true}}
	m.selfID = "me"
	if err := m.ChangeCombat(CombatChange{Op: CombatStart}); err != errOldHost {
		t.Errorf("starting combat: %v", err)
	}
	if err := m.RollInitiative("x", 1, initiative(10, 0)); err != errOldHost {
		t.Errorf("rolling initiative: %v", err)
	}
}

func TestFightOrder(t *testing.T) {
	f := &fight{id: "f", out: map[string]bool{}}
	add := func(name string, initiative, bonus int) *fighter {
		c := &fighter{id: name, name: name, bonus: bonus}
		f.place(c, initiative)
		return c
	}
	check := func(want string) {
		t.Helper()
		got := fmt.Sprintf("r%d:", f.round)
		for _, c := range f.order {
			got += " "
			if c.id == f.turn {
				got += "*"
			}
			got += c.name
		}
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if f.begin() == nil {
		t.Fatal("began with nobody")
	}
	a, b, c := add("a", 10, 0), add("b", 10, 3), add("c", -2, 0)
	d := add("d", 10, 3)
	check("r0: b d a c")
	f.previous()
	if err := f.begin(); err != nil {
		t.Fatal(err)
	}
	f.previous()
	check("r1: *b d a c")

	f.move(a, -1)
	check("r1: *b a d c")
	f.move(b, 100)
	check("r1: a d c *b")
	add("e", 15, 0)
	check("r1: e a d c *b")
	f.next()
	check("r2: *e a d c b")
	f.previous()
	check("r1: e a d c *b")
	f.place(c, 30)
	check("r1: c e a d *b")

	f.remove(b)
	check("r2: *c e a d")
	f.remove(d)
	check("r2: *c e a")
	f.unplace(c)
	check("r2: *e a c")
	f.move(c, -1)
	check("r2: *e a c")
	f.next()
	f.next()
	check("r3: *e a c")
	f.remove(a)
	f.remove(f.find("e"))
	check("r3: c")
	f.place(c, 5)
	check("r3: *c")
	f.remove(c)
	check("r3:")
	f.next()
	f.previous()
	check("r3:")
	add("z", 1, 0)
	check("r3: *z")
}
