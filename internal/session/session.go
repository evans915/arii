package session

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	DefaultPort = 41234

	protocolVersion = 2
	maxGuests       = 15
	historyKeep     = 50
	historySend     = 30
	historyMaxBytes = maxFrame / 2
	maxNameLen      = 24
	maxLabelLen     = 40
	playerKeyBytes  = 16

	handshakeTimeout = 10 * time.Second
	dialTimeout      = 6 * time.Second
	pingEvery        = 15 * time.Second
	idleTimeout      = 45 * time.Second
	writeTimeout     = 10 * time.Second
	flushDelay       = 300 * time.Millisecond
)

const (
	EventState    = "session:state"
	EventRoll     = "session:roll"
	EventError    = "session:error"
	EventAsk      = "session:ask"
	EventBlind    = "session:blind"
	EventRevealed = "session:revealed"
	EventHistory  = "session:history"
	EventLink     = "app:link"
)

type Role string

const (
	RoleNone  Role = ""
	RoleHost  Role = "host"
	RoleGuest Role = "guest"
)

// Untyped to keep it out of the generated Role enum.
const roleJoining = "joining"

type Mode string

const (
	ModeNone   Mode = ""
	ModeRelay  Mode = "relay"
	ModeDirect Mode = "direct"
)

type Member struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Host   bool   `json:"host"`
	DM     bool   `json:"dm,omitempty"`
	DMMode bool   `json:"dmMode,omitempty"`
	Combat bool   `json:"combat,omitempty"`
}

type AddrOption struct {
	IP    string `json:"ip"`
	Label string `json:"label"`
}

type State struct {
	Role           Role         `json:"role"`
	Mode           Mode         `json:"mode"`
	Name           string       `json:"name"`
	SelfID         string       `json:"selfId"`
	Code           string       `json:"code"`
	Invite         string       `json:"invite"`
	Address        string       `json:"address"`
	Addresses      []AddrOption `json:"addresses"`
	Combat         *Combat      `json:"combat"`
	Members        []Member     `json:"members"`
	DMID           string       `json:"dmId"`
	DMAway         string       `json:"dmAway"`
	Reconnecting   bool         `json:"reconnecting"`
	Ended          string       `json:"ended"`
	RelayAvailable bool         `json:"relayAvailable"`
	CanRejoin      bool         `json:"canRejoin"`
	RollTo         string       `json:"rollTo"`
}

type JoinResult struct {
	State   State       `json:"state"`
	History []RollEvent `json:"history"`
}

type helloMsg struct {
	Version   int    `json:"version"`
	Name      string `json:"name"`
	PlayerKey string `json:"playerKey,omitempty"`
	DMMode    bool   `json:"dmMode,omitempty"`
	Reliable  bool   `json:"reliable,omitempty"`
	Combat    bool   `json:"combat,omitempty"`
	Restarted bool   `json:"restarted,omitempty"`
}
type welcomeMsg struct {
	SelfID   string      `json:"selfId"`
	Members  []Member    `json:"members"`
	History  []RollEvent `json:"history"`
	Reliable bool        `json:"reliable,omitempty"`
	Combat   *Combat     `json:"combat,omitempty"`
}

type codeMsg struct {
	Code string `json:"code"`
	Link string `json:"link,omitempty"`
}
type reasonMsg struct {
	Reason string `json:"reason"`
}

type Manager struct {
	emit func(event string, data any)

	playerKey string

	closing sync.WaitGroup

	mu           sync.Mutex
	relayCfg     RelaySettings
	settingsPath string
	activeRelay  string
	role         Role
	mode         Mode
	name         string
	selfID       string
	ended        string
	gen          uint64
	opened       string
	rollTo       string

	seatPath  string
	seat      *savedSeat
	restarted bool

	ln       net.Listener
	relay    *relayHost
	oldRooms []*relayHost
	secret   []byte
	port     uint16
	hostIP   netip.Addr
	addrs    []AddrOption
	guests   map[string]*peer
	history  []pastRoll
	dm       *dmSeat
	fight    *fight
	revealed map[string]bool
	known    map[string]*knownPlayer
	expires  time.Time

	up           *peer
	route        route
	joinCode     string
	joinName     string
	members      []Member
	combat       *Combat
	reliable     bool
	reconnecting bool
	reconnectFor time.Duration
	outbox       outbox
	inbox        inbox
}

