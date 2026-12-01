package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"arii/internal/roller"
)

type Audience string

const (
	AudienceEveryone Audience = "everyone"
	AudienceDM       Audience = "dm"
	AudienceBlind    Audience = "blind"
)

var (
	errNoSession  = errors.New("you're not in a session")
	errNoDM       = errors.New("there's no DM right now")
	errDMChanged  = errors.New("the DM has changed, so that wasn't sent to them")
	errNotDM      = errors.New("only the DM can do that")
	errNotHost    = errors.New("only the host can do that")
	errBadMessage = errors.New("the host couldn't read that message")
	errNoSuchRoll = errors.New("the host doesn't have that roll any more, so nobody else can see the change")
)

type SharedRoll struct {
	Label    string              `json:"label"`
	Request  roller.RollRequest  `json:"request"`
	Response roller.RollResponse `json:"response"`
	As       string              `json:"as,omitempty"`

	// Lets the player change this roll later.
	Ref string `json:"ref,omitempty"`
}

type RollEvent struct {
	ID       string              `json:"id"`
	PlayerID string              `json:"playerId"`
	Player   string              `json:"player"`
	At       int64               `json:"at"`
	Label    string              `json:"label"`
	Request  roller.RollRequest  `json:"request"`
	Response roller.RollResponse `json:"response"`

	Audience Audience `json:"audience,omitempty"`
	DM       bool     `json:"dm,omitempty"`
	As       string   `json:"as,omitempty"`
	For      string   `json:"for,omitempty"`
	Revealed bool     `json:"revealed,omitempty"`
	Changed  bool     `json:"changed,omitempty"`
}

type BlindRequest struct {
	ID      string             `json:"id"`
	Player  string             `json:"player"`
	Label   string             `json:"label"`
	Request roller.RollRequest `json:"request"`
}

type RollAsk struct {
	ID       string             `json:"id"`
	From     string             `json:"from"`
	Label    string             `json:"label"`
	Request  roller.RollRequest `json:"request"`
	Audience Audience           `json:"audience"`
}

type revealMsg struct {
	SharedRoll
	ID  string `json:"id"`
	For string `json:"for,omitempty"`
}
type askMsg struct {
	RollAsk
	To []string `json:"to"`
}

type player struct{ id, name, key string }

type dmSeat struct{ id, name, key string }

type pastRoll struct {
	RollEvent
	ref      string
	owner    string
	reader   string
	readerID string
	size     int

	// For initiative rolls
	combat string
	try    int
}

func (m *Manager) ShareRoll(roll SharedRoll, audience Audience, dm string) error {
	if err := roller.CheckResult(roll.Request, roll.Response); err != nil {
		return fmt.Errorf("not sharing an inconsistent roll: %w", err)
	}
	var err error
	switch audience {
	case AudienceEveryone:
		err = m.do(newEnvelope("roll", roll))
	case AudienceDM:
		if dm == "" {
			return errNoDM
		}
		env := newEnvelope("whisper", roll)
		env.DM = dm
		err = m.do(env)
	default:
		return fmt.Errorf("can't share a roll with %q", audience)
	}
	if errors.Is(err, errNoSession) {
		return nil
	}
	return err
}

func (m *Manager) ChangeRoll(roll SharedRoll) error {
	if err := roller.CheckResult(roll.Request, roll.Response); err != nil {
		return fmt.Errorf("not sharing an inconsistent roll: %w", err)
	}
	return m.do(newEnvelope("change", roll))
}

func (m *Manager) RevealRoll(id, forPlayer string, roll SharedRoll) error {
	if err := roller.CheckResult(roll.Request, roll.Response); err != nil {
		return fmt.Errorf("not sharing an inconsistent roll: %w", err)
	}
	return m.do(newEnvelope("reveal", revealMsg{SharedRoll: roll, ID: id, For: forPlayer}))
}

func (m *Manager) BlindRoll(label string, req roller.RollRequest, dm string) error {
	if err := roller.CheckRequest(req); err != nil {
		return err
	}
	if dm == "" {
		return errNoDM
	}
	env := newEnvelope("blind", BlindRequest{Label: label, Request: req})
	env.DM = dm
	return m.do(env)
}

func (m *Manager) AskForRoll(label string, req roller.RollRequest, audience Audience, to []string) error {
	if err := roller.CheckRequest(req); err != nil {
		return err
	}
	return m.do(newEnvelope("ask", askMsg{RollAsk: RollAsk{Label: label, Request: req, Audience: audience}, To: to}))
}

