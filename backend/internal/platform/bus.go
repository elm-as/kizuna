package platform

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Bus achemine un message vers toutes les instances, chacune le livrant aux
// connexions de l'utilisateur qu'elle héberge. La perte d'un message est
// tolérée : chaque message temps réel est un instantané complet et numéroté.
type Bus interface {
	Publish(ctx context.Context, userID string, payload []byte)
	Subscribe(fn func(userID string, payload []byte))
}

type LocalBus struct {
	mu  sync.RWMutex
	fns []func(string, []byte)
}

func (b *LocalBus) Publish(_ context.Context, userID string, payload []byte) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, fn := range b.fns {
		fn(userID, payload)
	}
}

func (b *LocalBus) Subscribe(fn func(string, []byte)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fns = append(b.fns, fn)
}

const busChannel = "kizuna:events"

type envelope struct {
	User string          `json:"u"`
	Data json.RawMessage `json:"d"`
}

type RedisBus struct {
	LocalBus
	rdb *redis.Client
	log *slog.Logger
}

func NewRedisBus(ctx context.Context, rdb *redis.Client, log *slog.Logger) (*RedisBus, error) {
	b := &RedisBus{rdb: rdb, log: log}
	sub := rdb.Subscribe(ctx, busChannel)
	if _, err := sub.Receive(ctx); err != nil {
		return nil, err
	}
	go func() {
		defer sub.Close()
		for m := range sub.Channel(redis.WithChannelSize(1024)) {
			var e envelope
			if json.Unmarshal([]byte(m.Payload), &e) == nil {
				b.LocalBus.Publish(ctx, e.User, e.Data)
			}
		}
	}()
	return b, nil
}

func (b *RedisBus) Publish(ctx context.Context, userID string, payload []byte) {
	raw, _ := json.Marshal(envelope{User: userID, Data: payload})
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := b.rdb.Publish(ctx, busChannel, raw).Err(); err != nil {
		// Redis indisponible : on livre au moins aux connexions de cette instance.
		b.log.Warn("bus redis indisponible, livraison locale", "err", err)
		b.LocalBus.Publish(ctx, userID, payload)
	}
}

// Limiter compte les actions par fenêtre fixe.
type Limiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration)
}

type memWindow struct {
	n   int
	end time.Time
}

type MemoryLimiter struct {
	mu sync.Mutex
	m  map[string]*memWindow
}

func NewMemoryLimiter() *MemoryLimiter { return &MemoryLimiter{m: map[string]*memWindow{}} }

func (l *MemoryLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.m) > 50_000 {
		for k, w := range l.m {
			if now.After(w.end) {
				delete(l.m, k)
			}
		}
	}
	w := l.m[key]
	if w == nil || now.After(w.end) {
		w = &memWindow{end: now.Add(window)}
		l.m[key] = w
	}
	w.n++
	return w.n <= limit, time.Until(w.end)
}

type RedisLimiter struct {
	rdb      *redis.Client
	fallback *MemoryLimiter
}

func NewRedisLimiter(rdb *redis.Client) *RedisLimiter {
	return &RedisLimiter{rdb: rdb, fallback: NewMemoryLimiter()}
}

var limitScript = redis.NewScript(`local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}`)

func (l *RedisLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration) {
	res, err := limitScript.Run(ctx, l.rdb, []string{"kizuna:rl:" + key}, window.Milliseconds()).Int64Slice()
	if err != nil || len(res) != 2 {
		return l.fallback.Allow(ctx, key, limit, window)
	}
	return res[0] <= int64(limit), time.Duration(res[1]) * time.Millisecond
}