type knownPlayer struct {
	id      string
	removed bool
	outbox  outbox
	inbox   inbox
}

func NewManager(emit func(event string, data any), relay RelaySettings) *Manager {
	if emit == nil {
		emit = func(string, any) {}
	}
	return &Manager{emit: emit, relayCfg: relay, playerKey: randomHex(playerKeyBytes), reconnectFor: defaultReconnectFor}
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stateLocked()
}

func (m *Manager) stateLocked() State {
	s := State{Role: m.role, Mode: m.mode, Name: m.name, SelfID: m.selfID, Ended: m.ended,
		Members: []Member{}, Addresses: []AddrOption{}, RelayAvailable: m.relayCfg.configured(), RollTo: m.rollTo}
	switch m.role {
	case RoleHost:
		if m.mode == ModeRelay {
			s.Code = EncodeRelayCode(m.secret)
			s.Invite = m.inviteLinkLocked()
			s.Address = hostOf(m.activeRelay)
		} else {
			s.Code = EncodeCode(m.hostIP, m.port, m.secret)
			s.Address = netip.AddrPortFrom(m.hostIP, m.port).String()
			s.Addresses = append(s.Addresses, m.addrs...)
		}
		s.Members = m.membersLocked()
		s.Combat = m.combatForLocked(m.selfID)
		if m.dmAwayLocked() {
			s.DMAway = m.dm.name
		}
	case RoleGuest:
		s.Reconnecting = m.reconnecting
		s.Address = m.route.address()
		s.Members = append(s.Members, m.members...)
		s.Combat = m.combat
	case roleJoining:
		s.Role = RoleNone
		s.Mode = ""
	}
	s.CanRejoin = s.Role == RoleNone && m.seat != nil
	s.DMID = dmID(s.Members)
	return s
}

func (m *Manager) membersLocked() []Member {
	out := []Member{{ID: m.selfID, Name: m.name, Host: true, DM: m.isDMLocked(m.selfID), DMMode: true, Combat: true}}
	for _, g := range m.guests {
		out = append(out, Member{ID: g.id, Name: g.name, DM: m.isDMLocked(g.id), DMMode: g.dmMode, Combat: g.combat})
	}
	sortMembers(out[1:])
	return out
}

func (m *Manager) emitStateLocked() { m.emit(EventState, m.stateLocked()) }

func (m *Manager) Host(name string, mode Mode) (State, error) {
	cfg := m.RelaySettings()
	if mode == ModeNone {
		mode = ModeDirect
		if cfg.configured() {
			mode = ModeRelay
		}
	}
	switch mode {
	case ModeRelay:
		if !cfg.configured() {
			return State{}, errors.New("no relay is set up for online play. Add one under Relay settings, or host on your local network")
		}
		return m.hostRelay(name, cfg)
	case ModeDirect:
		return m.hostDirect(name)
	}
	return State{}, fmt.Errorf("unknown session mode %q", mode)
}

func (m *Manager) reserve() (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != RoleNone {
		return 0, errors.New("already in a session: leave it first")
	}
	m.role = roleJoining
	m.gen++
	return m.gen, nil
}

func (m *Manager) unreserve(gen uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role == roleJoining && m.gen == gen {
		m.role = RoleNone
	}
}

