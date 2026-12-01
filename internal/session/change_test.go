package session

import (
	"slices"
	"strings"
	"testing"

	"arii/internal/roller"
)

func withRef(r SharedRoll, ref string) SharedRoll {
	r.Ref = ref
	return r
}

func changed(t *testing.T, r SharedRoll, c roller.RollChange) SharedRoll {
	t.Helper()
	got, err := roller.NewHybridRoller(roller.NewEntropy()).ChangeRoll(roller.Roll{Request: r.Request, Response: r.Response}, c)
	if err != nil {
		t.Fatal(err)
	}
	r.Request, r.Response = got.Request, got.Response
	return r
}

func changeRoll(t *testing.T, m *Manager, r SharedRoll) {
	t.Helper()
	if err := m.ChangeRoll(r); err != nil {
		t.Fatal(err)
	}
}

// Every version of a roll this player has been sent.
func (r *recorder) versions(label string) []RollEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []RollEvent
	for _, ev := range r.rolls {
		if ev.Label == label {
			out = append(out, ev)
		}
	}
	return out
}

func waitVersions(t *testing.T, rec *recorder, label string, n int) []RollEvent {
	t.Helper()
	return waitFor(t, func() ([]RollEvent, bool) { v := rec.versions(label); return v, len(v) == n })
}

var (
	reroll  = roller.RollChange{Reroll: []int{0}}
	inspire = roller.RollChange{Add: []roller.DieGroup{{Count: 1, Sides: 8}}}
)

func TestChangingARoll(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	_, bobRec, _ := joinAs(t, st.Code, "Bob")

	for _, m := range []*Manager{alice, host} {
		label := "attack by " + m.State().Name
		r := withRef(d20Roll(t, label), "r1")
		if err := m.ShareRoll(r, AudienceEveryone, ""); err != nil {
			t.Fatal(err)
		}
		r2 := changed(t, r, reroll)
		r2.Label, r2.As = "something else", "Goblin"
		r2.Response.DrandRound = 99
		changeRoll(t, m, r2)
		r3 := changed(t, r2, inspire)
		changeRoll(t, m, r3)

		watching := []*recorder{bobRec, hostRec}
		if m == host {
			watching[1] = aliceRec
		}
		for _, rec := range watching {
			v := waitVersions(t, rec, label, 3)
			first, last := v[0], v[2]
			if first.Changed || !v[1].Changed || last.ID != first.ID || last.At != first.At || last.As != "" || last.Response.DrandRound != 0 {
				t.Errorf("%s: %+v", label, v)
			}
			die := last.Response.Dice[0]
			if !slices.Equal(die.Past, []uint64{first.Response.Dice[0].Value}) || !last.Request.Dice[1].Added || last.Response.Total != r3.Response.Total {
				t.Errorf("%s: the change isn't shown: %+v", label, last)
			}
		}
	}

	_, _, late := joinAs(t, st.Code, "Late")
	if len(late.History) != 2 || !late.History[0].Changed || len(late.History[0].Response.Dice) != 2 {
		t.Errorf("history has the old roll: %+v", late.History)
	}
}

func TestChangesTheHostRejects(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Bob")
	r := withRef(d20Roll(t, "save"), "r1")
	if err := alice.ShareRoll(r, AudienceEveryone, ""); err != nil {
		t.Fatal(err)
	}
	waitVersions(t, hostRec, "save", 1)

	changeRoll(t, bob, changed(t, r, reroll))
	bobRec.waitErr(t, errNoSuchRoll.Error())
	if err := host.ChangeRoll(changed(t, r, reroll)); err != errNoSuchRoll {
		t.Errorf("the host changed a player's roll: %v", err)
	}
	for _, ref := range []string{"", "r2"} {
		changeRoll(t, alice, withRef(changed(t, r, reroll), ref))
	}
	waitFor(t, func() (int, bool) { _, _, _, n := aliceRec.counts(); return n, n == 2 })

	better := withRef(initiative(20, 0), "r1")
	if r.Response.Total == 20 {
		better = withRef(initiative(19, 0), "r1")
	}
	changeRoll(t, alice, better)
	aliceRec.waitErr(t, "has to show the earlier results")
	better.Response.Total++
	if alice.ChangeRoll(better) == nil {
		t.Error("sent a roll that doesn't add up")
	}
	sendRaw(alice, "change", better)
	aliceRec.waitErr(t, "total should be")
	sendRaw(alice, "roll", withRef(d20Roll(t, "long"), strings.Repeat("x", maxLabelLen+1)))
	aliceRec.waitErr(t, errBadMessage.Error())

	settle(t, host, alice, hostRec, bobRec)
	if n := len(bobRec.versions("save")); n != 1 || len(bobRec.versions("long")) != 0 {
		t.Errorf("Bob got %d versions, want 1", n)
	}
}

