package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type RelaySettings struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

func (s RelaySettings) configured() bool { return s.URL != "" && s.Key != "" }

func NormalizeRelayURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, "://") {
		raw = "wss://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("that doesn't look like a relay address")
	}
	switch u.Scheme {
	case "https", "wss":
		u.Scheme = "wss"
	case "http", "ws":
		// The access key would be sent unencrypted.
		if !isLoopbackHost(u.Hostname()) {
			return "", errors.New("use a secure (https/wss) relay address. Unencrypted ws:// is only allowed for localhost")
		}
		u.Scheme = "ws"
	default:
		return "", errors.New("relay address must start with wss:// or https://")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("relay address should be just the host, like wss://relay.example.com")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (m *Manager) RelaySettings() RelaySettings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.relayCfg
}

func (m *Manager) SetRelaySettings(rawURL, key string) (RelaySettings, error) {
	u, err := NormalizeRelayURL(rawURL)
	if err != nil {
		return RelaySettings{}, err
	}
	key = strings.TrimSpace(key)
	if u != "" && key == "" {
		return RelaySettings{}, errors.New("enter the relay's access key")
	}
	if u == "" {
		key = ""
	}
	cfg := RelaySettings{URL: u, Key: key}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.settingsPath != "" {
		if err := saveJSON(m.settingsPath, cfg); err != nil {
			return RelaySettings{}, fmt.Errorf("couldn't save relay settings: %w", err)
		}
	}
	m.relayCfg = cfg
	m.emitStateLocked()
	return cfg, nil
}

func (m *Manager) TestRelay(rawURL, key string) (string, error) {
	u, err := NormalizeRelayURL(rawURL)
	if err != nil {
		return "", err
	}
	if u == "" {
		return "", errors.New("enter a relay address")
	}
	check := httpURL(u) + "/v1/check"
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, check, nil)
	req.Header.Set("User-Agent", "arii")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("couldn't reach %s. Check the address and your internet connection", hostOf(u))
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent, http.StatusOK:
		return "Connected. The relay accepted your key.", nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return "", errors.New("the relay is up, but it rejected that access key")
	case http.StatusServiceUnavailable:
		return "", errors.New("the relay is up, but has no access keys configured yet (set RELAY_KEYS on the Worker)")
	case http.StatusNotFound:
		return "", errors.New("something answered at that address, but it isn't an arii relay")
	}
	return "", fmt.Errorf("unexpected answer from the relay (HTTP %d)", resp.StatusCode)
}

// Not a method, so Wails doesn't expose it to the UI.
func UseSettingsFile(m *Manager, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settingsPath = path
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg RelaySettings
	if err := json.Unmarshal(b, &cfg); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if cfg.URL, err = NormalizeRelayURL(cfg.URL); err != nil {
		return err
	}
	m.relayCfg = cfg
	return nil
}

func DefaultSettingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "arii", "relay.json"), nil
}

func saveJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	var err error
	for i := 0; i < 5; i++ {
		if err = os.Rename(tmp, path); err == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	os.Remove(tmp)
	return err
}
