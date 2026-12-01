package session

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	reconnectFirst      = 500 * time.Millisecond
	reconnectLongest    = 10 * time.Second
	defaultReconnectFor = 10 * time.Minute
)

var (
	errReconnecting = errors.New("you're reconnecting. Try again in a moment")
	errOutboxFull   = errors.New("too many rolls are waiting to be sent. Wait until you've reconnected")
)

type refusal string

func (r refusal) Error() string { return string(r) }

type route struct {
	target  Target
	relay   RelaySettings
	invited bool
}

func (r route) mode() Mode {
	if r.target.Relay {
		return ModeRelay
	}
	return ModeDirect
}

func (r route) address() string {
	if r.target.Relay {
		return hostOf(r.relay.URL)
	}
	return r.target.Addr.String()
}

func (m *Manager) routeTo(code string) (route, error) {
	if strings.Contains(code, "://") {
		inv, err := parseInvite(code)
		if err != nil {
			return route{}, err
		}
		return route{
			target:  Target{Relay: true, Secret: inv.secret},
			relay:   RelaySettings{URL: inv.relay, Key: inv.pass()},
			invited: true,
		}, nil
	}
	t, err := ParseCode(code)
	if err != nil {
		return route{}, err
	}
	cfg := m.RelaySettings()
	if t.Relay && !cfg.configured() {
		return route{}, errors.New("that's an online code, but no relay is set up. Ask the host for an invite link, or for their relay's address and key to add under Relay settings")
	}
	return route{target: t, relay: cfg}, nil
}

func (r route) dial() (net.Conn, error) {
	if !r.target.Relay {
		conn, err := net.DialTimeout("tcp4", r.address(), dialTimeout)
		if err != nil {
			return nil, fmt.Errorf("couldn't reach the host at %s. Check you're on the same network, and that the host allowed arii through their firewall", r.address())
		}
		return conn, nil
	}
	conn, err := dialRelayGuest(r.relay, r.target.Secret)
	if errors.Is(err, errRelayKey) {
		if r.invited {
			return nil, refusal("the relay didn't accept that invite link. It may have expired, so ask the host for a new one")
		}
		return nil, refusal(err.Error())
	}
	return conn, err
}

func (r route) enter(name, playerKey string, restarted bool) (*wire, welcomeMsg, error) {
	conn, err := r.dial()
	if err != nil {
		return nil, welcomeMsg{}, err
	}
	conn.SetDeadline(time.Now().Add(handshakeTimeout))
	w, err := guestHandshake(conn, r.target.Secret)
	if err == nil {
		err = w.write(newEnvelope("hello", helloMsg{
			Version: protocolVersion, Name: name, PlayerKey: playerKey, DMMode: true, Reliable: true, Combat: true,
			Restarted: restarted,
		}))
	}
	var env envelope
	if err == nil {
		env, err = w.read()
	}
	if err != nil {
		conn.Close()
		return nil, welcomeMsg{}, errors.New("the host didn't accept that code. It may be mistyped, or the session has ended")
	}
	if env.Type == "ended" {
		if r, ok := decode[reasonMsg](env); ok && r.Reason != "" {
			conn.Close()
			return nil, welcomeMsg{}, refusal(r.Reason)
		}
	}
	wel, ok := decode[welcomeMsg](env)
	if env.Type != "welcome" || !ok {
		conn.Close()
		return nil, welcomeMsg{}, errors.New("unexpected reply from the host")
	}
	if wel.History == nil {
		wel.History = []RollEvent{}
	}
	conn.SetDeadline(time.Time{})
	return w, wel, nil
}

func (m *Manager) Join(code, name string) (JoinResult, error) {
	return m.join(code, name, "", 1)
}

