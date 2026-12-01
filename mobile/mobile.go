package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"reflect"
	"sync"

	"arii/internal/roller"
	"arii/internal/session"
)

type EventSink interface {
	OnEvent(name string, data string)
}

type app struct {
	entropy  *roller.Entropy
	sessions *session.Manager
	methods  map[string]reflect.Value
}

var (
	mu  sync.Mutex
	cur *app
)

func Start(dataDir string, sink EventSink) error {
	mu.Lock()
	defer mu.Unlock()
	if cur != nil {
		return nil
	}
	if sink == nil {
		return errors.New("mobile: nil event sink")
	}
	entropy := roller.NewEntropy()
	sessions := session.NewManager(func(event string, data any) {
		b, err := json.Marshal(data)
		if err != nil {
			log.Printf("mobile: encode %s event: %v", event, err)
			return
		}
		sink.OnEvent(event, string(b))
	}, session.RelaySettings{})
	if dataDir != "" {
		if err := session.UseSettingsFile(sessions, filepath.Join(dataDir, "relay.json")); err != nil {
			log.Printf("relay settings: %v", err)
		}
		if err := session.UseSeatFile(sessions, filepath.Join(dataDir, "session.json")); err != nil {
			log.Printf("saved session: %v", err)
		}
	}
	entropy.Start(context.Background())
	cur = &app{
		entropy:  entropy,
		sessions: sessions,
		methods:  bind(roller.NewHybridRoller(entropy), sessions),
	}
	return nil
}

func Resume() {
	if a := get(); a != nil {
		a.entropy.Start(context.Background())
	}
}

func Pause() {
	if a := get(); a != nil {
		a.entropy.Stop()
	}
}

func Stop() {
	mu.Lock()
	a := cur
	cur = nil
	mu.Unlock()
	if a == nil {
		return
	}
	session.Shutdown(a.sessions)
	a.entropy.Stop()
}

func OpenLink(link string) {
	if a := get(); a != nil {
		session.OpenLink(a.sessions, link)
	}
}

func get() *app {
	mu.Lock()
	defer mu.Unlock()
	return cur
}

// Listed by hand because reflect's Method lookup keeps unused methods in the binary.
func bind(r *roller.HybridRoller, m *session.Manager) map[string]reflect.Value {
	const (
		rollerSvc  = "arii/internal/roller.HybridRoller."
		sessionSvc = "arii/internal/session.Manager."
	)
	methods := map[string]reflect.Value{}
	for name, fn := range map[string]any{
		rollerSvc + "ChangeRoll":        r.ChangeRoll,
		rollerSvc + "ExecuteRoll":       r.ExecuteRoll,
		rollerSvc + "GetEntropyStatus":  r.GetEntropyStatus,
		sessionSvc + "AskForRoll":       m.AskForRoll,
		sessionSvc + "BlindRoll":        m.BlindRoll,
		sessionSvc + "ChangeCombat":     m.ChangeCombat,
		sessionSvc + "ChangeRoll":       m.ChangeRoll,
		sessionSvc + "Host":             m.Host,
		sessionSvc + "Join":             m.Join,
		sessionSvc + "KeepRollTo":       m.KeepRollTo,
		sessionSvc + "Leave":            m.Leave,
		sessionSvc + "NewCode":          m.NewCode,
		sessionSvc + "Rejoin":           m.Rejoin,
		sessionSvc + "RelaySettings":    m.RelaySettings,
		sessionSvc + "RemovePlayer":     m.RemovePlayer,
		sessionSvc + "RevealRoll":       m.RevealRoll,
		sessionSvc + "RollInitiative":   m.RollInitiative,
		sessionSvc + "SetDM":            m.SetDM,
		sessionSvc + "SetHostAddress":   m.SetHostAddress,
		sessionSvc + "SetRelaySettings": m.SetRelaySettings,
		sessionSvc + "ShareRoll":        m.ShareRoll,
		sessionSvc + "State":            m.State,
		sessionSvc + "TakeLink":         m.TakeLink,
		sessionSvc + "TestRelay":        m.TestRelay,
	} {
		methods[name] = reflect.ValueOf(fn)
	}
	return methods
}

var errorType = reflect.TypeFor[error]()

func Call(method string, args string) (string, error) {
	a := get()
	if a == nil {
		return "", errors.New("arii is not running")
	}
	fn, ok := a.methods[method]
	if !ok {
		return "", fmt.Errorf("unknown method %q", method)
	}
	var raw []json.RawMessage
	if args != "" {
		if err := json.Unmarshal([]byte(args), &raw); err != nil {
			return "", fmt.Errorf("%s: bad arguments: %w", method, err)
		}
	}
	t := fn.Type()
	if len(raw) != t.NumIn() {
		return "", fmt.Errorf("%s: expected %d arguments, got %d", method, t.NumIn(), len(raw))
	}
	in := make([]reflect.Value, len(raw))
	for i, r := range raw {
		p := reflect.New(t.In(i))
		if err := json.Unmarshal(r, p.Interface()); err != nil {
			return "", fmt.Errorf("%s: argument %d: %w", method, i+1, err)
		}
		in[i] = p.Elem()
	}

	out := fn.Call(in)
	if n := len(out); n > 0 && t.Out(n-1) == errorType {
		if err, _ := out[n-1].Interface().(error); err != nil {
			return "", err
		}
		out = out[:n-1]
	}
	if len(out) == 0 {
		return "", nil
	}
	b, err := json.Marshal(out[0].Interface())
	if err != nil {
		return "", fmt.Errorf("%s: encode result: %w", method, err)
	}
	return string(b), nil
}
