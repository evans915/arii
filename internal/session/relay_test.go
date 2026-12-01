package session

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"arii/internal/roller"
)

type fakeRelay struct {
	mu     sync.Mutex
	hosts  map[string]*lockedWS
	guests map[string]*lockedWS
	rooms  map[string]string
}

type lockedWS struct {
	*websocket.Conn
	wmu sync.Mutex
}

func (l *lockedWS) send(mt int, b []byte) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	return l.WriteMessage(mt, b)
}

func (l *lockedWS) closeWith(code int, reason string) {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	l.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason))
	l.Close()
}

const fakeKey = "test-key"

var relayPath = regexp.MustCompile(`^/v1/(host|join|accept)/([0-9a-f]{32})(?:/([0-9a-f]{16}))?$`)

func startFakeRelay(t *testing.T) string {
	t.Helper()
	fr := &fakeRelay{hosts: map[string]*lockedWS{}, guests: map[string]*lockedWS{}, rooms: map[string]string{}}
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := relayPath.FindStringSubmatch(r.URL.Path)
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token != fakeKey && !(m != nil && m[1] == "join" && isPass(token, m[2])) {
			http.Error(w, "missing or wrong access key", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1/check" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if m == nil {
			http.NotFound(w, r)
			return
		}
		hdr := http.Header{}
		if m[1] == "host" {
			hdr.Set(relayInvites, "1")
		}
		c, err := up.Upgrade(w, r, hdr)
		if err != nil {
			return
		}
		ws := &lockedWS{Conn: c}
		role, room, pair := m[1], m[2], m[3]
		switch role {
		case "host":
			fr.mu.Lock()
			old := fr.hosts[room]
			fr.hosts[room] = ws
			fr.mu.Unlock()
			if old != nil {
				old.closeWith(closeConflict, "replaced by a new host connection")
			}
			onPurpose := false
			for {
				_, msg, err := ws.ReadMessage()
				if err != nil {
					onPurpose = websocket.IsCloseError(err, websocket.CloseNormalClosure)
					break
				}
				if string(msg) == "ping" {
					ws.send(websocket.TextMessage, []byte("pong"))
				}
			}
			fr.mu.Lock()
			if fr.hosts[room] == ws {
				delete(fr.hosts, room)
				for id, g := range fr.guests {
					if onPurpose && fr.rooms[id] == room {
						g.closeWith(closeHostLeft, "the host left")
					}
				}
			}
			fr.mu.Unlock()
		case "join":
			fr.mu.Lock()
			host := fr.hosts[room]
			if host == nil {
				fr.mu.Unlock()
				ws.closeWith(closeNoSession, "no session")
				return
			}
			b := make([]byte, 8)
			rand.Read(b)
			id := hex.EncodeToString(b)
			fr.guests[id], fr.rooms[id] = ws, room
			fr.mu.Unlock()
			ann, _ := json.Marshal(map[string]string{"type": "guest", "id": id})
			host.send(websocket.TextMessage, ann)
		case "accept":
			fr.mu.Lock()
			g := fr.guests[pair]
			fr.mu.Unlock()
			if g == nil {
				ws.closeWith(closeNoSession, "gone")
				return
			}
			g.send(websocket.TextMessage, []byte("ready"))
			pipe := func(from, to *lockedWS) {
				for {
					mt, msg, err := from.ReadMessage()
					if err != nil {
						to.closeWith(websocket.CloseNormalClosure, "peer left")
						return
					}
					if mt == websocket.BinaryMessage {
						to.send(mt, msg)
					}
				}
			}
			go pipe(g, ws)
			pipe(ws, g)
		}
	}))
	t.Cleanup(srv.Close)
	return "ws://" + strings.TrimPrefix(srv.URL, "http://")
}

func isPass(token, room string) bool {
	parts := strings.Split(strings.TrimPrefix(token, invitePrefix), "_")
	if !strings.HasPrefix(token, invitePrefix) || len(parts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > expiry {
		return false
	}
	mac := hmac.New(sha256.New, []byte(fakeKey))
	mac.Write([]byte("arii invite v1\n" + room + "\n" + parts[0]))
	return parts[1] == hex.EncodeToString(mac.Sum(nil))
}

func relays(t *testing.T) map[string]RelaySettings {
	out := map[string]RelaySettings{"fake": {URL: startFakeRelay(t), Key: fakeKey}}
	if u := os.Getenv("ARII_RELAY_URL"); u != "" {
		out["worker"] = RelaySettings{URL: u, Key: os.Getenv("ARII_RELAY_KEY")}
	}
	return out
}

func TestRelayCodeRoundTrip(t *testing.T) {
	secret := []byte{9, 8, 7, 6, 5, 4, 3, 2, 1}
	code := EncodeRelayCode(secret)
	if len(code) != 16+3 {
		t.Fatalf("relay code should be 4 groups of 4, got %q", code)
	}
	tg, err := ParseCode(strings.ToLower(code))
	if err != nil || !tg.Relay || string(tg.Secret) != string(secret) {
		t.Fatalf("round trip: %+v %v", tg, err)
	}
	if roomID(secret) == hex.EncodeToString(secret) || len(roomID(secret)) != 32 {
		t.Fatal("room id must be a 32-hex hash, not the secret")
	}
}

func TestRelaySession(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			hostRec := &recorder{}
			host := NewManager(hostRec.emit, cfg)
			st, err := host.Host("GM", "")
			if err != nil {
				t.Fatalf("host: %v", err)
			}
			t.Cleanup(host.Leave)
			if st.Mode != ModeRelay || len(st.Code) != 19 || !st.RelayAvailable {
				t.Fatalf("expected a relay session, got %+v", st)
			}

			guestRec := &recorder{}
			guest := NewManager(guestRec.emit, cfg)
			res, err := guest.Join(st.Code, "Alice")
			if err != nil {
				t.Fatalf("join: %v", err)
			}
			t.Cleanup(guest.Leave)
			if res.State.Mode != ModeRelay || len(res.State.Members) != 2 {
				t.Fatalf("bad join state: %+v", res.State)
			}

			if err := host.ShareRoll(SharedRoll{Label: "Initiative", Request: d20, Response: roll(t, d20)}, AudienceEveryone, ""); err != nil {
				t.Fatal(err)
			}
			if ev := guestRec.waitRolls(t, 1)[0]; ev.Player != "GM" || ev.Label != "Initiative" {
				t.Fatalf("guest got %+v", ev)
			}
			big := roller.RollRequest{Dice: []roller.DieGroup{{Count: 500, Sides: 1_000_000}}, KeepMode: "all"}
			if err := guest.ShareRoll(SharedRoll{Label: "", Request: big, Response: roll(t, big)}, AudienceEveryone, ""); err != nil {
				t.Fatal(err)
			}
			if ev := hostRec.waitRolls(t, 1)[0]; ev.Player != "Alice" || len(ev.Response.Dice) != 500 {
				t.Fatalf("host got a bad roll from Alice: %d dice from %q", len(ev.Response.Dice), ev.Player)
			}

			stranger := NewManager(nil, cfg)
			if _, err := stranger.Join(EncodeRelayCode([]byte("notarealk")), "Mallory"); err == nil || !strings.Contains(err.Error(), "no session") {
				t.Fatalf("expected 'no session' error, got %v", err)
			}

			host.Leave()
			s := waitFor(t, func() (State, bool) {
				s := guestRec.lastState()
				return s, s.Role == RoleNone && s.Ended != ""
			})
			if s.Ended != "The host ended the session." && !strings.Contains(s.Ended, "host left") {
				t.Fatalf("unexpected end reason %q", s.Ended)
			}
		})
	}
}