func TestChangesStayPrivate(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	dm, dmRec, _ := joinAs(t, st.Code, "DM")
	_, bobRec, _ := joinAs(t, st.Code, "Bob")
	setDM(t, host, dm.State().SelfID, aliceRec, dmRec, bobRec)

	whisper := func(label string) SharedRoll {
		t.Helper()
		r := withRef(d20Roll(t, label), label)
		if err := alice.ShareRoll(r, AudienceDM, host.State().DMID); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := whisper("stealth")
	r = changed(t, r, reroll)
	changeRoll(t, alice, r)
	waitVersions(t, dmRec, "stealth", 2)

	setDM(t, host, host.State().SelfID, aliceRec, dmRec, bobRec)
	changeRoll(t, alice, changed(t, r, inspire))
	aliceRec.waitErr(t, errDMChanged.Error())

	r = whisper("to the host")
	changeRoll(t, alice, changed(t, r, inspire))
	waitVersions(t, hostRec, "to the host", 2)

	setDM(t, host, "", aliceRec, dmRec, bobRec)
	changeRoll(t, alice, changed(t, r, reroll))
	waitFor(t, func() (int, bool) { _, _, _, n := aliceRec.counts(); return n, n == 2 })

	settle(t, host, alice, hostRec, bobRec, dmRec)
	if n := len(dmRec.versions("stealth")); n != 2 {
		t.Errorf("the old DM got %d versions, want 2", n)
	}
	if len(hostRec.versions("stealth")) != 0 || len(hostRec.versions("to the host")) != 2 || len(dmRec.versions("to the host")) != 0 {
		t.Error("a change went to the wrong DM")
	}
	if len(bobRec.versions("stealth"))+len(bobRec.versions("to the host")) != 0 {
		t.Error("Bob saw a DM-only roll")
	}
}

func TestChangingARevealedRoll(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	_, bobRec, _ := joinAs(t, st.Code, "Bob")
	setDM(t, host, host.State().SelfID, hostRec, bobRec)

	r := changed(t, withRef(d20Roll(t, "ambush"), "r1"), reroll)
	if err := host.ChangeRoll(r); err != errNoSuchRoll {
		t.Errorf("changed a private roll at the table: %v", err)
	}
	if err := host.RevealRoll("r1", "", r); err != nil {
		t.Fatal(err)
	}
	changeRoll(t, host, changed(t, r, inspire))
	v := waitVersions(t, bobRec, "ambush", 2)
	if !v[1].Revealed || v[1].ID != v[0].ID || len(v[0].Response.Dice[0].Past) != 1 || len(v[1].Response.Dice) != 2 {
		t.Errorf("got %+v", v)
	}
}

func TestChangesWaitForAReconnect(t *testing.T) {
	_, hostRec, st := hostLoopback(t, "Host")
	alice, _, _ := joinAs(t, st.Code, "Alice")
	dropAndWait(t, alice)
	r := withRef(d20Roll(t, "away"), "r1")
	if err := alice.ShareRoll(r, AudienceEveryone, ""); err != nil {
		t.Fatal(err)
	}
	changeRoll(t, alice, changed(t, r, reroll))
	waitBack(t, alice)
	waitConfirmed(t, alice)
	v := waitVersions(t, hostRec, "away", 2)
	if v[0].ID != v[1].ID || len(v[1].Response.Dice[0].Past) != 1 {
		t.Errorf("got %+v", v)
	}
}

func TestChangingInitiative(t *testing.T) {
	host, hostRec, st := hostLoopback(t, "Host")
	setDM(t, host, host.State().SelfID, hostRec)
	alice, aliceRec, _ := joinAs(t, st.Code, "Alice")
	bob, bobRec, _ := joinAs(t, st.Code, "Bob")
	change(t, host, CombatChange{Op: CombatStart})

	send := func(m *Manager, rec *recorder, d20 int, ref string) SharedRoll {
		t.Helper()
		c := waitFor(t, func() (*Combat, bool) { c := m.State().Combat; return c, c != nil && len(c.Order) > 0 })
		r := withRef(initiative(d20, 2), ref)
		r.Label = initiativeLabel
		for _, x := range c.Order {
			if x.PlayerID == m.State().SelfID {
				if err := m.RollInitiative(c.ID, x.Try, r); err != nil {
					t.Fatal(err)
				}
			}
		}
		return r
	}
	a := send(alice, aliceRec, 5, "a1")
	send(bob, bobRec, 10, "b1")
	waitOrder(t, bob, "r0: Bob=12 Alice=7")
	change(t, host, CombatChange{Op: CombatBegin})
	waitOrder(t, alice, "r1: *Bob=12 Alice=7")

	a = changed(t, a, roller.RollChange{AddModifier: 9})
	changeRoll(t, alice, a)
	waitOrder(t, bob, "r1: Alice=16 *Bob=12")
	if v := waitVersions(t, bobRec, initiativeLabel, 2); !v[1].Changed {
		t.Errorf("Bob didn't see the change: %+v", v)
	}

	changeRoll(t, alice, changed(t, a, roller.RollChange{Add: []roller.DieGroup{{Count: 1, Sides: 20}}}))
	aliceRec.waitErr(t, "exactly one d20")

	// The DM's number wins over later changes.
	change(t, host, CombatChange{Op: CombatSet, ID: fighterID(t, host, "Alice"), Initiative: 3})
	waitOrder(t, alice, "r1: *Bob=12 Alice=3")
	changeRoll(t, alice, changed(t, a, roller.RollChange{AddModifier: 1}))
	waitVersions(t, bobRec, initiativeLabel, 3)
	waitOrder(t, host, "r1: *Bob=12 Alice=3")

	// So does a new attempt.
	change(t, host, CombatChange{Op: CombatReroll, ID: fighterID(t, host, "Alice")})
	waitOrder(t, alice, "r1: *Bob=12 Alice=?")
	changeRoll(t, alice, changed(t, changed(t, a, roller.RollChange{AddModifier: 1}), roller.RollChange{AddModifier: 1}))
	waitVersions(t, bobRec, initiativeLabel, 4)
	waitOrder(t, host, "r1: *Bob=12 Alice=?")
}
