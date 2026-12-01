package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeRelayURL(t *testing.T) {
	good := map[string]string{
		"relay.example.com":           "wss://relay.example.com",
		"https://relay.example.com/":  "wss://relay.example.com",
		" wss://relay.example.com ":   "wss://relay.example.com",
		"ws://127.0.0.1:8787":         "ws://127.0.0.1:8787",
		"http://localhost:8787":       "ws://localhost:8787",
		"wss://a.workers.dev/prefix/": "wss://a.workers.dev/prefix",
		"":                            "",
	}
	for in, want := range good {
		got, err := NormalizeRelayURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeRelayURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"ws://relay.example.com", "http://relay.example.com", "ftp://x", "wss://u:p@x.com", "wss://x.com/?k=1", "://"} {
		if got, err := NormalizeRelayURL(bad); err == nil {
			t.Errorf("NormalizeRelayURL(%q) = %q; want an error", bad, got)
		}
	}
}

func TestRelaySettingsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arii", "relay.json")
	m := NewManager(nil, RelaySettings{})
	if err := UseSettingsFile(m, path); err != nil {
		t.Fatal(err)
	}
	if m.State().RelayAvailable {
		t.Fatal("fresh manager shouldn't have a relay")
	}
	if _, err := m.SetRelaySettings("relay.example.com", ""); err == nil {
		t.Fatal("a relay without a key should be refused")
	}
	if _, err := m.SetRelaySettings("https://relay.example.com", "  sekrit "); err != nil {
		t.Fatal(err)
	}
	if !m.State().RelayAvailable {
		t.Fatal("relay should be available once configured")
	}

	m2 := NewManager(nil, RelaySettings{})
	if err := UseSettingsFile(m2, path); err != nil {
		t.Fatal(err)
	}
	if got := m2.RelaySettings(); got != (RelaySettings{URL: "wss://relay.example.com", Key: "sekrit"}) {
		t.Fatalf("reloaded settings = %+v", got)
	}

	if _, err := m2.SetRelaySettings("", "ignored"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "sekrit") || m2.State().RelayAvailable {
		t.Fatalf("clearing should remove the key, file: %s", b)
	}
}

func TestRelayKeyIsEnforced(t *testing.T) {
	url := startFakeRelay(t)
	m := NewManager(nil, RelaySettings{URL: url, Key: "wrong"})
	if _, err := m.Host("GM", ModeRelay); err != errRelayKey {
		t.Fatalf("hosting with a wrong key: got %v, want errRelayKey", err)
	}
	if m.State().Role != RoleNone {
		t.Fatal("failed host should leave the manager idle")
	}

	if _, err := m.TestRelay(url, "wrong"); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("TestRelay with a wrong key: %v", err)
	}
	if msg, err := m.TestRelay(url, fakeKey); err != nil || !strings.Contains(msg, "accepted") {
		t.Fatalf("TestRelay with the right key: %q %v", msg, err)
	}
}

func TestRealRelayKey(t *testing.T) {
	u, key := os.Getenv("ARII_RELAY_URL"), os.Getenv("ARII_RELAY_KEY")
	if u == "" {
		t.Skip("set ARII_RELAY_URL and ARII_RELAY_KEY to test against a running relay")
	}
	m := NewManager(nil, RelaySettings{})
	if _, err := m.TestRelay(u, key); err != nil {
		t.Fatalf("right key rejected: %v", err)
	}
	if _, err := m.TestRelay(u, key+"x"); err == nil {
		t.Fatal("wrong key accepted by the real relay")
	}
	if _, err := m.TestRelay(u, ""); err == nil {
		t.Fatal("empty key accepted by the real relay")
	}
}
