package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	relayPing     = 30 * time.Second
	relayIdle     = 75 * time.Second
	wsChunk       = 64 << 10
	reconnectBase = 2 * time.Second
	reconnectMax  = 30 * time.Second
)

const (
	closeNoSession = 4404
	closeConflict  = 4409
	closeHostLeft  = 4410
	closeTooBig    = 4413
	closeFull      = 4429
)

var relayDialer = &websocket.Dialer{
	HandshakeTimeout: dialTimeout,
	Proxy:            http.ProxyFromEnvironment,
}

func relayEndpoint(base, path string) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || (u.Scheme != "wss" && u.Scheme != "ws") || u.Host == "" {
		return "", fmt.Errorf("bad relay URL %q", base)
	}
	return u.String() + path, nil
}

var errRelayKey = errors.New("the relay rejected the access key. Check Relay settings (the key may have been changed)")

func dialRelay(cfg RelaySettings, path string) (*websocket.Conn, http.Header, error) {
	endpoint, err := relayEndpoint(cfg.URL, path)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	hdr := http.Header{"User-Agent": {"arii"}, "Authorization": {"Bearer " + cfg.Key}}
	ws, resp, err := relayDialer.DialContext(ctx, endpoint, hdr)
	status := 0
	if resp != nil {
		status = resp.StatusCode
		if resp.Body != nil {
			resp.Body.Close()
		}
	}
	if err != nil {
		switch status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, nil, errRelayKey
		case http.StatusServiceUnavailable:
			return nil, nil, errors.New("the relay has no access keys configured yet")
		}
		return nil, nil, fmt.Errorf("couldn't reach the relay (%s). Check your internet connection", hostOf(cfg.URL))
	}
	ws.SetReadLimit(1 << 20)
	return ws, resp.Header, nil
}

func hostOf(base string) string {
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		return u.Host
	}
	return base
}

func closeReason(err error) (string, bool) {
	var ce *websocket.CloseError
	if !errors.As(err, &ce) {
		return "", false
	}
	switch ce.Code {
	case closeNoSession:
		return "no session with that code is running. The host may have ended it", true
	case closeFull:
		return "the table is full", true
	case closeHostLeft:
		return "the host left", true
	case closeTooBig:
		return "the relay dropped an oversized message", true
	}
	return "", false
}

func hostLeft(err error) bool { return websocket.IsCloseError(err, closeHostLeft) }

func dialRelayGuest(cfg RelaySettings, secret []byte) (net.Conn, error) {
	ws, _, err := dialRelay(cfg, "/v1/join/"+roomID(secret))
	if err != nil {
		return nil, err
	}
	ws.SetReadDeadline(time.Now().Add(handshakeTimeout))
	mt, msg, err := ws.ReadMessage()
	if err != nil {
		ws.Close()
		if reason, ok := closeReason(err); ok {
			return nil, errors.New(reason)
		}
		return nil, errors.New("the host didn't answer through the relay. They may have lost their connection")
	}
	if mt != websocket.TextMessage || string(msg) != "ready" {
		ws.Close()
		return nil, errors.New("unexpected reply from the relay")
	}
	ws.SetReadDeadline(time.Time{})
	return newWSConn(ws), nil
}

type relayHost struct {
	cfg    RelaySettings
	room   string
	accept func(net.Conn)
	notify func(msg string)

	invites bool

	mu      sync.Mutex
	ws      *websocket.Conn
	stopped bool
	done    chan struct{}
}

func startRelayHost(cfg RelaySettings, secret []byte, accept func(net.Conn), notify func(string)) (*relayHost, error) {
	rh := &relayHost{cfg: cfg, room: roomID(secret), accept: accept, notify: notify, done: make(chan struct{})}
	ws, hdr, err := dialRelay(cfg, "/v1/host/"+rh.room)
	if err != nil {
		return nil, err
	}
	rh.ws = ws
	rh.invites = hdr.Get(relayInvites) != ""
	go rh.run(ws)
	return rh, nil
}

