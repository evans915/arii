package session

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"arii/internal/roller"
)

const (
	maxCombatants   = 100
	initiativeLabel = "Initiative"
)

type Combat struct {
	ID    string      `json:"id"`
	Round int         `json:"round"`
	Turn  string      `json:"turn"`
	Order []Combatant `json:"order"`
}

type Combatant struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PlayerID   string `json:"playerId,omitempty"`
	Ready      bool   `json:"ready"`
	Initiative *int   `json:"initiative"`
	Hidden     bool   `json:"hidden,omitempty"`
	Away       bool   `json:"away,omitempty"`
	Try        int    `json:"try"`
}

type CombatOp string

const (
	CombatStart    CombatOp = "start"
	CombatBegin    CombatOp = "begin"
	CombatAdd      CombatOp = "add"
	CombatSet      CombatOp = "set"
	CombatReroll   CombatOp = "reroll"
	CombatHide     CombatOp = "hide"
	CombatMove     CombatOp = "move"
	CombatRemove   CombatOp = "remove"
	CombatNext     CombatOp = "next"
	CombatPrevious CombatOp = "previous"
	CombatEnd      CombatOp = "end"
)

type CombatChange struct {
	Op         CombatOp       `json:"op"`
	Combat     string         `json:"combat,omitempty"`
	ID         string         `json:"id,omitempty"`
	Round      int            `json:"round,omitempty"`
	Add        []NewCombatant `json:"add,omitempty"`
	Initiative int            `json:"initiative,omitempty"`
	Hidden     bool           `json:"hidden,omitempty"`
	By         int            `json:"by,omitempty"`
}

type NewCombatant struct {
	Name       string `json:"name"`
	Initiative int    `json:"initiative"`
	Bonus      int    `json:"bonus"`
	Hidden     bool   `json:"hidden,omitempty"`
}

type initiativeMsg struct {
	SharedRoll
	Combat string `json:"combat"`
	Try    int    `json:"try"`
}

var (
	errCombatOver   = errors.New("that combat is over")
	errNotInCombat  = errors.New("they're not in this combat any more")
	errOldHost      = errors.New("the host needs to update arii before you can use combat")
	errTooManyFight = fmt.Errorf("at most %d combatants", maxCombatants)
)

type fight struct {
	id    string
	round int
	turn  string
	order []*fighter
	out   map[string]bool
}

type fighter struct {
	id, name, playerID string
	ready, hidden      bool
	initiative, bonus  int
	try                int
}

func (m *Manager) ChangeCombat(change CombatChange) error {
	return m.do(newEnvelope("combat", change))
}

func (m *Manager) RollInitiative(combatID string, try int, roll SharedRoll) error {
	return m.do(newEnvelope("initiative", initiativeMsg{SharedRoll: roll, Combat: combatID, Try: try}))
}

func checkInitiative(msg initiativeMsg) error {
	if err := checkRoll(msg.SharedRoll); err != nil {
		return err
	}
	return checkInitiativeDice(msg.Response.Dice)
}

func checkInitiativeDice(dice []roller.DieResult) error {
	d20s := 0
	for _, d := range dice {
		if d.Sides == 20 && !d.Dropped && !d.Subtract {
			d20s++
		}
	}
	if d20s != 1 {
		return errors.New("an initiative roll needs exactly one d20 that counts")
	}
	return nil
}

func (m *Manager) initiativeLocked(from player, msg initiativeMsg) error {
	f := m.fight
	if f == nil || f.id != msg.Combat {
		return errCombatOver
	}
	c := f.player(from.id)
	if c == nil {
		return errors.New("you're not in this combat")
	}
	// A delayed roll can't count for a later attempt.
	if c.ready || c.try != msg.Try {
		return errors.New("your initiative is already set")
	}
	msg.SharedRoll.Label = initiativeLabel
	msg.SharedRoll.As = ""
	m.showEveryoneLocked(from, pastRoll{
		RollEvent: m.stampLocked(from, msg.SharedRoll), ref: msg.Ref, combat: msg.Combat, try: msg.Try,
	})
	c.bonus = msg.Request.Modifier
	f.place(c, msg.Response.Total)
	m.combatChangedLocked()
	return nil
}

