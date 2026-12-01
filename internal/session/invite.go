package session

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	inviteLife   = 7 * 24 * time.Hour
	invitePrefix = "invite_"
	inviteScheme = "arii"
	invitePath   = "/join"

	relayInvites = "Arii-Invites"
)

var errBadInvite = errors.New("that doesn't look like an arii invite link")

type invite struct {
	relay  string
	secret []byte
	expiry string
	sig    string
}

// The HMAC lets the relay check the pass without the access key being in the link.
func newInvite(cfg RelaySettings, secret []byte, expires time.Time) invite {
	expiry := strconv.FormatInt(expires.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(cfg.Key))
	mac.Write([]byte("arii invite v1\n" + roomID(secret) + "\n" + expiry))
	return invite{relay: cfg.URL, secret: secret, expiry: expiry, sig: hex.EncodeToString(mac.Sum(nil))}
}

func (i invite) pass() string { return invitePrefix + i.expiry + "_" + i.sig }

func (i invite) link() string {
	// Browsers don't send the part after #.
	return httpURL(i.relay) + invitePath + "#" + EncodeRelayCode(i.secret) + "." + i.expiry + "." + i.sig
}

func parseInvite(text string) (invite, error) {
	u, err := url.Parse(strings.TrimSpace(text))
	if err != nil {
		return invite{}, errBadInvite
	}
	if u.Scheme == inviteScheme {
		if u, err = url.Parse(u.Query().Get("link")); err != nil {
			return invite{}, errBadInvite
		}
	}
	base, ok := strings.CutSuffix(strings.TrimRight(u.Path, "/"), invitePath)
	if !ok || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return invite{}, errBadInvite
	}
	relay, err := NormalizeRelayURL(u.Scheme + "://" + u.Host + base)
	if err != nil {
		return invite{}, err
	}
	parts := strings.Split(u.Fragment, ".")
	if len(parts) != 3 || !isHex(parts[2], 2*sha256.Size) {
		return invite{}, errBadInvite
	}
	if n, err := strconv.ParseInt(parts[1], 10, 64); err != nil || n <= 0 || strconv.FormatInt(n, 10) != parts[1] {
		return invite{}, errBadInvite
	}
	t, err := ParseCode(parts[0])
	if err != nil || !t.Relay {
		return invite{}, errBadInvite
	}
	return invite{relay: relay, secret: t.Secret, expiry: parts[1], sig: parts[2]}, nil
}

func httpURL(relay string) string {
	return "http" + strings.TrimPrefix(relay, "ws")
}

// Never join from here, any web page can open an arii:// link.
// Not a method, so Wails doesn't expose it to the UI.
func OpenLink(m *Manager, text string) {
	inv, err := parseInvite(text)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.emit(EventError, err.Error())
		return
	}
	m.opened = inv.link()
	m.emit(EventLink, m.opened)
}

func (m *Manager) TakeLink() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	link := m.opened
	m.opened = ""
	if inv, err := parseInvite(link); err == nil && m.alreadyInLocked(inv) {
		return ""
	}
	return link
}
