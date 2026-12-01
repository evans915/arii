package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"
)

const (
	rejoinWithin = 12 * time.Hour
	rejoinTries  = 3
)

type savedSeat struct {
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	PlayerKey string    `json:"playerKey"`
	RollTo    string    `json:"rollTo"`
	Saved     time.Time `json:"saved"`
}

// Each open copy of arii needs its own file, or they'll keep taking the same seat from each other.
// Not a method, so Wails doesn't expose it to the UI.
func UseSeatFile(m *Manager, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seatPath = path
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var s savedSeat
	if err := json.Unmarshal(b, &s); err != nil {
		m.forgetSeatLocked()
		return fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if s.Code == "" || !isHex(s.PlayerKey, 2*playerKeyBytes) || time.Since(s.Saved) > rejoinWithin {
		m.forgetSeatLocked()
		return nil
	}
	m.seat = &s
	m.playerKey = s.PlayerKey
	m.restarted = true
	return nil
}

func (m *Manager) Rejoin() (JoinResult, error) {
	m.mu.Lock()
	if m.seat == nil {
		m.mu.Unlock()
		return JoinResult{}, errors.New("there's no game to rejoin")
	}
	s := *m.seat
	m.mu.Unlock()
	return m.join(s.Code, s.Name, s.RollTo, rejoinTries)
}

// The UI can restart during a session, and can't go back to sharing with everyone.
func (m *Manager) KeepRollTo(to string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != RoleHost && m.role != RoleGuest {
		return
	}
	m.rollTo = to
	if m.role == RoleGuest {
		m.saveSeatLocked()
	}
}

func (m *Manager) saveSeatLocked() {
	if m.seatPath == "" {
		return
	}
	m.seat = &savedSeat{Code: m.joinCode, Name: m.joinName, PlayerKey: m.playerKey, RollTo: m.rollTo, Saved: time.Now()}
	if err := saveJSON(m.seatPath, m.seat); err != nil {
		log.Printf("save seat: %v", err)
	}
}

func (m *Manager) forgetSeatLocked() {
	m.seat = nil
	if m.seatPath == "" {
		return
	}
	if err := os.Remove(m.seatPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("forget seat: %v", err)
	}
}

func (m *Manager) alreadyInLocked(inv invite) bool {
	switch {
	case m.role == RoleHost:
		return bytes.Equal(m.secret, inv.secret)
	case m.role == RoleGuest:
		return m.route.target.Relay && bytes.Equal(m.route.target.Secret, inv.secret)
	case m.seat != nil:
		if saved, err := parseInvite(m.seat.Code); err == nil {
			return bytes.Equal(saved.secret, inv.secret)
		}
		t, err := ParseCode(m.seat.Code)
		return err == nil && t.Relay && bytes.Equal(t.Secret, inv.secret)
	}
	return false
}
