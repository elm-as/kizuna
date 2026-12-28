package apitest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/server"
)

// Deux instances partagent base et Redis ; chaque joueur est connecté à la sienne.
func TestDuelAcrossTwoInstances(t *testing.T) {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL absent")
	}
	e := newEnv(t)
	ctx, cancel := context.WithTimeout(e.ctx, 40*time.Second)
	defer cancel()
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	instance := func() *env {
		rdb := redis.NewClient(opt)
		t.Cleanup(func() { rdb.Close() })
		bus, err := platform.NewRedisBus(ctx, rdb, slog.Default())
		if err != nil {
			t.Fatal(err)
		}
		app := server.New(&platform.Core{DB: e.db, Log: slog.Default(), Now: time.Now, Bus: bus, Limiter: platform.NewRedisLimiter(rdb)}, server.Options{Mail: e.mail})
		srv := httptest.NewServer(app.Router)
		t.Cleanup(func() { app.Hub.CloseAll(); srv.Close() })
		app.Run(ctx)
		return &env{t: t, db: e.db, app: app, srv: srv, mail: e.mail, ctx: ctx}
	}
	one, two := instance(), instance()
	suffix := platform.NewCode(6)
	a, b := one.register("Un"+suffix), two.register("Deux"+suffix)
	ca, cb := a.socket(ctx), b.socket(ctx)
	defer ca.CloseNow()
	defer cb.CloseNow()
	code := a.do("POST", "/duels", J{}, 201)["invite_code"]
	b.do("POST", "/duels/join", J{"code": code}, 200)
	next := func(u *user, state string, round int) J {
		c := ca
		if u == b {
			c = cb
		}
		for {
			_, raw, err := c.Read(ctx)
			if err != nil {
				t.Fatalf("%s attendait %s : %v", u.name, state, err)
			}
			var m struct {
				Type string
				Data J
			}
			_ = json.Unmarshal(raw, &m)
			if m.Type == "duel.state" && m.Data["state"] == state && num(m.Data["round"]) == round {
				return m.Data
			}
		}
	}
	for r := 1; r <= 2; r++ {
		va, vb := next(a, "IN_PROGRESS", r), next(b, "IN_PROGRESS", r)
		if va["current"].(J)["prompt"] != vb["current"].(J)["prompt"] {
			t.Fatal("les joueurs ne voient pas la même question")
		}
		sol := e.solveDuel(va["id"].(string), r)
		a.do("POST", "/duels/"+va["id"].(string)+"/answers", J{"round": r, "choice": sol}, 200)
		b.do("POST", "/duels/"+va["id"].(string)+"/answers", J{"round": r, "choice": wrong(sol)}, 200)
		if done := next(b, "ROUND_COMPLETED", r); num(done["opponent"].(J)["score"]) < 100*r {
			t.Fatalf("score adverse non transmis entre instances : %v", done)
		}
	}
}