func (m *Manager) hostRelay(name string, cfg RelaySettings) (State, error) {
	secret := newSecret(relaySecretLen)
	gen, err := m.reserve()
	if err != nil {
		return State{}, err
	}
	rh, err := m.openRoom(gen, cfg, secret)
	if err != nil {
		m.unreserve(gen)
		return State{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != roleJoining || m.gen != gen {
		rh.stop()
		return State{}, errors.New("session was cancelled")
	}
	m.beginHostLocked(name, ModeRelay, secret)
	m.expires = time.Now().Add(inviteLife)
	m.relay = rh
	m.activeRelay = cfg.URL
	m.emitStateLocked()
	return m.stateLocked(), nil
}

func (m *Manager) openRoom(gen uint64, cfg RelaySettings, secret []byte) (*relayHost, error) {
	return startRelayHost(cfg, secret,
		func(conn net.Conn) { m.admit(gen, conn, secret) },
		func(msg string) {
			m.mu.Lock()
			defer m.mu.Unlock()
			if bytes.Equal(secret, m.secret) {
				m.emit(EventError, msg)
			}
		})
}

func (m *Manager) inviteLinkLocked() string {
	if m.relay == nil || !m.relay.invites {
		return ""
	}
	return newInvite(m.relay.cfg, m.secret, m.expires).link()
}

func newSecret(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func (m *Manager) beginHostLocked(name string, mode Mode, secret []byte) {
	m.role = RoleHost
	m.mode = mode
	m.name = cleanName(name)
	m.selfID = newID()
	m.ended = ""
	m.secret = secret
	m.guests = map[string]*peer{}
	m.revealed = map[string]bool{}
	m.known = map[string]*knownPlayer{}
}

func (m *Manager) hostDirect(name string) (State, error) {
	ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", DefaultPort))
	if err != nil {
		if ln, err = net.Listen("tcp4", "0.0.0.0:0"); err != nil {
			return State{}, fmt.Errorf("couldn't open a port to host on: %w", err)
		}
	}
	addrs, preferred := localAddrs()
	if !preferred.IsValid() {
		ln.Close()
		return State{}, errors.New("no network connection found: connect to Wi-Fi or a LAN to host")
	}
	return m.startHost(ln, name, preferred, addrs)
}

func (m *Manager) startHost(ln net.Listener, name string, ip netip.Addr, addrs []AddrOption) (State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != RoleNone {
		ln.Close()
		return State{}, errors.New("already in a session: leave it first")
	}
	m.gen++
	m.beginHostLocked(name, ModeDirect, newSecret(secretLen))
	m.ln = ln
	m.port = uint16(ln.Addr().(*net.TCPAddr).Port)
	m.hostIP = ip
	m.addrs = addrs

	go m.acceptLoop(m.gen, ln)
	m.emitStateLocked()
	return m.stateLocked(), nil
}

func (m *Manager) SetHostAddress(ip string) (State, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil || !addr.Is4() {
		return State{}, errors.New("not an IPv4 address")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != RoleHost || m.mode != ModeDirect {
		return State{}, errors.New("not hosting a direct-connection session")
	}
	m.hostIP = addr
	m.emitStateLocked()
	return m.stateLocked(), nil
}

func (m *Manager) acceptLoop(gen uint64, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		m.mu.Lock()
		secret, over := m.secret, m.gen != gen
		m.mu.Unlock()
		if over {
			conn.Close()
			return
		}
		go m.admit(gen, conn, secret)
	}
}

func (m *Manager) admit(gen uint64, conn net.Conn, secret []byte) {
	conn.SetDeadline(time.Now().Add(handshakeTimeout))
	w, err := hostHandshake(conn, secret)
	if err != nil {
		conn.Close()
		return
	}
	env, err := w.read()
	if err != nil || env.Type != "hello" {
		conn.Close()
		return
	}
	var hello helloMsg
	if json.Unmarshal(env.Data, &hello) != nil {
		conn.Close()
		return
	}
	refuse := func(reason string) {
		conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		w.write(newEnvelope("ended", reasonMsg{reason}))
		conn.Close()
	}
	if hello.Version != protocolVersion {
		refuse("This session is running a different version of arii. Update both apps to the same version.")
		return
	}
	conn.SetDeadline(time.Time{})

	m.mu.Lock()
	if m.role != RoleHost || m.gen != gen {
		m.mu.Unlock()
		conn.Close()
		return
	}
	key := ""
	if isHex(hello.PlayerKey, 2*playerKeyBytes) {
		key = hello.PlayerKey
	}
	if reason := m.refusalLocked(secret, key); reason != "" {
		m.mu.Unlock()
		refuse(reason)
		return
	}
	known := &knownPlayer{id: newID()}
	if key != "" {
		if back := m.known[key]; back != nil {
			known = back
		}
		m.known[key] = known
	}
	p := newPeer(known.id, m.uniqueNameLocked(cleanName(hello.Name)), w)
	p.key = key
	p.known = known
	p.dmMode = hello.DMMode && key != ""
	p.reliable = hello.Reliable && key != ""
	p.combat = hello.Combat && p.reliable
	m.guests[p.id] = p
	if m.isDMLocked(p.id) {
		m.dm.name = p.name
	}
	m.syncFightLocked()
	p.send(newEnvelope("welcome", welcomeMsg{
		SelfID: p.id, Members: m.membersLocked(), History: m.historyForLocked(p.key, hello.Restarted),
		Reliable: p.reliable, Combat: m.combatForLocked(p.id),
	}))
	m.resendLocked(p)
	m.membersChangedLocked()
	m.mu.Unlock()

	go p.writeLoop()
	m.serveGuest(p)
}

func (m *Manager) refusalLocked(secret []byte, key string) string {
	known := m.known[key]
	if known != nil && known.removed {
		return "The host removed you from this session."
	}
	// Players who were already here can reconnect with an old code.
	if known == nil && !bytes.Equal(secret, m.secret) {
		return "The join code has changed. Ask the host for the new one."
	}
	if known != nil {
		if old := m.guests[known.id]; old != nil {
			delete(m.guests, known.id)
			old.close()
		}
	}
	if len(m.guests) >= maxGuests {
		return fmt.Sprintf("The table is full (%d players).", maxGuests+1)
	}
	return ""
}

func (m *Manager) serveGuest(p *peer) {
	defer m.dropGuest(p)
	for {
		p.w.conn.SetReadDeadline(time.Now().Add(idleTimeout))
		env, err := p.w.read()
		if err != nil {
			return
		}
		if env.Type == "leave" {
			return
		}
		act, err := parseAction(env)
		m.mu.Lock()
		if m.guests[p.id] == p {
			m.handleLocked(p, env, act, err)
		}
		m.mu.Unlock()
	}
}

func (m *Manager) handleLocked(p *peer, env envelope, act action, err error) {
	if env.Type == "ack" {
		p.known.outbox.confirm(env)
		return
	}
	errText := ""
	seen := false
	// Reveals are safe to repeat, and the DM needs the confirmation.
	if env.ID != "" && env.Type != "reveal" {
		errText, seen = p.known.inbox.find(env.ID)
	}
	if !seen {
		if act != nil {
			err = m.runLocked(act, player{id: p.id, name: p.name, key: p.key}, env)
		}
		if err != nil {
			errText = err.Error()
		}
	}
	if errText != "" {
		p.send(newEnvelope("error", reasonMsg{errText}))
	}
	if env.ID != "" {
		p.known.inbox.record(env.ID, errText)
		p.send(newEnvelope("ack", ackMsg{env.ID}))
	}
}

func (m *Manager) resendLocked(p *peer) {
	p.known.outbox.waiting = slices.DeleteFunc(p.known.outbox.waiting, func(env envelope) bool {
		return env.DM != "" && !m.isDMLocked(p.id)
	})
	for _, env := range p.known.outbox.waiting {
		p.send(env)
	}
}

func (m *Manager) dropGuest(p *peer) {
	p.close()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != RoleHost || m.guests[p.id] != p {
		return
	}
	delete(m.guests, p.id)
	m.membersChangedLocked()
}

func (m *Manager) broadcastLocked(env envelope, exceptID string) {
	for id, g := range m.guests {
		if id != exceptID {
			g.send(env)
		}
	}
}

func (m *Manager) uniqueNameLocked(name string) string {
	taken := map[string]bool{strings.ToLower(m.name): true}
	for _, g := range m.guests {
		taken[strings.ToLower(g.name)] = true
	}
	if !taken[strings.ToLower(name)] {
		return name
	}
	for i := 2; ; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		base := []rune(name)
		if len(base)+len([]rune(suffix)) > maxNameLen {
			base = base[:maxNameLen-len([]rune(suffix))]
		}
		if c := string(base) + suffix; !taken[strings.ToLower(c)] {
			return c
		}
	}
}

func (m *Manager) Leave() {
	m.mu.Lock()
	defer m.mu.Unlock()
	hadSeat := m.seat != nil
	m.forgetSeatLocked()
	if !m.leaveLocked() && hadSeat {
		m.emitStateLocked()
	}
}

func (m *Manager) leaveLocked() bool {
	switch m.role {
	case RoleHost:
		if m.ln != nil {
			m.ln.Close()
		}
		for _, g := range m.guests {
			g.send(newEnvelope("ended", reasonMsg{"The host ended the session."}))
		}
		rooms := m.oldRooms
		if m.relay != nil {
			rooms = append(rooms, m.relay)
		}
		m.afterFlush(func() {
			for _, rh := range rooms {
				rh.stop()
			}
		})
	case RoleGuest:
		if m.up != nil {
			m.up.send(newEnvelope("leave", nil))
			m.afterFlush(m.up.close)
		}
	case roleJoining:
	default:
		return false
	}
	m.resetLocked()
	m.emitStateLocked()
	return true
}

func (m *Manager) afterFlush(f func()) {
	m.closing.Add(1)
	time.AfterFunc(flushDelay, func() {
		defer m.closing.Done()
		f()
	})
}

// Not a method, so Wails doesn't expose it to the UI.
func Shutdown(m *Manager) {
	m.mu.Lock()
	m.leaveLocked()
	m.mu.Unlock()
	m.closing.Wait()
}

func (m *Manager) resetLocked() {
	m.gen++
	m.role = RoleNone
	m.mode = ""
	m.selfID = ""
	m.ln = nil
	m.relay = nil
	m.oldRooms = nil
	m.activeRelay = ""
	m.secret = nil
	m.guests = nil
	m.history = nil
	m.dm = nil
	m.revealed = nil
	m.known = nil
	m.fight = nil
	m.combat = nil
	m.addrs = nil
	m.up = nil
	m.route = route{}
	m.joinCode = ""
	m.rollTo = ""
	m.members = nil
	m.reliable = false
	m.reconnecting = false
	m.outbox = outbox{}
	m.inbox = inbox{}
}

type peer struct {
	id, name string
	key      string
	known    *knownPlayer
	dmMode   bool
	reliable bool
	combat   bool
	w        *wire
	out      chan envelope
	done     chan struct{}
	once     sync.Once
}

func newPeer(id, name string, w *wire) *peer {
	return &peer{id: id, name: name, w: w, out: make(chan envelope, 64), done: make(chan struct{})}
}

func (p *peer) send(env envelope) {
	select {
	case <-p.done:
	case p.out <- env:
	default:
		p.close()
	}
}

// Can't block here, the Manager may be locked. Closing a stuck WebSocket takes a second.
func (p *peer) close() {
	p.once.Do(func() {
		close(p.done)
		go p.w.conn.Close()
	})
}

func (p *peer) writeLoop() {
	tick := time.NewTicker(pingEvery)
	defer tick.Stop()
	write := func(env envelope) bool {
		p.w.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		if err := p.w.write(env); err != nil {
			p.close()
			return false
		}
		return true
	}
	for {
		select {
		case <-p.done:
			return
		case env := <-p.out:
			if !write(env) {
				return
			}
			if env.Type == "ended" {
				p.close()
				return
			}
		case <-tick.C:
			if !write(newEnvelope("ping", nil)) {
				return
			}
		}
	}
}

func newID() string { return randomHex(6) }

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func cleanText(s string, max int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max]))
	}
	return s
}