func (rh *relayHost) stop() {
	rh.mu.Lock()
	defer rh.mu.Unlock()
	if rh.stopped {
		return
	}
	rh.stopped = true
	close(rh.done)
	if rh.ws != nil {
		closeWS(rh.ws)
	}
}

func (rh *relayHost) run(ws *websocket.Conn) {
	backoff := reconnectBase
	warned := false
	for {
		replaced := rh.serve(ws)
		if replaced {
			return
		}
		for {
			select {
			case <-rh.done:
				return
			case <-time.After(backoff):
			}
			next, _, err := dialRelay(rh.cfg, "/v1/host/"+rh.room)
			if err == nil {
				rh.mu.Lock()
				if rh.stopped {
					rh.mu.Unlock()
					closeWS(next)
					return
				}
				rh.ws = next
				rh.mu.Unlock()
				if warned {
					rh.notify("")
				}
				ws, backoff, warned = next, reconnectBase, false
				break
			}
			if !warned {
				rh.notify("Lost the connection to the relay. Players already at the table can keep rolling; new players can't join until it's back. Retrying…")
				warned = true
			}
			backoff = min(backoff*2, reconnectMax)
		}
	}
}

func (rh *relayHost) serve(ws *websocket.Conn) (replaced bool) {
	stopPing := make(chan struct{})
	defer close(stopPing)
	go func() {
		t := time.NewTicker(relayPing)
		defer t.Stop()
		for {
			select {
			case <-stopPing:
				return
			case <-t.C:
				ws.SetWriteDeadline(time.Now().Add(writeTimeout))
				if ws.WriteMessage(websocket.TextMessage, []byte("ping")) != nil {
					ws.Close()
					return
				}
			}
		}
	}()

	for {
		ws.SetReadDeadline(time.Now().Add(relayIdle))
		mt, msg, err := ws.ReadMessage()
		if err != nil {
			ws.Close()
			var ce *websocket.CloseError
			return errors.As(err, &ce) && ce.Code == closeConflict
		}
		if mt != websocket.TextMessage || string(msg) == "pong" {
			continue
		}
		var ann struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if json.Unmarshal(msg, &ann) != nil || ann.Type != "guest" || !isHex(ann.ID, 16) {
			continue
		}
		go rh.pair(ann.ID)
	}
}

func (rh *relayHost) pair(id string) {
	ws, _, err := dialRelay(rh.cfg, "/v1/accept/"+rh.room+"/"+id)
	if err != nil {
		return
	}
	rh.accept(newWSConn(ws))
}

func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func closeWS(ws *websocket.Conn) {
	ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	ws.Close()
}

type wsConn struct {
	ws  *websocket.Conn
	r   io.Reader
	wmu sync.Mutex
}

func newWSConn(ws *websocket.Conn) *wsConn { return &wsConn{ws: ws} }

func (c *wsConn) Read(p []byte) (int, error) {
	for {
		if c.r == nil {
			mt, r, err := c.ws.NextReader()
			if err != nil {
				return 0, err
			}
			if mt != websocket.BinaryMessage {
				continue
			}
			c.r = r
		}
		n, err := c.r.Read(p)
		if err == io.EOF {
			c.r = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (c *wsConn) Write(p []byte) (int, error) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	written := 0
	for len(p) > 0 {
		n := min(len(p), wsChunk)
		if err := c.ws.WriteMessage(websocket.BinaryMessage, p[:n]); err != nil {
			return written, err
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

func (c *wsConn) Close() error {
	closeWS(c.ws)
	return nil
}

func (c *wsConn) LocalAddr() net.Addr  { return c.ws.LocalAddr() }
func (c *wsConn) RemoteAddr() net.Addr { return c.ws.RemoteAddr() }

func (c *wsConn) SetDeadline(t time.Time) error {
	if err := c.ws.SetReadDeadline(t); err != nil {
		return err
	}
	return c.ws.SetWriteDeadline(t)
}
func (c *wsConn) SetReadDeadline(t time.Time) error  { return c.ws.SetReadDeadline(t) }
func (c *wsConn) SetWriteDeadline(t time.Time) error { return c.ws.SetWriteDeadline(t) }
