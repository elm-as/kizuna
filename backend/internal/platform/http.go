package platform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Error est la seule forme d'erreur renvoyée aux clients. Code est stable et
// sert de clé de traduction côté mobile ; Message aide les développeurs.
type Error struct {
	Status     int               `json:"-"`
	Code       string            `json:"code"`
	Message    string            `json:"message"`
	Fields     map[string]string `json:"fields,omitempty"`
	RequestID  string            `json:"request_id,omitempty"`
	RetryAfter time.Duration     `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func Err(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}
func NotFound(what string) *Error {
	return Err(http.StatusNotFound, "not_found", what+" not found")
}
func Invalid(fields map[string]string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Message: "one or more fields are invalid", Fields: fields}
}
func Conflict(code, msg string) *Error  { return Err(http.StatusConflict, code, msg) }
func Forbidden(code, msg string) *Error { return Err(http.StatusForbidden, code, msg) }

// Principal est l'utilisateur authentifié de la requête.
type Principal struct {
	UserID        string
	SessionID     string
	Language      string
	EmailVerified bool
	Permissions   map[string]bool
}

type ctxKey int

const (
	principalKey ctxKey = iota
	requestIDKey
)

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// Who renvoie l'utilisateur authentifié. Le routeur garantit sa présence sur les routes protégées.
func Who(r *http.Request) *Principal {
	p, _ := r.Context().Value(principalKey).(*Principal)
	return p
}

type Handler func(w http.ResponseWriter, r *http.Request) error

// Access décrit qui peut appeler une route.
type Access struct {
	Public     bool
	Permission string
}

var (
	Public = Access{Public: true}
	User   = Access{}
)

func Perm(p string) Access { return Access{Permission: p} }

type Route struct{ Method, Path string }

type Authenticator func(ctx context.Context, bearer string) (*Principal, error)

type Router struct {
	mux        *http.ServeMux
	core       *Core
	auth       Authenticator
	Routes     []Route
	TrustProxy bool
}

func NewRouter(core *Core, auth Authenticator) *Router {
	return &Router{mux: http.NewServeMux(), core: core, auth: auth}
}

func (rt *Router) Mux() *http.ServeMux { return rt.mux }

func Bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return h[7:]
	}
	return ""
}

func (rt *Router) Handle(method, path string, access Access, h Handler) {
	rt.Routes = append(rt.Routes, Route{method, path})
	rt.mux.HandleFunc(method+" "+path, func(w http.ResponseWriter, r *http.Request) {
		err := func() error {
			if !access.Public {
				p, err := rt.auth(r.Context(), Bearer(r))
				if err != nil {
					return err
				}
				if ok, retry := rt.core.Limiter.Allow(r.Context(), "u:"+p.UserID, 600, time.Minute); !ok {
					return TooMany(retry)
				}
				if access.Permission != "" && !p.Permissions[access.Permission] {
					return Forbidden("forbidden", "missing permission")
				}
				r = r.WithContext(WithPrincipal(r.Context(), p))
			}
			return h(w, r)
		}()
		if err != nil {
			rt.writeError(w, r, err)
		}
	})
}

func TooMany(retry time.Duration) *Error {
	e := Err(http.StatusTooManyRequests, "rate_limited", "too many requests")
	e.RetryAfter = retry
	return e
}

// Limit applique une limite nommée et renvoie une erreur 429 si elle est dépassée.
func (c *Core) Limit(ctx context.Context, key string, n int, window time.Duration) error {
	if ok, retry := c.Limiter.Allow(ctx, key, n, window); !ok {
		return TooMany(retry)
	}
	return nil
}

func (rt *Router) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		if r.Context().Err() != nil {
			return // le client est parti
		}
		rt.core.Log.Error("erreur interne", "err", err, "path", r.URL.Path, "request_id", r.Context().Value(requestIDKey))
		e = Err(http.StatusInternalServerError, "internal", "internal error")
	}
	out := *e
	out.RequestID, _ = r.Context().Value(requestIDKey).(string)
	if e.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(e.RetryAfter.Seconds())+1))
	}
	_ = JSON(w, e.Status, map[string]any{"error": out})
}

func JSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

func NoContent(w http.ResponseWriter) error { w.WriteHeader(http.StatusNoContent); return nil }

func Decode(r *http.Request, v any) error { return DecodeMax(r, v, 64<<10) }

func DecodeMax(r *http.Request, v any, max int64) error {
	d := json.NewDecoder(io.LimitReader(r.Body, max+1))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return Err(http.StatusBadRequest, "malformed_body", "body is not valid JSON for this endpoint: "+err.Error())
	}
	return nil
}

// PathID lit un identifiant de chemin et répond 404 s'il n'est pas un UUID.
func PathID(r *http.Request, name string) (string, error) {
	id := r.PathValue(name)
	if !ValidID(id) {
		return "", NotFound("resource")
	}
	return id, nil
}

// Page est la pagination par curseur, identique sur toutes les listes.
type Page struct {
	Limit  int
	Cursor string
}

func ReadPage(r *http.Request) Page {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if n <= 0 {
		n = 20
	}
	c, _ := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("cursor"))
	return Page{Limit: min(n, 100), Cursor: string(c)}
}

func EncodeCursor(s string) string {
	if s == "" {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

type List[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// ListOf coupe la ligne supplémentaire lue pour savoir s'il existe une page suivante.
func ListOf[T any](items []T, limit int, cursor func(T) string) List[T] {
	if items == nil {
		items = []T{}
	}
	if len(items) > limit {
		items = items[:limit]
		return List[T]{Items: items, NextCursor: EncodeCursor(cursor(items[limit-1]))}
	}
	return List[T]{Items: items}
}

func (rt *Router) ClientIP(r *http.Request) string {
	if rt.TrustProxy {
		// Le dernier maillon est ajouté par notre proxy ; les précédents sont déclaratifs.
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(c int)           { s.status = c; s.ResponseWriter.WriteHeader(c) }
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	id := NewID()
	r = r.WithContext(context.WithValue(r.Context(), requestIDKey, id))
	h := w.Header()
	h.Set("X-Request-Id", id)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Strict-Transport-Security", "max-age=31536000")
	sw := &statusWriter{ResponseWriter: w, status: 200}
	defer func() {
		if rec := recover(); rec != nil {
			rt.core.Log.Error("panique", "panic", rec, "stack", string(debug.Stack()), "request_id", id)
			rt.writeError(sw, r, errors.New("panic"))
		}
		lvl := slog.LevelInfo
		if sw.status >= 500 {
			lvl = slog.LevelError
		}
		// Ni corps, ni jeton, ni paramètres : le journal ne doit contenir aucune donnée personnelle.
		rt.core.Log.Log(r.Context(), lvl, "http", "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds(), "request_id", id)
	}()
	if ok, retry := rt.core.Limiter.Allow(r.Context(), "ip:"+rt.ClientIP(r), 1200, time.Minute); !ok {
		rt.writeError(sw, r, TooMany(retry))
		return
	}
	rt.mux.ServeHTTP(sw, r)
}
