// Package platform regroupe les briques techniques partagées par tous les domaines.
package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Core est injecté dans chaque service. Now est remplaçable pour les tests.
type Core struct {
	DB      *pgxpool.Pool
	Log     *slog.Logger
	Now     func() time.Time
	Bus     Bus
	Limiter Limiter
}

func NewID() string { return uuid.Must(uuid.NewV7()).String() }

func ValidID(s string) bool { _, err := uuid.Parse(s); return err == nil && len(s) == 36 }

// NewToken renvoie un secret de 256 bits et son empreinte.
func NewToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, HashToken(t)
}

func HashToken(t string) []byte { h := sha256.Sum256([]byte(t)); return h[:] }

// Alphabet sans caractères ambigus (0/O, 1/I/L, U) : ces codes sont recopiés à la main.
const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTVWXYZ"

func NewCode(n int) string {
	out := make([]byte, 0, n)
	buf := make([]byte, 1)
	for len(out) < n {
		_, _ = rand.Read(buf)
		if int(buf[0]) < 256-256%len(codeAlphabet) { // rejet : évite le biais du modulo
			out = append(out, codeAlphabet[int(buf[0])%len(codeAlphabet)])
		}
	}
	return string(out)
}

// Loc est un texte traduit stocké en jsonb.
type Loc map[string]string

func (l Loc) In(lang string) string {
	if v := l[lang]; v != "" {
		return v
	}
	return l["en"]
}

var Languages = []string{"fr", "en"}

func ValidLanguage(l string) bool { return l == "fr" || l == "en" }

// Every lance fn périodiquement jusqu'à l'annulation du contexte. Une panique
// d'un tour est journalisée sans tuer la boucle.
func (c *Core) Every(ctx context.Context, name string, d time.Duration, fn func(context.Context) error) {
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			func() {
				defer func() {
					if r := recover(); r != nil {
						c.Log.Error("panique dans une tâche", "task", name, "panic", r)
					}
				}()
				if err := fn(ctx); err != nil && ctx.Err() == nil {
					c.Log.Error("tâche en échec", "task", name, "err", err)
				}
			}()
		}
	}
}
