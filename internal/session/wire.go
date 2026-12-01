package session

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
)

// guest -> host: magic | guestNonce
// host -> guest: hostNonce
// Then length-prefixed AES-256-GCM frames, with a key for each direction:
// HMAC-SHA256(secret, label | guestNonce | hostNonce)
const (
	magic     = "ARII/1\n"
	nonceLen  = 16
	maxFrame  = 1 << 20
	labelC2H  = "arii guest->host"
	labelH2C  = "arii host->guest"
	gcmNonceN = 12
)

var errBadFrame = errors.New("session: unreadable message (wrong join code?)")

type wire struct {
	conn net.Conn
	r    *bufio.Reader

	send, recv   cipher.AEAD
	sendN, recvN uint64
	wmu          sync.Mutex
}

func deriveAEAD(secret []byte, label string, guestNonce, hostNonce []byte) cipher.AEAD {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(label))
	mac.Write(guestNonce)
	mac.Write(hostNonce)
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return aead
}

func guestHandshake(conn net.Conn, secret []byte) (*wire, error) {
	gn := make([]byte, nonceLen)
	if _, err := rand.Read(gn); err != nil {
		return nil, err
	}
	if _, err := conn.Write(append([]byte(magic), gn...)); err != nil {
		return nil, err
	}
	r := bufio.NewReader(conn)
	hn := make([]byte, nonceLen)
	if _, err := io.ReadFull(r, hn); err != nil {
		return nil, err
	}
	return &wire{
		conn: conn, r: r,
		send: deriveAEAD(secret, labelC2H, gn, hn),
		recv: deriveAEAD(secret, labelH2C, gn, hn),
	}, nil
}

func hostHandshake(conn net.Conn, secret []byte) (*wire, error) {
	r := bufio.NewReader(conn)
	hello := make([]byte, len(magic)+nonceLen)
	if _, err := io.ReadFull(r, hello); err != nil {
		return nil, err
	}
	if string(hello[:len(magic)]) != magic {
		return nil, errors.New("session: not an arii client")
	}
	gn := hello[len(magic):]
	hn := make([]byte, nonceLen)
	if _, err := rand.Read(hn); err != nil {
		return nil, err
	}
	if _, err := conn.Write(hn); err != nil {
		return nil, err
	}
	return &wire{
		conn: conn, r: r,
		send: deriveAEAD(secret, labelH2C, gn, hn),
		recv: deriveAEAD(secret, labelC2H, gn, hn),
	}, nil
}

// Safe to count from 0 because every connection gets new keys.
func counterNonce(n uint64) []byte {
	b := make([]byte, gcmNonceN)
	binary.BigEndian.PutUint64(b[gcmNonceN-8:], n)
	return b
}

type envelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`

	ID string `json:"id,omitempty"`
	DM string `json:"dm,omitempty"`
}

func decode[T any](env envelope) (T, bool) {
	var data T
	err := json.Unmarshal(env.Data, &data)
	return data, err == nil
}

func newEnvelope(typ string, data any) envelope {
	if data == nil {
		return envelope{Type: typ}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		panic(fmt.Sprintf("session: marshal %s: %v", typ, err))
	}
	return envelope{Type: typ, Data: raw}
}

func (w *wire) write(env envelope) error {
	pt, err := json.Marshal(env)
	if err != nil {
		return err
	}
	w.wmu.Lock()
	defer w.wmu.Unlock()
	ct := w.send.Seal(nil, counterNonce(w.sendN), pt, nil)
	w.sendN++
	frame := make([]byte, 4, 4+len(ct))
	binary.BigEndian.PutUint32(frame, uint32(len(ct)))
	_, err = w.conn.Write(append(frame, ct...))
	return err
}

func (w *wire) read() (envelope, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(w.r, hdr[:]); err != nil {
		return envelope{}, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > maxFrame+uint32(w.recv.Overhead()) {
		return envelope{}, errBadFrame
	}
	ct := make([]byte, n)
	if _, err := io.ReadFull(w.r, ct); err != nil {
		return envelope{}, err
	}
	pt, err := w.recv.Open(nil, counterNonce(w.recvN), ct, nil)
	if err != nil {
		return envelope{}, errBadFrame
	}
	w.recvN++
	var env envelope
	if err := json.Unmarshal(pt, &env); err != nil {
		return envelope{}, errBadFrame
	}
	return env, nil
}