func (m *Manager) join(code, name, rollTo string, tries int) (JoinResult, error) {
	r, err := m.routeTo(code)
	if err != nil {
		return JoinResult{}, err
	}
	gen, err := m.reserve()
	if err != nil {
		return JoinResult{}, err
	}
	m.mu.Lock()
	restarted := m.restarted
	m.mu.Unlock()
	name = cleanName(name)
	w, wel, err := r.enter(name, m.playerKey, restarted)
	for wait := reconnectFirst; err != nil && tries > 1; tries-- {
		var no refusal
		if errors.As(err, &no) {
			break
		}
		time.Sleep(wait)
		wait *= 2
		m.mu.Lock()
		cancelled := m.gen != gen
		m.mu.Unlock()
		if cancelled {
			break
		}
		w, wel, err = r.enter(name, m.playerKey, restarted)
	}
	if err != nil {
		m.unreserve(gen)
		return JoinResult{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != roleJoining || m.gen != gen {
		go w.conn.Close()
		return JoinResult{}, errors.New("join was cancelled")
	}
	m.role = RoleGuest
	m.mode = r.mode()
	m.route = r
	m.joinCode = code
	m.joinName = name
	m.rollTo = rollTo
	m.restarted = false
	m.ended = ""
	m.seatLocked(w, wel)
	return JoinResult{State: m.stateLocked(), History: wel.History}, nil
}

func (m *Manager) seatLocked(w *wire, wel welcomeMsg) {
	p := newPeer("host", "", w)
	m.up = p
	m.reconnecting = false
	m.reliable = wel.Reliable
	m.selfID = wel.SelfID
	m.members = wel.Members
	m.combat = wel.Combat
	m.name = m.joinName
	for _, mem := range wel.Members {
		if mem.ID == wel.SelfID {
			m.name = mem.Name
		}
	}
	m.saveSeatLocked()
	m.emitStateLocked()
	go p.writeLoop()
	go m.serveHost(p)
}

func (m *Manager) sendLocked(env envelope) error {
	if m.up == nil {
		switch env.Type {
		case "roll", "change", "whisper", "reveal", "initiative":
		default:
			return errReconnecting
		}
	}
	if m.reliable {
		var ok bool
		if env, ok = m.outbox.add(env); !ok {
			return errOutboxFull
		}
	}
	if m.up != nil {
		m.up.send(env)
	}
	return nil
}

func (m *Manager) serveHost(p *peer) {
	ended := ""
	var err error
	defer func() {
		p.close()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.up != p {
			return
		}
		switch why, ok := closeReason(err); {
		case ended != "":
			m.endLocked(ended)
		case m.reliable && !hostLeft(err):
			m.up = nil
			m.reconnecting = true
			m.emitStateLocked()
			go m.reconnect(m.gen)
		case ok:
			m.endLocked("Disconnected: " + why + ".")
		default:
			m.endLocked("Lost connection to the host.")
		}
	}()
	for {
		p.w.conn.SetReadDeadline(time.Now().Add(idleTimeout))
		var env envelope
		if env, err = p.w.read(); err != nil {
			return
		}
		if m.repeated(p, env) {
			continue
		}
		switch env.Type {
		case "ack":
			m.mu.Lock()
			if m.up == p {
				m.outbox.confirm(env)
			}
			m.mu.Unlock()
		case "members":
			if mem, ok := decode[[]Member](env); ok {
				m.mu.Lock()
				if m.up == p {
					m.members = mem
					m.emitStateLocked()
				}
				m.mu.Unlock()
			}
		case "combat":
			if c, ok := decode[*Combat](env); ok {
				m.mu.Lock()
				if m.up == p {
					m.combat = c
					m.emitStateLocked()
				}
				m.mu.Unlock()
			}
		case "code":
			if msg, ok := decode[codeMsg](env); ok {
				m.mu.Lock()
				if m.up == p {
					m.codeChangedLocked(msg)
				}
				m.mu.Unlock()
			}
		case "roll":
			emitAs[RollEvent](m, EventRoll, env)
		case "ask":
			emitAs[RollAsk](m, EventAsk, env)
		case "blind":
			emitAs[BlindRequest](m, EventBlind, env)
		case "revealed":
			emitAs[string](m, EventRevealed, env)
		case "error":
			if r, ok := decode[reasonMsg](env); ok {
				m.emit(EventError, r.Reason)
			}
		case "ended":
			ended = "The host ended the session."
			if r, ok := decode[reasonMsg](env); ok && r.Reason != "" {
				ended = r.Reason
			}
			return
		}
	}
}

func (m *Manager) repeated(p *peer, env envelope) bool {
	if env.ID == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.up != p {
		return true
	}
	_, seen := m.inbox.find(env.ID)
	m.inbox.record(env.ID, "")
	p.send(newEnvelope("ack", ackMsg{env.ID}))
	return seen
}

func (m *Manager) codeChangedLocked(msg codeMsg) {
	if m.route.invited {
		if inv, err := parseInvite(msg.Link); err == nil {
			m.route.target.Secret = inv.secret
			m.route.relay.Key = inv.pass()
			m.joinCode = msg.Link
			m.saveSeatLocked()
		}
	} else if t, err := ParseCode(msg.Code); err == nil && t.Relay == m.route.target.Relay {
		m.route.target.Secret = t.Secret
		if t.Relay {
			m.joinCode = msg.Code
		} else {
			m.joinCode = EncodeCode(m.route.target.Addr.Addr(), m.route.target.Addr.Port(), t.Secret)
		}
		m.saveSeatLocked()
	}
}

func (m *Manager) reconnect(gen uint64) {
	m.mu.Lock()
	giveUp := time.Now().Add(m.reconnectFor)
	m.mu.Unlock()

	for wait := reconnectFirst; ; wait = min(wait*2, reconnectLongest) {
		time.Sleep(wait)
		m.mu.Lock()
		if m.gen != gen {
			m.mu.Unlock()
			return
		}
		r, name := m.route, m.joinName
		m.mu.Unlock()

		w, wel, err := r.enter(name, m.playerKey, false)

		m.mu.Lock()
		switch {
		case m.gen != gen:
			if err == nil {
				go w.conn.Close()
			}
		case err == nil:
			m.seatLocked(w, wel)
			m.emit(EventHistory, wel.History)
			for _, env := range m.outbox.waiting {
				m.up.send(env)
			}
		default:
			var no refusal
			if !errors.As(err, &no) && time.Now().Before(giveUp) {
				m.mu.Unlock()
				continue
			}
			reason := "Lost connection to the host."
			if no != "" {
				reason = "Couldn't reconnect: " + string(no)
			}
			if n := len(m.outbox.waiting); n > 0 {
				unsent := fmt.Sprintf("Not confirmed as sent: %d.", n)
				reason += " " + unsent
				if m.seat != nil {
					m.emit(EventError, unsent)
				}
			}
			if no == "" {
				// Phones can run out of retries while they're asleep, so keep the seat.
				m.resetLocked()
				m.ended = reason
				m.emitStateLocked()
			} else {
				m.endLocked(reason)
			}
		}
		m.mu.Unlock()
		return
	}
}

func (m *Manager) endLocked(reason string) {
	m.forgetSeatLocked()
	m.resetLocked()
	m.ended = reason
	m.emitStateLocked()
}

func emitAs[T any](m *Manager, event string, env envelope) {
	if data, ok := decode[T](env); ok {
		m.emit(event, data)
	}
}