func (m *Manager) changeInitiativeLocked(r pastRoll, before int) {
	f := m.fight
	if f == nil || r.combat != f.id || r.Response.Total == before {
		return
	}
	// Keep any change the DM has made since the roll.
	c := f.player(r.PlayerID)
	if c == nil || !c.ready || c.try != r.try || c.initiative != before {
		return
	}
	f.place(c, r.Response.Total)
	m.combatChangedLocked()
}

func checkCombatChange(ch CombatChange) error {
	if len(ch.Add) > maxCombatants {
		return errTooManyFight
	}
	numbers := []int{ch.Initiative}
	for _, n := range ch.Add {
		if cleanText(n.Name, maxNameLen) == "" {
			return errors.New("give them a name")
		}
		numbers = append(numbers, n.Initiative, n.Bonus)
	}
	for _, n := range numbers {
		if n > roller.MaxModifier || n < -roller.MaxModifier {
			return fmt.Errorf("initiative must be within ±%d", roller.MaxModifier)
		}
	}
	return nil
}

func (m *Manager) changeCombatLocked(from player, ch CombatChange) error {
	f := m.fight
	isDM := m.isDMLocked(from.id)
	if ch.Op == CombatStart {
		if !isDM {
			return errNotDM
		}
		if f == nil {
			m.fight = &fight{id: newID(), out: map[string]bool{}}
			m.combatChangedLocked()
		}
		return nil
	}

	if f == nil || f.id != ch.Combat {
		return errCombatOver
	}
	c := f.find(ch.ID)
	switch {
	case isDM:
	case ch.Op == CombatNext && c != nil && c.playerID == from.id:
	case ch.Op == CombatEnd && m.dm == nil && from.id == m.selfID:
	default:
		return errNotDM
	}

	switch ch.Op {
	case CombatBegin, CombatAdd, CombatEnd, CombatNext, CombatPrevious:
	default:
		if c == nil {
			return errNotInCombat
		}
	}

	switch ch.Op {
	case CombatBegin:
		if err := f.begin(); err != nil {
			return err
		}
	case CombatAdd:
		if len(f.order)+len(ch.Add) > maxCombatants {
			return errTooManyFight
		}
		for _, n := range ch.Add {
			f.place(&fighter{id: newID(), name: cleanText(n.Name, maxNameLen), bonus: n.Bonus, hidden: n.Hidden}, n.Initiative)
		}
	case CombatSet:
		f.place(c, ch.Initiative)
	case CombatReroll:
		if c.playerID == "" {
			return errors.New("only players can be asked to roll again")
		}
		c.try++
		f.unplace(c)
	case CombatHide:
		if c.playerID != "" {
			return errors.New("players can't be hidden")
		}
		c.hidden = ch.Hidden
	case CombatMove:
		f.move(c, ch.By)
	case CombatRemove:
		f.remove(c)
	case CombatNext, CombatPrevious:
		// That turn is already over. Without this, a double click skips someone.
		if f.round == 0 || f.turn != ch.ID || f.round != ch.Round {
			return nil
		}
		if ch.Op == CombatNext {
			f.next()
		} else {
			f.previous()
		}
	case CombatEnd:
		m.fight = nil
	default:
		return errBadMessage
	}
	m.combatChangedLocked()
	return nil
}

func (f *fight) find(id string) *fighter {
	for _, c := range f.order {
		if id != "" && c.id == id {
			return c
		}
	}
	return nil
}

func (f *fight) player(playerID string) *fighter {
	for _, c := range f.order {
		if playerID != "" && c.playerID == playerID {
			return c
		}
	}
	return nil
}

func (f *fight) ready() []*fighter {
	if i := slices.IndexFunc(f.order, func(c *fighter) bool { return !c.ready }); i >= 0 {
		return f.order[:i]
	}
	return f.order
}

func (f *fight) begin() error {
	if f.round > 0 {
		return nil
	}
	ready := f.ready()
	if len(f.order) == 0 {
		return errors.New("add someone to the combat first")
	}
	if len(ready) < len(f.order) {
		var names []string
		for _, c := range f.order[len(ready):] {
			names = append(names, c.name)
		}
		return errors.New("still waiting for initiative from " + strings.Join(names, ", "))
	}
	f.round, f.turn = 1, ready[0].id
	return nil
}