func TestRelayControlDrop(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			host := NewManager(nil, cfg)
			st, err := host.Host("GM", ModeRelay)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Leave)
			guest, guestRec, _ := joinWith(t, cfg, st.Code, "Alice")

			host.mu.Lock()
			rh := host.relay
			host.mu.Unlock()
			rh.mu.Lock()
			dropped := rh.ws
			rh.mu.Unlock()
			dropped.NetConn().Close()

			time.Sleep(500 * time.Millisecond)
			if s := guest.State(); s.Role != RoleGuest {
				t.Fatalf("guest was disconnected: %q", s.Ended)
			}
			if err := host.ShareRoll(SharedRoll{Label: "still here", Request: d20, Response: roll(t, d20)}, AudienceEveryone, ""); err != nil {
				t.Fatal(err)
			}
			guestRec.waitRolls(t, 1)

			waitFor(t, func() (bool, bool) {
				rh.mu.Lock()
				defer rh.mu.Unlock()
				return false, rh.ws != dropped
			})
			joinWith(t, cfg, st.Code, "Bob")
			if n := len(host.State().Members); n != 3 {
				t.Fatalf("%d players after the host reconnected, want 3", n)
			}

			Shutdown(host)
			waitFor(t, func() (State, bool) { s := guestRec.lastState(); return s, s.Ended != "" })
			if _, err := NewManager(nil, cfg).Join(st.Code, "Late"); err == nil || !strings.Contains(err.Error(), "no session") {
				t.Fatalf("joining after the host shut down: %v", err)
			}
		})
	}
}

func TestRelayControlCloseEndsTable(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			room := randomHex(16)
			host := dialTest(t, cfg, "/v1/host/"+room)
			guest := dialTest(t, cfg, "/v1/join/"+room)
			host.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, _, err := host.ReadMessage(); err != nil {
				t.Fatal(err)
			}
			closeWS(host)
			guest.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, _, err := guest.ReadMessage(); !websocket.IsCloseError(err, closeHostLeft) {
				t.Fatalf("guest got %v, want close code %d", err, closeHostLeft)
			}
		})
	}
}

func TestRelayReplacedHost(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			room := randomHex(16)
			dialTest(t, cfg, "/v1/host/"+room)
			current := dialTest(t, cfg, "/v1/host/"+room)
			dialTest(t, cfg, "/v1/join/"+room)
			current.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, msg, err := current.ReadMessage(); err != nil || !strings.Contains(string(msg), `"guest"`) {
				t.Fatalf("new host connection got %q, %v", msg, err)
			}
		})
	}
}

func joinWith(t *testing.T, cfg RelaySettings, code, name string) (*Manager, *recorder, JoinResult) {
	t.Helper()
	rec := &recorder{}
	m := NewManager(rec.emit, cfg)
	res, err := m.Join(code, name)
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	t.Cleanup(m.Leave)
	return m, rec, res
}

func dialTest(t *testing.T, cfg RelaySettings, path string) *websocket.Conn {
	t.Helper()
	ws, _, err := dialRelay(cfg, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return ws
}

func TestRelayUnavailable(t *testing.T) {
	m := NewManager(nil, RelaySettings{})
	if st := m.State(); st.RelayAvailable {
		t.Fatal("no relay URL should mean relay unavailable")
	}
	if _, err := m.Host("x", ModeRelay); err == nil {
		t.Fatal("relay hosting should fail without a relay URL")
	}
	unreachable := NewManager(nil, RelaySettings{URL: "ws://127.0.0.1:1", Key: "k"})
	if _, err := unreachable.Host("x", ModeRelay); err == nil || !strings.Contains(err.Error(), "couldn't reach the relay") {
		t.Fatalf("expected relay-unreachable error, got %v", err)
	}
	if unreachable.State().Role != RoleNone {
		t.Fatal("failed host should leave the manager idle")
	}
}
