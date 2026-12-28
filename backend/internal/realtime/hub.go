// Package realtime tient les connexions WebSocket. Le canal est descendant : les
// commandes passent par l'API HTTP, qui apporte déjà idempotence, codes d'erreur et limites.
package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"kizuna/backend/internal/platform"
)

const (
	maxPerUser   = 3
	queueSize    = 32
	pingEvery    = 20 * time.Second
	writeTimeout = 10 * time.Second
	recheckEvery = 60 * time.Second
)

type Message struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type client struct {
	out    chan []byte
	cancel context.CancelFunc
}

type Hub struct {
	*platform.Core
	// OnConnect renvoie les messages d'état à envoyer dès l'ouverture (reprise d'un duel).
	OnConnect func(ctx context.Context, userID string) []Message
	// Revalidate vérifie que la session n'a pas été révoquée depuis l'ouverture.
	Revalidate func(ctx context.Context, sessionID string) bool

	mu      sync.Mutex
	clients map[string][]*client
}

func NewHub(core *platform.Core) *Hub {
	h := &Hub{Core: core, clients: map[string][]*client{}}
	core.Bus.Subscribe(h.deliver)
	return h
}

func Send(ctx context.Context, bus platform.Bus, userID string, m Message) {
	if raw, err := json.Marshal(m); err == nil {
		bus.Publish(ctx, userID, raw)
	}
}

func (h *Hub) deliver(userID string, payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.clients[userID] {
		select {
		case c.out <- payload:
		default: // client trop lent : on coupe, il se reconnectera et recevra un état complet
			c.cancel()
		}
	}
}

func (h *Hub) add(userID string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := append(h.clients[userID], c)
	if len(list) > maxPerUser { // la connexion la plus ancienne cède sa place
		list[0].cancel()
		list = list[1:]
	}
	h.clients[userID] = list
}

func (h *Hub) remove(userID string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.clients[userID]
	for i, x := range list {
		if x == c {
			list = append(append([]*client{}, list[:i]...), list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(h.clients, userID)
	} else {
		h.clients[userID] = list
	}
}

func (h *Hub) Count() (users, conns int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, l := range h.clients {
		conns += len(l)
	}
	return len(h.clients), conns
}

// CloseAll est appelé à l'arrêt : les clients se reconnectent à une autre instance.
func (h *Hub) CloseAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, l := range h.clients {
		for _, c := range l {
			c.cancel()
		}
	}
}

func (h *Hub) Routes(rt *platform.Router) {
	rt.Handle("GET", "/api/v1/realtime", platform.User, h.serve)
}

func (h *Hub) serve(w http.ResponseWriter, r *http.Request) error {
	me := platform.Who(r)
	if err := h.Limit(r.Context(), "ws:"+me.UserID, 30, time.Minute); err != nil {
		return err
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return nil // Accept a déjà répondu
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1024)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c := &client{out: make(chan []byte, queueSize), cancel: cancel}
	// S'abonner avant de lire l'état : un changement entre les deux arrive en double plutôt que jamais.
	h.add(me.UserID, c)
	defer h.remove(me.UserID, c)
	ctx = conn.CloseRead(ctx)

	write := func(b []byte) error {
		wctx, done := context.WithTimeout(ctx, writeTimeout)
		defer done()
		return conn.Write(wctx, websocket.MessageText, b)
	}
	hello := append([]Message{{Type: "hello", Data: map[string]any{"heartbeat_ms": pingEvery.Milliseconds()}}}, h.OnConnect(ctx, me.UserID)...)
	for _, m := range hello {
		raw, _ := json.Marshal(m)
		if write(raw) != nil {
			return nil
		}
	}
	ping, check := time.NewTicker(pingEvery), time.NewTicker(recheckEvery)
	defer ping.Stop()
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			conn.Close(websocket.StatusGoingAway, "reconnect")
			return nil
		case b := <-c.out:
			if write(b) != nil {
				return nil
			}
		case <-ping.C:
			pctx, done := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			done()
			if err != nil {
				return nil
			}
		case <-check.C:
			if !h.Revalidate(ctx, me.SessionID) {
				conn.Close(websocket.StatusPolicyViolation, "session revoked")
				return nil
			}
		}
	}
}