// Inserts instead of sorting, to keep the DM's changes to the order.
func (f *fight) place(c *fighter, initiative int) {
	f.order = slices.DeleteFunc(f.order, func(x *fighter) bool { return x == c })
	c.ready, c.initiative = true, initiative
	i := slices.IndexFunc(f.order, func(x *fighter) bool {
		return !x.ready || x.initiative < initiative || (x.initiative == initiative && x.bonus < c.bonus)
	})
	if i < 0 {
		i = len(f.order)
	}
	f.order = slices.Insert(f.order, i, c)
	if f.round > 0 && f.turn == "" {
		f.turn = c.id
	}
}

func (f *fight) unplace(c *fighter) {
	f.remove(c)
	c.ready, c.initiative, c.bonus = false, 0, 0
	f.order = append(f.order, c)
	if c.playerID != "" {
		delete(f.out, c.playerID)
	}
}

func (f *fight) remove(c *fighter) {
	if f.turn == c.id {
		if len(f.ready()) > 1 {
			f.next()
		} else {
			f.turn = ""
		}
	}
	f.order = slices.DeleteFunc(f.order, func(x *fighter) bool { return x == c })
	if c.playerID != "" {
		f.out[c.playerID] = true
	}
}

func (f *fight) move(c *fighter, by int) {
	if !c.ready {
		return
	}
	last := len(f.ready()) - 1
	i := slices.Index(f.order, c)
	to := min(max(i+min(max(by, -maxCombatants), maxCombatants), 0), last)
	f.order = slices.Insert(slices.Delete(f.order, i, i+1), to, c)
}

func (f *fight) next() { f.step(1) }

func (f *fight) previous() {
	if f.round > 1 || (len(f.order) > 0 && f.order[0].id != f.turn) {
		f.step(-1)
	}
}

func (f *fight) step(by int) {
	ready := f.ready()
	i := slices.IndexFunc(ready, func(c *fighter) bool { return c.id == f.turn })
	if i < 0 {
		return
	}
	switch i += by; {
	case i >= len(ready):
		i = 0
		f.round++
	case i < 0:
		i = len(ready) - 1
		f.round--
	}
	f.turn = ready[i].id
}

func (m *Manager) syncFightLocked() {
	f := m.fight
	if f == nil {
		return
	}
	for _, p := range m.membersLocked() {
		c := f.player(p.ID)
		switch {
		case c != nil && p.DM && !c.ready:
			f.remove(c)
			delete(f.out, p.ID)
		case c != nil:
			c.name = p.Name
		case p.Combat && !p.DM && !f.out[p.ID] && len(f.order) < maxCombatants:
			f.order = append(f.order, &fighter{id: newID(), name: p.Name, playerID: p.ID, try: 1})
		}
	}
}

// Filter here and not in the UI. Players must never be sent hidden combatants.
func (m *Manager) combatForLocked(viewerID string) *Combat {
	f := m.fight
	if f == nil {
		return nil
	}
	isDM := m.isDMLocked(viewerID)
	view := &Combat{ID: f.id, Round: f.round, Order: []Combatant{}}
	for _, c := range f.order {
		if c.hidden && !isDM {
			continue
		}
		if c.id == f.turn {
			view.Turn = c.id
		}
		seen := Combatant{
			ID: c.id, Name: c.name, PlayerID: c.playerID, Ready: c.ready, Hidden: c.hidden, Try: c.try,
			Away: c.playerID != "" && c.playerID != m.selfID && m.guests[c.playerID] == nil,
		}
		if c.ready && (isDM || c.playerID != "") {
			initiative := c.initiative
			seen.Initiative = &initiative
		}
		view.Order = append(view.Order, seen)
	}
	return view
}

func (m *Manager) combatChangedLocked() {
	m.syncFightLocked()
	m.sendCombatLocked()
	m.emitStateLocked()
}

func (m *Manager) sendCombatLocked() {
	for id, g := range m.guests {
		if g.combat {
			g.send(newEnvelope("combat", m.combatForLocked(id)))
		}
	}
}

func hostHasCombat(members []Member) bool {
	return slices.ContainsFunc(members, func(p Member) bool { return p.Host && p.Combat })
}