func (m *Manager) SetDM(playerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch m.role {
	case RoleHost:
		var seat *dmSeat
		if playerID == m.selfID {
			seat = &dmSeat{id: m.selfID, name: m.name}
		} else if playerID != "" {
			g := m.guests[playerID]
			if g == nil {
				return errors.New("that player has left")
			}
			if !g.dmMode {
				return fmt.Errorf("%s needs to update arii before they can be the DM", g.name)
			}
			seat = &dmSeat{id: g.id, name: g.name, key: g.key}
		}
		m.dm = seat
		m.membersChangedLocked()
		return nil
	case RoleGuest:
		if playerID != "" || dmID(m.members) != m.selfID {
			return errNotHost
		}
		return m.sendLocked(newEnvelope("stepDown", nil))
	}
	return errNoSession
}

func (m *Manager) RemovePlayer(playerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != RoleHost {
		return errNotHost
	}
	g := m.guests[playerID]
	if g == nil {
		return nil
	}
	g.known.removed = true
	if m.isDMLocked(g.id) {
		m.dm = nil
	}
	g.send(newEnvelope("ended", reasonMsg{"The host removed you from the session."}))
	delete(m.guests, g.id)
	if m.fight != nil {
		if c := m.fight.player(g.id); c != nil {
			m.fight.remove(c)
		}
	}
	m.membersChangedLocked()
	return nil
}

