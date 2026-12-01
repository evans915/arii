package session

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestInviteLinks(t *testing.T) {
	secret := []byte("123456789")
	cfg := RelaySettings{URL: "wss://relay.example.com", Key: "the-access-key"}
	inv := newInvite(cfg, secret, time.Unix(1_800_000_000, 0))
	link := inv.link()
	if !strings.HasPrefix(link, "https://relay.example.com/join#") {
		t.Fatalf("link = %s", link)
	}
	if strings.Contains(link, cfg.Key) || strings.Contains(inv.pass(), cfg.Key) {
		t.Fatal("the link contains the access key")
	}
	if before, _, _ := strings.Cut(link, "#"); before != "https://relay.example.com/join" {
		t.Fatalf("sent to the relay: %s", before)
	}

	opener := "arii://join?link=" + url.QueryEscape(link)
	for name, text := range map[string]string{
		"link":           link,
		"spaces":         "  " + link + "\n",
		"app":            opener,
		"app with slash": strings.Replace(opener, "join?", "join/?", 1),
		"slash":          strings.Replace(link, "/join#", "/join/#", 1),
		"tracking":       strings.Replace(link, "/join#", "/join?fbclid=abc#", 1),
	} {
		got, err := parseInvite(text)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got.link() != link || got.pass() != inv.pass() || string(got.secret) != string(secret) {
			t.Errorf("%s: got %+v", name, got)
		}
	}

	local := newInvite(RelaySettings{URL: "ws://127.0.0.1:8787", Key: "k"}, secret, time.Now()).link()
	if got, err := parseInvite(local); err != nil || got.relay != "ws://127.0.0.1:8787" {
		t.Errorf("local relay: %+v, %v", got, err)
	}

	parts := strings.SplitN(link, "#", 2)
	fields := strings.Split(parts[1], ".")
	direct := strings.ReplaceAll(link, fields[0], "0000-0000-0000-0000-0000-0000")
	for name, text := range map[string]string{
		"empty":         "",
		"no fragment":   parts[0],
		"other page":    strings.Replace(link, "/join", "/elsewhere", 1),
		"plain http":    strings.Replace(link, "https", "http", 1),
		"login in it":   strings.Replace(link, "https://", "https://user:pass@", 1),
		"file":          "file:///join#" + parts[1],
		"script":        "javascript://relay.example.com/join#" + parts[1],
		"nested twice":  "arii://join?link=" + url.QueryEscape(opener),
		"app, no link":  "arii://join",
		"bad code":      strings.Replace(link, fields[0], "AAAA-AAAA-AAAA-AAAA", 1),
		"direct code":   direct,
		"bad expiry":    strings.Replace(link, "."+fields[1]+".", ".-5.", 1),
		"spaced expiry": strings.Replace(link, "."+fields[1]+".", ".+5.", 1),
		"bad signature": link[:len(link)-1] + "z",
		"extra field":   link + ".x",
	} {
		if got, err := parseInvite(text); err == nil {
			t.Errorf("%s: accepted as %+v", name, got)
		}
	}
}

func TestOpenLink(t *testing.T) {
	rec := &recorder{}
	m := NewManager(rec.emit, RelaySettings{})
	link := newInvite(RelaySettings{URL: "wss://relay.example.com", Key: "k"}, []byte("123456789"), time.Now()).link()

	OpenLink(m, "arii://join?link="+url.QueryEscape(link))
	if len(rec.links) != 1 || rec.links[0] != link {
		t.Fatalf("UI was told about %v", rec.links)
	}
	if s := m.State(); s.Role != RoleNone || len(rec.states) != 0 {
		t.Fatalf("opening a link did more than show it: %+v", s)
	}
	if got := m.TakeLink(); got != link {
		t.Fatalf("TakeLink = %q", got)
	}
	if got := m.TakeLink(); got != "" {
		t.Fatalf("the link could be taken twice: %q", got)
	}
	OpenLink(m, "arii://join?link=nonsense")
	if len(rec.links) != 1 || len(rec.errs) != 1 || m.TakeLink() != "" {
		t.Fatalf("bad link: links=%v errs=%v", rec.links, rec.errs)
	}
}

func TestRelayInvite(t *testing.T) {
	for name, cfg := range relays(t) {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			host := NewManager(rec.emit, cfg)
			st, err := host.Host("GM", ModeRelay)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(host.Leave)
			if st.Invite == "" {
				t.Fatal("no invite link")
			}

			alice, _, res := joinWith(t, RelaySettings{}, st.Invite, "Alice")
			if res.State.Mode != ModeRelay || res.State.Invite != "" || alice.RelaySettings() != (RelaySettings{}) {
				t.Fatalf("joined as %+v with %+v", res.State, alice.RelaySettings())
			}
			share(t, alice, "hi", AudienceEveryone)
			rec.waitRolls(t, 1)

			if err := host.NewCode(); err != nil {
				t.Fatal(err)
			}
			fresh := host.State().Invite
			if fresh == st.Invite {
				t.Fatal("the link didn't change")
			}
			if _, err := NewManager(nil, RelaySettings{}).Join(st.Invite, "Late"); err == nil || !strings.Contains(err.Error(), "code has changed") {
				t.Errorf("old link: %v", err)
			}
			joinWith(t, RelaySettings{}, fresh, "Bob")

			dropAndWait(t, alice)
			if s := waitBack(t, alice); len(s.Members) != 3 {
				t.Errorf("reconnected to %d players, want 3", len(s.Members))
			}

			secret, _ := ParseCode(host.State().Code)
			good := newInvite(cfg, secret.Secret, time.Now().Add(time.Hour))
			room := roomID(secret.Secret)
			expired := newInvite(cfg, secret.Secret, time.Now().Add(-time.Minute))
			extended := expired
			extended.expiry = good.expiry
			wrongKey := newInvite(RelaySettings{URL: cfg.URL, Key: "guess"}, secret.Secret, time.Now().Add(time.Hour))
			for what, try := range map[string]struct{ pass, path string }{
				"hosting":         {good.pass(), "/v1/host/" + room},
				"accepting":       {good.pass(), "/v1/accept/" + room + "/0123456789abcdef"},
				"another room":    {good.pass(), "/v1/join/" + roomID([]byte("987654321"))},
				"expired":         {expired.pass(), "/v1/join/" + room},
				"changed expiry":  {extended.pass(), "/v1/join/" + room},
				"wrong key":       {wrongKey.pass(), "/v1/join/" + room},
				"no signature":    {"invite_" + good.expiry + "_", "/v1/join/" + room},
				"only the prefix": {"invite_", "/v1/join/" + room},
			} {
				ws, _, err := dialRelay(RelaySettings{URL: cfg.URL, Key: try.pass}, try.path)
				if !errors.Is(err, errRelayKey) {
					t.Errorf("%s: got %v, want it refused", what, err)
				}
				if ws != nil {
					ws.Close()
				}
			}
			if _, err := NewManager(nil, cfg).TestRelay(cfg.URL, good.pass()); err == nil {
				t.Error("a pass was accepted as an access key")
			}
			if _, err := NewManager(nil, RelaySettings{}).Join(expired.link(), "Late"); err == nil || !strings.Contains(err.Error(), "expired") {
				t.Errorf("expired link: %v", err)
			}
		})
	}
}
