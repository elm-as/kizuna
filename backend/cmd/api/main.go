// Commande api : serveur Kizuna et outils d'exploitation.
//
//	api serve                      démarre le serveur
//	api migrate                    applique les migrations
//	api seed                       charge les œuvres et questions initiales
//	api grant <email> <rôle>       attribue un rôle (premier super_admin)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // les fuseaux restent disponibles dans une image minimale

	"github.com/redis/go-redis/v9"

	"kizuna/backend/api"
	"kizuna/backend/internal/identity"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/server"
	"kizuna/backend/internal/store"
	"kizuna/backend/seed"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	if err := run(); err != nil {
		slog.Error("arrêt", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	production := env("KIZUNA_ENV", "development") == "production"
	db, err := store.Open(ctx, os.Getenv("DATABASE_URL"), 0)
	if err != nil {
		return err
	}
	defer db.Close()
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd != "serve" || env("KIZUNA_AUTO_MIGRATE", "true") == "true" {
		if err := store.Migrate(ctx, db); err != nil {
			return err
		}
	}
	switch cmd {
	case "migrate":
		return nil
	case "seed":
		works, questions, err := seed.Load(ctx, db, time.Now())
		log.Info("données initiales", "works", works, "questions", questions)
		return err
	case "grant":
		if len(os.Args) != 4 || identity.Roles[os.Args[3]] == nil {
			return errors.New("usage : api grant <email> <rôle>")
		}
		tag, err := db.Exec(ctx, `INSERT INTO user_roles (user_id, role, granted_at) SELECT id, $2, now() FROM users WHERE lower(email)=lower($1) AND status='active' ON CONFLICT DO NOTHING`, os.Args[2], os.Args[3])
		if err == nil && tag.RowsAffected() == 0 {
			return errors.New("compte introuvable, ou rôle déjà attribué")
		}
		return err
	case "serve":
	default:
		return fmt.Errorf("commande inconnue : %s", cmd)
	}

	core := &platform.Core{DB: db, Log: log, Now: time.Now, Bus: &platform.LocalBus{}, Limiter: platform.NewMemoryLimiter()}
	if u := os.Getenv("REDIS_URL"); u != "" {
		opt, err := redis.ParseURL(u)
		if err != nil {
			return fmt.Errorf("REDIS_URL invalide: %w", err)
		}
		rdb := redis.NewClient(opt)
		defer rdb.Close()
		bus, err := platform.NewRedisBus(ctx, rdb, log)
		if err != nil {
			return fmt.Errorf("redis injoignable: %w", err)
		}
		core.Bus, core.Limiter = bus, platform.NewRedisLimiter(rdb)
	} else if production {
		log.Warn("REDIS_URL absent : une seule instance doit tourner")
	}

	var mail platform.Mailer = &platform.LogMailer{Log: log}
	if a := os.Getenv("SMTP_ADDR"); a != "" {
		mail = &platform.SMTPMailer{Addr: a, User: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"), From: os.Getenv("SMTP_FROM")}
	} else if production {
		return errors.New("SMTP_ADDR est obligatoire en production")
	}
	opts := server.Options{Mail: mail, TrustProxy: env("KIZUNA_TRUST_PROXY", "false") == "true", Spec: api.Spec}
	if dir := os.Getenv("KIZUNA_ADMIN_DIR"); dir != "" {
		opts.AdminUI = os.DirFS(dir)
	}
	app := server.New(core, opts)
	app.Run(ctx)
	srv := &http.Server{Addr: env("KIZUNA_ADDR", ":8080"), Handler: app.Router, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("serveur prêt", "addr", srv.Addr, "redis", os.Getenv("REDIS_URL") != "", "env", strings.TrimSpace(env("KIZUNA_ENV", "development")))
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Arrêt propre : les duels vivent en base, une autre instance les reprend à la prochaine échéance.
	app.Hub.CloseAll()
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(sctx)
}