func (m *Manager) NewCode() error {
	m.mu.Lock()
	if m.role != RoleHost {
		m.mu.Unlock()
		return errNotHost
	}
	gen, old, current := m.gen, m.secret, m.relay
	m.mu.Unlock()

	secret := newSecret(len(old))
	var room *relayHost
	if current != nil {
		var err error
		if room, err = m.openRoom(gen, current.cfg, secret); err != nil {
			return err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gen != gen || !bytes.Equal(m.secret, old) {
		if room != nil {
			go room.stop()
		}
		return errors.New("the session changed. Try again")
	}
	m.secret = secret
	if room != nil {
		// Current guests are still connected through the old room.
		m.oldRooms = append(m.oldRooms, m.relay)
		m.relay = room
		m.expires = time.Now().Add(inviteLife)
	}
	s := m.stateLocked()
	m.broadcastLocked(newEnvelope("code", codeMsg{Code: s.Code, Link: s.Invite}), "")
	m.emit(EventState, s)
	return nil
}

func (m *Manager) do(env envelope) error {
	act, err := parseAction(env)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch m.role {
	case RoleHost:
		return m.runLocked(act, player{id: m.selfID, name: m.name}, env)
	case RoleGuest:
		switch env.Type {
		case "roll", "change":
		case "combat", "initiative":
			if !hostHasCombat(m.members) {
				return errOldHost
			}
		default:
			if dmID(m.members) == "" {
				return errNoDM
			}
		}
		return m.sendLocked(env)
	}
	return errNoSession
}

type action func(m *Manager, from player) error

func parseAction(env envelope) (action, error) {
	switch env.Type {
	case "roll":
		return parse(env, checkRoll, (*Manager).publishLocked)
	case "change":
		return parse(env, checkRoll, (*Manager).changeLocked)
	case "whisper":
		return parse(env, checkRoll, (*Manager).whisperLocked)
	case "reveal":
		return parse(env, func(r revealMsg) error { return checkRoll(r.SharedRoll) }, (*Manager).revealLocked)
	case "blind":
		return parse(env, func(b BlindRequest) error { return roller.CheckRequest(b.Request) }, (*Manager).blindLocked)
	case "ask":
		return parse(env, func(a askMsg) error { return roller.CheckRequest(a.Request) }, (*Manager).askLocked)
	case "combat":
		return parse(env, checkCombatChange, (*Manager).changeCombatLocked)
	case "initiative":
		return parse(env, checkInitiative, (*Manager).initiativeLocked)
	case "stepDown":
		return (*Manager).stepDownLocked, nil
	}
	return nil, nil
}

func parse[T any](env envelope, check func(T) error, do func(*Manager, player, T) error) (action, error) {
	var msg T
	if json.Unmarshal(env.Data, &msg) != nil {
		return nil, errBadMessage
	}
	if err := check(msg); err != nil {
		return nil, err
	}
	return func(m *Manager, from player) error { return do(m, from, msg) }, nil
}

func checkRoll(r SharedRoll) error {
	if len(r.Ref) > maxLabelLen {
		return errBadMessage
	}
	if err := roller.CheckResult(r.Request, r.Response); err != nil {
		return fmt.Errorf("the host rejected that roll: %w", err)
	}
	return nil
}

func (m *Manager) runLocked(act action, from player, env envelope) error {
	if env.DM != "" && m.dm != nil && m.dm.id != env.DM {
		return errDMChanged
	}
	return act(m, from)
}

func (m *Manager) publishLocked(from player, roll SharedRoll) error {
	m.showEveryoneLocked(from, pastRoll{RollEvent: m.stampLocked(from, roll), ref: roll.Ref})
	return nil
}

func (m *Manager) changeLocked(from player, roll SharedRoll) error {
	i := -1
	for j, r := range m.history {
		if roll.Ref != "" && r.ref == roll.Ref && r.PlayerID == from.id {
			i = j
		}
	}
	if i < 0 {
		return errNoSuchRoll
	}
	r := m.history[i]
	if r.Audience == AudienceDM && (m.dm == nil || m.dm.id != r.readerID) {
		return errDMChanged
	}
	before := roller.Roll{Request: r.Request, Response: r.Response}
	if err := roller.CheckChange(before, roller.Roll{Request: roll.Request, Response: roll.Response}); err != nil {
		return fmt.Errorf("the host rejected that change: %w", err)
	}
	if r.combat != "" {
		if err := checkInitiativeDice(roll.Response.Dice); err != nil {
			return err
		}
	}

	r.Request, r.Response = roll.Request, roll.Response
	r.Response.DrandRound, r.Response.EntropyStatus = before.Response.DrandRound, before.Response.EntropyStatus
	r.Changed = true
	msg := newNotice("roll", EventRoll, r.RollEvent)
	r.size = len(msg.env.Data)
	m.history[i] = r
	if r.Audience == AudienceDM {
		if r.readerID != from.id {
			m.deliverLocked(r.readerID, msg)
		}
	} else {
		m.deliverToOthersLocked(from, msg)
	}
	m.changeInitiativeLocked(r, before.Response.Total)
	return nil
}

func (m *Manager) whisperLocked(from player, roll SharedRoll) error {
	if m.dm == nil {
		return errNoDM
	}
	ev := m.stampLocked(from, roll)
	ev.Audience = AudienceDM
	msg := newNotice("roll", EventRoll, ev)
	m.recordLocked(pastRoll{
		RollEvent: ev, ref: roll.Ref, owner: from.key, reader: m.dm.key, readerID: m.dm.id, size: len(msg.env.Data),
	})
	if m.dm.id != from.id {
		m.deliverLocked(m.dm.id, msg)
	}
	return nil
}

func (m *Manager) revealLocked(from player, r revealMsg) error {
	if !m.isDMLocked(from.id) {
		return errNotDM
	}
	id := cleanText(r.ID, maxLabelLen)
	if id == "" {
		return errBadMessage
	}
	if seen := from.key + "/" + id; !m.revealed[seen] {
		m.revealed[seen] = true
		ev := m.stampLocked(from, r.SharedRoll)
		ev.Revealed = true
		ev.For = cleanText(r.For, maxNameLen)
		m.showEveryoneLocked(from, pastRoll{RollEvent: ev, ref: r.Ref})
	}
	m.deliverLocked(from.id, newNotice("revealed", EventRevealed, id))
	return nil
}

func (m *Manager) blindLocked(from player, b BlindRequest) error {
	if m.dm == nil {
		return errNoDM
	}
	if m.dmAwayLocked() {
		return errors.New("the DM is disconnected, so nobody can make that blind roll")
	}
	if m.dm.id == from.id {
		return errors.New("you're the DM: make a private roll instead")
	}
	msg := newNotice("blind", EventBlind, BlindRequest{
		ID:      newID(),
		Player:  from.name,
		Label:   cleanText(b.Label, maxLabelLen),
		Request: b.Request,
	})
	msg.env.DM = m.dm.id
	return m.deliverSurelyLocked(m.dm.id, msg)
}

func (m *Manager) askLocked(from player, a askMsg) error {
	if !m.isDMLocked(from.id) {
		return errNotDM
	}
	switch a.Audience {
	case AudienceEveryone, AudienceDM, AudienceBlind:
	default:
		return errBadMessage
	}
	msg := newNotice("ask", EventAsk, RollAsk{
		ID:       newID(),
		From:     from.name,
		Label:    cleanText(a.Label, maxLabelLen),
		Request:  a.Request,
		Audience: a.Audience,
	})
	sent := false
	for _, p := range m.membersLocked() {
		if p.ID != from.id && p.DMMode && (len(a.To) == 0 || slices.Contains(a.To, p.ID)) {
			if err := m.deliverSurelyLocked(p.ID, msg); err != nil {
				return err
			}
			sent = true
		}
	}
	if !sent {
		return errors.New("nobody got that request: they've left, or need to update arii")
	}
	return nil
}

func (m *Manager) stepDownLocked(from player) error {
	if m.isDMLocked(from.id) {
		m.dm = nil
		m.membersChangedLocked()
	}
	return nil
}

func (m *Manager) stampLocked(from player, roll SharedRoll) RollEvent {
	roll.Response.EntropyStatus = roller.EntropyLabel(roll.Response.DrandRound)
	ev := RollEvent{
		ID:       newID(),
		PlayerID: from.id,
		Player:   from.name,
		At:       time.Now().UnixMilli(),
		Label:    cleanText(roll.Label, maxLabelLen),
		Request:  roll.Request,
		Response: roll.Response,
		Audience: AudienceEveryone,
		DM:       m.isDMLocked(from.id),
	}
	if ev.DM {
		ev.As = cleanText(roll.As, maxNameLen)
	}
	return ev
}

func (m *Manager) showEveryoneLocked(from player, r pastRoll) {
	msg := newNotice("roll", EventRoll, r.RollEvent)
	r.owner, r.size = from.key, len(msg.env.Data)
	m.recordLocked(r)
	m.deliverToOthersLocked(from, msg)
}

func (m *Manager) deliverToOthersLocked(from player, msg notice) {
	for _, p := range m.membersLocked() {
		if p.ID != from.id {
			m.deliverLocked(p.ID, msg)
		}
	}
}

func (m *Manager) recordLocked(r pastRoll) {
	m.history = append(m.history, r)
	if len(m.history) > historyKeep {
		m.history = slices.Clone(m.history[len(m.history)-historyKeep:])
	}
}

func (m *Manager) historyForLocked(playerKey string, withOwn bool) []RollEvent {
	out := []RollEvent{}
	size := 0
	for _, r := range slices.Backward(m.history) {
		own := playerKey != "" && r.owner == playerKey
		if own && !withOwn {
			continue
		}
		if !own && r.Audience != AudienceEveryone && (playerKey == "" || r.reader != playerKey) {
			continue
		}
		size += r.size
		if len(out) == historySend || size > historyMaxBytes {
			break
		}
		out = append(out, r.RollEvent)
	}
	slices.Reverse(out)
	return out
}

type notice struct {
	env   envelope
	event string
	data  any
}

func newNotice(typ, event string, data any) notice {
	return notice{newEnvelope(typ, data), event, data}
}

func (m *Manager) deliverLocked(playerID string, n notice) {
	if playerID == m.selfID {
		m.emit(n.event, n.data)
	} else if g := m.guests[playerID]; g != nil {
		g.send(n.env)
	}
}

func (m *Manager) deliverSurelyLocked(playerID string, n notice) error {
	if g := m.guests[playerID]; g != nil && g.reliable {
		var ok bool
		if n.env, ok = g.known.outbox.add(n.env); !ok {
			return fmt.Errorf("%s isn't responding", g.name)
		}
	}
	m.deliverLocked(playerID, n)
	return nil
}

func (m *Manager) dmAwayLocked() bool {
	return m.dm != nil && m.dm.id != m.selfID && m.guests[m.dm.id] == nil
}

func (m *Manager) isDMLocked(playerID string) bool {
	return m.dm != nil && playerID != "" && m.dm.id == playerID
}

func dmID(members []Member) string {
	for _, p := range members {
		if p.DM {
			return p.ID
		}
	}
	return ""
}

func (m *Manager) membersChangedLocked() {
	m.broadcastLocked(newEnvelope("members", m.membersLocked()), "")
	if m.fight != nil {
		m.combatChangedLocked()
	} else {
		m.emitStateLocked()
	}
}
