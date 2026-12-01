package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type sink struct {
	mu     sync.Mutex
	events []string
}

func (s *sink) OnEvent(name, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, name+" "+data)
}

func (s *sink) has(prefix string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.events {
		if strings.HasPrefix(e, prefix) {
			return true
		}
	}
	return false
}

func start(t *testing.T) (*sink, string) {
	t.Helper()
	dir := t.TempDir()
	s := &sink{}
	if err := Start(dir, s); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Stop)
	return s, dir
}

func call(t *testing.T, method string, args ...any) string {
	t.Helper()
	b, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Call(method, string(b))
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return out
}

func TestRoll(t *testing.T) {
	start(t)
	req := map[string]any{
		"dice":     []map[string]int{{"count": 4, "sides": 6}},
		"modifier": 2, "keepMode": "highest", "keepCount": 3,
	}
	var resp struct {
		Total int `json:"total"`
		Dice  []struct {
			Sides, Value int
			Dropped      bool
		} `json:"dice"`
	}
	if err := json.Unmarshal([]byte(call(t, "arii/internal/roller.HybridRoller.ExecuteRoll", req)), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Dice) != 4 {
		t.Fatalf("got %d dice, want 4", len(resp.Dice))
	}
	sum, dropped := 2, 0
	for _, d := range resp.Dice {
		if d.Value < 1 || d.Value > 6 {
			t.Fatalf("face %d out of range", d.Value)
		}
		if d.Dropped {
			dropped++
		} else {
			sum += d.Value
		}
	}
	if dropped != 1 || sum != resp.Total {
		t.Fatalf("dropped=%d sum=%d total=%d", dropped, sum, resp.Total)
	}
	if !strings.Contains(call(t, "arii/internal/roller.HybridRoller.GetEntropyStatus"), `"label"`) {
		t.Fatal("status has no label")
	}
}

func TestSessionCalls(t *testing.T) {
	s, dir := start(t)
	if st := call(t, "arii/internal/session.Manager.State"); !strings.Contains(st, `"role":""`) {
		t.Fatalf("idle state = %s", st)
	}

	if _, err := Call("arii/internal/session.Manager.SetRelaySettings", `["ws://relay.example.com","k"]`); err == nil {
		t.Fatal("insecure relay URL accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "relay.json")); !os.IsNotExist(err) {
		t.Fatalf("relay.json written for a rejected relay: %v", err)
	}
	call(t, "arii/internal/session.Manager.SetRelaySettings", "relay.example.com", "k")
	if b, err := os.ReadFile(filepath.Join(dir, "relay.json")); err != nil || !strings.Contains(string(b), "wss://relay.example.com") {
		t.Fatalf("relay.json = %q, %v", b, err)
	}
	if st := call(t, "arii/internal/session.Manager.State"); !strings.Contains(st, `"relayAvailable":true`) {
		t.Fatalf("state after relay saved = %s", st)
	}
	call(t, "arii/internal/session.Manager.SetRelaySettings", "", "")

	st := call(t, "arii/internal/session.Manager.Host", "Ann", "direct")
	if !strings.Contains(st, `"role":"host"`) || !strings.Contains(st, `"mode":"direct"`) {
		t.Fatalf("host state = %s", st)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !s.has("session:state ") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !s.has("session:state ") {
		t.Fatalf("no session:state event; got %v", s.events)
	}
	call(t, "arii/internal/session.Manager.Leave")
	if st := call(t, "arii/internal/session.Manager.State"); !strings.Contains(st, `"role":""`) {
		t.Fatalf("state after leave = %s", st)
	}
}

func TestCallErrors(t *testing.T) {
	start(t)
	if _, err := Call("arii/internal/session.Manager.Nope", "[]"); err == nil {
		t.Fatal("unknown method accepted")
	}
	if _, err := Call("arii/internal/session.Manager.Host", `["only one"]`); err == nil || !strings.Contains(err.Error(), "expected 2") {
		t.Fatalf("wrong arg count: %v", err)
	}
	if _, err := Call("arii/internal/session.Manager.Join", `["", "Bo"]`); err == nil {
		t.Fatal("empty code accepted")
	}
}

func TestHandlesAllBindings(t *testing.T) {
	start(t)
	files, err := filepath.Glob("../frontend/bindings/arii/internal/*/*.ts")
	if err != nil || len(files) == 0 {
		t.Fatalf("no generated bindings found (run: make bindings): %v", err)
	}
	byName := regexp.MustCompile(`\$Call\.ByName\("([^"]+)"`)
	found := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "$Call.ByID(") {
			t.Errorf("%s calls methods by ID; generate bindings with -names", f)
		}
		for _, m := range byName.FindAllStringSubmatch(string(src), -1) {
			found++
			if _, ok := get().methods[m[1]]; !ok {
				t.Errorf("%s calls %s, which mobile.Call doesn't have", f, m[1])
			}
		}
	}
	if found == 0 {
		t.Fatal("no binding calls found")
	}
}
