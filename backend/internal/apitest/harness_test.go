// Package apitest exerce l'API entière par HTTP et WebSocket, sur un vrai PostgreSQL.
package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"kizuna/backend/api"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/server"
	"kizuna/backend/internal/store"
	"kizuna/backend/seed"
)

var (
	baseURL  string
	template = fmt.Sprintf("kz_tpl_%d", os.Getpid())
	counter  atomic.Int64
)

func withDB(name string) string {
	u, _ := url.Parse(baseURL)
	u.Path = "/" + name
	return u.String()
}

func adminExec(sql string) error {
	ctx := context.Background()
	c, err := pgx.Connect(ctx, withDB("postgres"))
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	_, err = c.Exec(ctx, sql)
	return err
}

func TestMain(m *testing.M) {
	baseURL = os.Getenv("TEST_DATABASE_URL")
	if baseURL == "" {
		fmt.Println("TEST_DATABASE_URL absent : tests d'intégration NON exécutés")
		if os.Getenv("CI") != "" {
			os.Exit(1)
		}
		os.Exit(0)
	}
	ctx := context.Background()
	if err := adminExec("CREATE DATABASE " + template); err != nil {
		panic(err)
	}
	db, err := store.Open(ctx, withDB(template), 4)
	if err != nil {
		panic(err)
	}
	if err := store.Migrate(ctx, db); err != nil {
		panic(err)
	}
	if err := store.Migrate(ctx, db); err != nil { // une seconde application ne doit rien faire
		panic(err)
	}
	if _, _, err := seed.Load(ctx, db, time.Now()); err != nil {
		panic(err)
	}
	db.Close()
	code := m.Run()
	_ = adminExec("DROP DATABASE IF EXISTS " + template + " WITH (FORCE)")
	os.Exit(code)
}

type env struct {
	t      *testing.T
	db     *pgxpool.Pool
	app    *server.App
	srv    *httptest.Server
	mail   *platform.LogMailer
	offset atomic.Int64
	ctx    context.Context
}

func (e *env) now() time.Time          { return time.Now().Add(time.Duration(e.offset.Load())) }
func (e *env) advance(d time.Duration) { e.offset.Add(int64(d)) }

func newEnv(t *testing.T) *env {
	t.Helper()
	t.Parallel()
	name := fmt.Sprintf("kz_t_%d_%d", os.Getpid(), counter.Add(1))
	if err := adminExec("CREATE DATABASE " + name + " TEMPLATE " + template); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	db, err := store.Open(ctx, withDB(name), 10)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, db: db, mail: &platform.LogMailer{}, ctx: ctx}
	core := &platform.Core{DB: db, Log: slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelError})), Now: e.now, Bus: &platform.LocalBus{}, Limiter: platform.NewMemoryLimiter()}
	e.app = server.New(core, server.Options{Mail: e.mail, Spec: api.Spec})
	e.srv = httptest.NewServer(e.app.Router)
	t.Cleanup(func() {
		cancel()
		e.app.Hub.CloseAll()
		e.srv.Close()
		db.Close()
		_ = adminExec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)")
	})
	return e
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(b []byte) (int, error) { fmt.Print(string(b)); return len(b), nil }

type J = map[string]any

type user struct {
	e               *env
	name, email, id string
	access, refresh string
}

// call exécute une requête et exige le statut attendu.
func (e *env) call(token, method, path string, body any, want int) J {
	e.t.Helper()
	status, out := e.try(token, method, path, body)
	if status != want {
		e.t.Fatalf("%s %s : statut %d, attendu %d : %v", method, path, status, want, out)
	}
	return out
}

func (e *env) try(token, method, path string, body any) (int, J) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+"/api/v1"+path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Error(err)
		return 0, nil
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out J
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func (u *user) do(method, path string, body any, want int) J {
	u.e.t.Helper()
	return u.e.call(u.access, method, path, body, want)
}

const password = "correct horse battery"

func (e *env) register(name string) *user {
	e.t.Helper()
	email := strings.ToLower(name) + "@example.test"
	out := e.call("", "POST", "/auth/register", J{"email": email, "password": password, "username": name, "language": "fr", "timezone": "Africa/Abidjan", "country": "ci"}, 201)
	tk := out["tokens"].(J)
	return &user{e: e, name: name, email: email, id: out["profile"].(J)["id"].(string), access: tk["access_token"].(string), refresh: tk["refresh_token"].(string)}
}

var codeRe = regexp.MustCompile(`[0-9A-Z]{4}-[0-9A-Z]{4}`)

func (e *env) code(email string) string {
	e.t.Helper()
	for i := 0; i < 100; i++ {
		if c := codeRe.FindString(e.mail.Last(email)); c != "" {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("aucun code reçu par " + email)
	return ""
}

func (u *user) verify() *user {
	u.e.t.Helper()
	u.do("POST", "/auth/verify-email", J{"code": u.e.code(u.email)}, 204)
	return u
}

func (e *env) grant(u *user, role string) {
	e.t.Helper()
	if _, err := e.db.Exec(e.ctx, `INSERT INTO user_roles (user_id, role, granted_at) VALUES ($1,$2,now())`, u.id, role); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) scalar(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func num(v any) int { f, _ := v.(float64); return int(f) }

func errCode(j J) string { x, _ := j["error"].(J); s, _ := x["code"].(string); return s }

func (e *env) wantErr(token, method, path string, body any, status int, code string) {
	e.t.Helper()
	if out := e.call(token, method, path, body, status); errCode(out) != code {
		e.t.Fatalf("%s %s : code %q, attendu %q", method, path, errCode(out), code)
	}
}
