// Package server assemble les domaines en une application.
package server

import (
	"context"
	"io/fs"
	"net/http"
	"time"

	"kizuna/backend/internal/admin"
	"kizuna/backend/internal/duel"
	"kizuna/backend/internal/identity"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/progression"
	"kizuna/backend/internal/quiz"
	"kizuna/backend/internal/ranking"
	"kizuna/backend/internal/realtime"
	"kizuna/backend/internal/social"
)

type App struct {
	Core     *platform.Core
	Router   *platform.Router
	Hub      *realtime.Hub
	Identity *identity.Service
	Quiz     *quiz.Service
	Duels    *duel.Service
}

type Options struct {
	Mail       platform.Mailer
	TrustProxy bool
	AdminUI    fs.FS // nil : interface d'administration non servie
	Spec       []byte
}

func New(core *platform.Core, o Options) *App {
	id := &identity.Service{Core: core, Mail: o.Mail}
	rt := platform.NewRouter(core, id.Authenticate)
	rt.TrustProxy = o.TrustProxy
	id.IP = rt.ClientIP
	pr := &progression.Service{Core: core}
	qz := &quiz.Service{Core: core, Progress: pr}
	du := &duel.Service{Core: core, Progress: pr}
	hub := realtime.NewHub(core)
	hub.OnConnect = du.Resume
	hub.Revalidate = id.SessionActive
	so := &social.Service{Core: core}
	rk := &ranking.Service{Core: core, Progress: pr, Quiz: qz}
	ad := &admin.Service{Core: core, IP: rt.ClientIP, Hub: hub}
	for _, d := range []interface{ Routes(*platform.Router) }{id, pr, qz, du, hub, so, rk, ad} {
		d.Routes(rt)
	}
	mux := rt.Mux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if core.DB.Ping(ctx) != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready"))
	})
	mux.HandleFunc("GET /api/v1/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(o.Spec)
	})
	if o.AdminUI != nil {
		files := http.StripPrefix("/admin/", http.FileServerFS(o.AdminUI))
		mux.HandleFunc("GET /admin/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' https: data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_ = platform.JSON(w, http.StatusNotFound, map[string]any{"error": platform.NotFound("route")})
	})
	return &App{Core: core, Router: rt, Hub: hub, Identity: id, Quiz: qz, Duels: du}
}

// Run lance les tâches de fond. Toutes tolèrent plusieurs instances simultanées.
func (a *App) Run(ctx context.Context) {
	go a.Core.Every(ctx, "duel.tick", 200*time.Millisecond, a.Duels.Tick)
	go a.Core.Every(ctx, "duel.match", time.Second, a.Duels.Match)
	go a.Core.Every(ctx, "quiz.sweep", 10*time.Minute, a.Quiz.Sweep)
	go a.Core.Every(ctx, "identity.purge", time.Hour, a.Identity.Purge)
}
