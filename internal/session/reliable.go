package session

import "slices"

const (
	// Has to fit in a peer's queue, it's all resent at once.
	outboxMax = 50
	inboxMax  = 4 * outboxMax
)

type ackMsg struct {
	ID string `json:"id"`
}

type outbox struct{ waiting []envelope }

func (o *outbox) add(env envelope) (envelope, bool) {
	if len(o.waiting) >= outboxMax {
		return env, false
	}
	env.ID = newID()
	o.waiting = append(o.waiting, env)
	return env, true
}

func (o *outbox) confirm(ack envelope) {
	if msg, ok := decode[ackMsg](ack); ok {
		o.waiting = slices.DeleteFunc(o.waiting, func(e envelope) bool { return e.ID == msg.ID })
	}
}

type inbox struct {
	ids    []string
	errors map[string]string
}

func (b *inbox) find(id string) (errText string, seen bool) {
	errText, seen = b.errors[id]
	return
}

func (b *inbox) record(id, errText string) {
	if b.errors == nil {
		b.errors = map[string]string{}
	}
	if _, seen := b.errors[id]; !seen {
		b.ids = append(b.ids, id)
		if len(b.ids) > inboxMax {
			delete(b.errors, b.ids[0])
			b.ids = slices.Clone(b.ids[1:])
		}
	}
	b.errors[id] = errText
}