func cleanName(s string) string {
	if s = cleanText(s, maxNameLen); s == "" {
		return "Player"
	}
	return s
}

func sortMembers(ms []Member) {
	slices.SortFunc(ms, func(a, b Member) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.ID, b.ID),
		)
	})
}

func localAddrs() ([]AddrOption, netip.Addr) {
	var opts []AddrOption
	var first, firstPrivate netip.Addr
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP.To4())
			if !ok || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
				continue
			}
			kind := "Other"
			switch {
			case netip.MustParsePrefix("100.64.0.0/10").Contains(ip):
				kind = "Tailscale/VPN"
			case ip.IsPrivate():
				kind = "LAN"
				if !firstPrivate.IsValid() {
					firstPrivate = ip
				}
			}
			if !first.IsValid() {
				first = ip
			}
			opts = append(opts, AddrOption{IP: ip.String(), Label: fmt.Sprintf("%s · %s", kind, ifc.Name)})
		}
	}

	preferred := netip.Addr{}
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		if ua, ok := c.LocalAddr().(*net.UDPAddr); ok {
			if ip, ok := netip.AddrFromSlice(ua.IP.To4()); ok && !ip.IsLoopback() {
				for _, o := range opts {
					if o.IP == ip.String() {
						preferred = ip
					}
				}
				// Android 11+ won't list interfaces, but the route lookup still works.
				if len(opts) == 0 && !ip.IsLinkLocalUnicast() {
					kind := "Network"
					if ip.IsPrivate() {
						kind = "LAN"
					}
					opts = append(opts, AddrOption{IP: ip.String(), Label: kind + " · this device"})
					preferred = ip
				}
			}
		}
		c.Close()
	}
	if !preferred.IsValid() {
		preferred = firstPrivate
	}
	if !preferred.IsValid() {
		preferred = first
	}
	return opts, preferred
}
