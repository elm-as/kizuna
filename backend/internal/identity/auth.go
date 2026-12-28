package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/store"
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 60 * 24 * time.Hour
	codeTTL    = 20 * time.Minute
	// Une réponse de rotation perdue sur un réseau mobile ne doit pas déconnecter :
	// pendant ce délai, présenter à nouveau l'ancien jeton n'est pas traité comme un vol.
	reuseGrace = 30 * time.Second
)

type Service struct {
	*platform.Core
	Mail platform.Mailer
	// IP lit l'adresse du client ; fourni par le routeur, qui connaît le proxy.
	IP func(*http.Request) string
}

type tokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

type authResponse struct {
	Tokens  tokenPair `json:"tokens"`
	Profile Me        `json:"profile"`
}

func (s *Service) Routes(rt *platform.Router) {
	rt.Handle("POST", "/api/v1/auth/register", platform.Public, s.register)
	rt.Handle("POST", "/api/v1/auth/login", platform.Public, s.login)
	rt.Handle("POST", "/api/v1/auth/refresh", platform.Public, s.refresh)
	rt.Handle("POST", "/api/v1/auth/logout", platform.User, s.logout)
	rt.Handle("POST", "/api/v1/auth/verify-email", platform.User, s.verifyEmail)
	rt.Handle("POST", "/api/v1/auth/verify-email/resend", platform.User, s.resendVerification)
	rt.Handle("POST", "/api/v1/auth/password/forgot", platform.Public, s.forgotPassword)
	rt.Handle("POST", "/api/v1/auth/password/reset", platform.Public, s.resetPassword)
	rt.Handle("GET", "/api/v1/users/me", platform.User, s.getMe)
	rt.Handle("PATCH", "/api/v1/users/me", platform.User, s.updateMe)
	rt.Handle("DELETE", "/api/v1/users/me", platform.User, s.deleteMe)
	rt.Handle("GET", "/api/v1/users/me/export", platform.User, s.exportMe)
	rt.Handle("GET", "/api/v1/profiles/{username}", platform.User, s.publicProfile)
}

// Authenticate résout un jeton d'accès. Une seule requête indexée : une
// révocation ou une suspension prend effet immédiatement.
func (s *Service) Authenticate(ctx context.Context, bearer string) (*platform.Principal, error) {
	unauthorized := platform.Err(http.StatusUnauthorized, "unauthorized", "missing, invalid or expired access token")
	if bearer == "" || len(bearer) > 128 {
		return nil, unauthorized
	}
	var p platform.Principal
	var status string
	var until *time.Time
	var roles []string
	now := s.Now()
	err := s.DB.QueryRow(ctx, `
		SELECT u.id, s.id, p.language, u.email_verified_at IS NOT NULL, u.status, u.suspended_until,
		       ARRAY(SELECT role FROM user_roles r WHERE r.user_id = u.id)
		FROM access_tokens t
		JOIN sessions s ON s.id = t.session_id AND s.revoked_at IS NULL
		JOIN users u ON u.id = s.user_id
		JOIN profiles p ON p.user_id = u.id
		WHERE t.hash = $1 AND t.expires_at > $2`, platform.HashToken(bearer), now).
		Scan(&p.UserID, &p.SessionID, &p.Language, &p.EmailVerified, &status, &until, &roles)
	if store.NoRows(err) {
		return nil, unauthorized
	}
	if err != nil {
		return nil, err
	}
	if err := checkStatus(status, until, now); err != nil {
		return nil, err
	}
	p.Permissions = Permissions(roles)
	return &p, nil
}

func checkStatus(status string, until *time.Time, now time.Time) error {
	if status == "suspended" && (until == nil || until.After(now)) {
		e := platform.Forbidden("account_suspended", "this account is suspended")
		if until != nil {
			e.Fields = map[string]string{"until": until.Format(time.RFC3339)}
		}
		return e
	}
	if status == "deleted" {
		return platform.Err(http.StatusUnauthorized, "unauthorized", "account deleted")
	}
	return nil
}

type deviceInfo struct {
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

func (s *Service) openSession(ctx context.Context, q store.Querier, userID string, d deviceInfo) (tokenPair, error) {
	if d.Platform != "ios" && d.Platform != "android" && d.Platform != "web" {
		d.Platform = "other"
	}
	if r := []rune(d.DeviceName); len(r) > 80 {
		d.DeviceName = string(r[:80])
	}
	id, now := platform.NewID(), s.Now()
	if _, err := q.Exec(ctx, `INSERT INTO sessions (id, user_id, device_name, platform, created_at, last_seen_at) VALUES ($1,$2,$3,$4,$5,$5)`,
		id, userID, d.DeviceName, d.Platform, now); err != nil {
		return tokenPair{}, err
	}
	return s.issue(ctx, q, id)
}

func (s *Service) issue(ctx context.Context, q store.Querier, sessionID string) (tokenPair, error) {
	at, ah := platform.NewToken()
	rf, rh := platform.NewToken()
	now := s.Now()
	if _, err := q.Exec(ctx, `INSERT INTO access_tokens (hash, session_id, expires_at) VALUES ($1,$2,$3)`, ah, sessionID, now.Add(accessTTL)); err != nil {
		return tokenPair{}, err
	}
	if _, err := q.Exec(ctx, `INSERT INTO refresh_tokens (hash, session_id, expires_at) VALUES ($1,$2,$3)`, rh, sessionID, now.Add(refreshTTL)); err != nil {
		return tokenPair{}, err
	}
	return tokenPair{at, rf, int(accessTTL.Seconds())}, nil
}

func (s *Service) register(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Username string `json:"username"`
		Language string `json:"language"`
		Timezone string `json:"timezone"`
		Country  string `json:"country"`
		deviceInfo
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	if err := s.Limit(ctx, "register:"+s.IP(r), 20, time.Hour); err != nil {
		return err
	}
	fields := map[string]string{}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		fields["email"] = "invalid email address"
	}
	if m := validateUsername(in.Username); m != "" {
		fields["username"] = m
	}
	if m := validatePassword(in.Password, in.Username, email); m != "" {
		fields["password"] = m
	}
	if !platform.ValidLanguage(in.Language) {
		in.Language = "en"
	}
	if in.Timezone == "" {
		in.Timezone = "UTC"
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		in.Timezone = "UTC"
	}
	country, ok := normalizeCountry(in.Country)
	if !ok {
		fields["country"] = "ISO 3166-1 alpha-2 code expected"
	}
	if len(fields) > 0 {
		return platform.Invalid(fields)
	}
	hash := HashPassword(in.Password)
	id, now := platform.NewID(), s.Now()
	var out authResponse
	var code string
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, email, password_hash, created_at) VALUES ($1,$2,$3,$4)`, id, email, hash, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO profiles (user_id, username, username_canonical, country, language, timezone, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			id, in.Username, Canonical(in.Username), country, in.Language, in.Timezone, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO player_progress (user_id) VALUES ($1)`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO player_ratings (user_id) VALUES ($1)`, id); err != nil {
			return err
		}
		var err error
		if code, err = s.newCode(ctx, tx, id, "verify_email"); err != nil {
			return err
		}
		if out.Tokens, err = s.openSession(ctx, tx, id, in.deviceInfo); err != nil {
			return err
		}
		out.Profile, err = s.loadMe(ctx, tx, id)
		return err
	})
	switch {
	case store.Violates(err, "users_email_key"):
		return platform.Conflict("email_taken", "an account already uses this email")
	case store.Violates(err, "profiles_username_canonical_key"):
		return platform.Conflict("username_taken", "this username, or one that looks the same, is taken")
	case err != nil:
		return err
	}
	s.sendCode(ctx, email, in.Language, "verify_email", code)
	return platform.JSON(w, http.StatusCreated, out)
}

func (s *Service) newCode(ctx context.Context, q store.Querier, userID, purpose string) (string, error) {
	if _, err := q.Exec(ctx, `DELETE FROM email_tokens WHERE user_id=$1 AND purpose=$2`, userID, purpose); err != nil {
		return "", err
	}
	code := platform.NewCode(8)
	_, err := q.Exec(ctx, `INSERT INTO email_tokens (hash, user_id, purpose, expires_at) VALUES ($1,$2,$3,$4)`,
		platform.HashToken(purpose+userID+code), userID, purpose, s.Now().Add(codeTTL))
	return code, err
}

func (s *Service) useCode(ctx context.Context, q store.Querier, userID, purpose, code string) error {
	code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
	now := s.Now()
	tag, err := q.Exec(ctx, `UPDATE email_tokens SET used_at=$2 WHERE hash=$1 AND used_at IS NULL AND expires_at > $2`,
		platform.HashToken(purpose+userID+code), now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return platform.Err(http.StatusBadRequest, "invalid_code", "this code is wrong or expired")
	}
	return nil
}

var mailTexts = map[string]map[string][2]string{
	"verify_email": {
		"fr": {"Votre code Kizuna", "Votre code de vérification : %s\n\nIl est valable 20 minutes. Si vous n'avez pas créé de compte, ignorez ce message."},
		"en": {"Your Kizuna code", "Your verification code: %s\n\nIt is valid for 20 minutes. If you did not create an account, ignore this message."},
	},
	"reset_password": {
		"fr": {"Réinitialiser votre mot de passe Kizuna", "Votre code de réinitialisation : %s\n\nIl est valable 20 minutes. Si vous n'êtes pas à l'origine de cette demande, ignorez ce message."},
		"en": {"Reset your Kizuna password", "Your reset code: %s\n\nIt is valid for 20 minutes. If you did not ask for this, ignore this message."},
	},
}

// sendCode part en arrière-plan : la durée de réponse ne révèle pas si le compte
// existe, et une panne SMTP n'annule pas l'inscription (le code peut être renvoyé).
func (s *Service) sendCode(ctx context.Context, email, lang, purpose, code string) {
	t := mailTexts[purpose][lang]
	go func() {
		if err := s.Mail.Send(context.WithoutCancel(ctx), email, t[0], strings.Replace(t[1], "%s", code[:4]+"-"+code[4:], 1)); err != nil {
			s.Log.Error("envoi de courriel en échec", "purpose", purpose, "err", err)
		}
	}()
}

var dummyHash = HashPassword("mot de passe factice pour égaliser les temps")

func (s *Service) login(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		deviceInfo
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := s.Limit(ctx, "login-ip:"+s.IP(r), 60, 10*time.Minute); err != nil {
		return err
	}
	if err := s.Limit(ctx, "login:"+email, 10, 10*time.Minute); err != nil {
		return err
	}
	bad := platform.Err(http.StatusUnauthorized, "invalid_credentials", "wrong email or password")
	var id, hash, status string
	var until *time.Time
	err := s.DB.QueryRow(ctx, `SELECT id, password_hash, status, suspended_until FROM users WHERE lower(email)=$1 AND status <> 'deleted'`, email).
		Scan(&id, &hash, &status, &until)
	if store.NoRows(err) {
		CheckPassword(in.Password, dummyHash)
		return bad
	}
	if err != nil {
		return err
	}
	if len(in.Password) > 1024 || !CheckPassword(in.Password, hash) {
		return bad
	}
	if err := checkStatus(status, until, s.Now()); err != nil {
		return err
	}
	var out authResponse
	if err := store.Tx(ctx, s.DB, func(tx pgx.Tx) (err error) {
		if out.Tokens, err = s.openSession(ctx, tx, id, in.deviceInfo); err != nil {
			return err
		}
		out.Profile, err = s.loadMe(ctx, tx, id)
		return err
	}); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, out)
}

func (s *Service) refresh(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, now := r.Context(), s.Now()
	invalid := platform.Err(http.StatusUnauthorized, "invalid_refresh_token", "sign in again")
	var pair tokenPair
	var result error
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		result = nil
		var sid, status string
		var exp time.Time
		var used, revoked, until *time.Time
		err := tx.QueryRow(ctx, `SELECT t.session_id, t.expires_at, t.used_at, s.revoked_at, u.status, u.suspended_until
			FROM refresh_tokens t JOIN sessions s ON s.id=t.session_id JOIN users u ON u.id=s.user_id
			WHERE t.hash=$1 FOR UPDATE OF t`, platform.HashToken(in.RefreshToken)).Scan(&sid, &exp, &used, &revoked, &status, &until)
		if store.NoRows(err) {
			result = invalid
			return nil
		}
		if err != nil {
			return err
		}
		if revoked != nil || now.After(exp) {
			result = invalid
			return nil
		}
		if err := checkStatus(status, until, now); err != nil {
			result = err
			return nil
		}
		if used != nil && now.Sub(*used) > reuseGrace {
			// Jeton déjà consommé : soit il a été volé, soit le voleur a tourné avant nous. On coupe la session.
			result = invalid
			_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=$2, revoke_reason='refresh_reuse' WHERE id=$1`, sid, now)
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET used_at=coalesce(used_at,$2) WHERE hash=$1`, platform.HashToken(in.RefreshToken), now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET last_seen_at=$2 WHERE id=$1`, sid, now); err != nil {
			return err
		}
		pair, err = s.issue(ctx, tx, sid)
		return err
	})
	if err != nil {
		return err
	}
	if result != nil {
		return result
	}
	return platform.JSON(w, http.StatusOK, pair)
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.DB.Exec(r.Context(), `UPDATE sessions SET revoked_at=$2, revoke_reason='logout' WHERE id=$1`, platform.Who(r).SessionID, s.Now()); err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) verifyEmail(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	if err := s.Limit(ctx, "verify:"+me.UserID, 8, 20*time.Minute); err != nil {
		return err
	}
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.useCode(ctx, tx, me.UserID, "verify_email", in.Code); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE users SET email_verified_at=coalesce(email_verified_at,$2) WHERE id=$1`, me.UserID, s.Now())
		return err
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) resendVerification(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), platform.Who(r)
	if me.EmailVerified {
		return platform.Conflict("already_verified", "email already verified")
	}
	if err := s.Limit(ctx, "resend:"+me.UserID, 3, 20*time.Minute); err != nil {
		return err
	}
	var email string
	if err := s.DB.QueryRow(ctx, `SELECT email FROM users WHERE id=$1`, me.UserID).Scan(&email); err != nil {
		return err
	}
	code, err := s.newCode(ctx, s.DB, me.UserID, "verify_email")
	if err != nil {
		return err
	}
	s.sendCode(ctx, email, me.Language, "verify_email", code)
	return platform.NoContent(w)
}

// forgotPassword répond toujours 204 : l'existence d'un compte n'est pas révélée.
func (s *Service) forgotPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := s.Limit(ctx, "forgot-ip:"+s.IP(r), 20, time.Hour); err != nil {
		return err
	}
	if err := s.Limit(ctx, "forgot:"+email, 3, time.Hour); err != nil {
		return err
	}
	var id, lang string
	err := s.DB.QueryRow(ctx, `SELECT u.id, p.language FROM users u JOIN profiles p ON p.user_id=u.id WHERE lower(u.email)=$1 AND u.status='active'`, email).Scan(&id, &lang)
	if store.NoRows(err) {
		return platform.NoContent(w)
	}
	if err != nil {
		return err
	}
	code, err := s.newCode(ctx, s.DB, id, "reset_password")
	if err != nil {
		return err
	}
	s.sendCode(ctx, email, lang, "reset_password", code)
	return platform.NoContent(w)
}

func (s *Service) resetPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := s.Limit(ctx, "reset:"+email, 8, 20*time.Minute); err != nil {
		return err
	}
	// Contrôlé avant la recherche du compte pour ne pas révéler s'il existe.
	if m := validatePassword(in.NewPassword, "", email); m != "" {
		return platform.Invalid(map[string]string{"new_password": m})
	}
	var id string
	err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE lower(email)=$1 AND status <> 'deleted'`, email).Scan(&id)
	if store.NoRows(err) {
		return platform.Err(http.StatusBadRequest, "invalid_code", "this code is wrong or expired")
	}
	if err != nil {
		return err
	}
	hash, now := HashPassword(in.NewPassword), s.Now()
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.useCode(ctx, tx, id, "reset_password", in.Code); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2, email_verified_at=coalesce(email_verified_at,$3) WHERE id=$1`, id, hash, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=$2, revoke_reason='password_reset' WHERE user_id=$1 AND revoked_at IS NULL`, id, now)
		return err
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

// Audit enregistre une action sensible dans la transaction qui la réalise.
func Audit(ctx context.Context, q store.Querier, now time.Time, actor, action, targetType, targetID string, data any, ip string) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if data == nil {
		raw = []byte("{}")
	}
	_, err = q.Exec(ctx, `INSERT INTO audit_logs (actor_id, action, target_type, target_id, data, ip, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		actor, action, targetType, targetID, raw, ip, now)
	return err
}

// Purge supprime les jetons expirés.
func (s *Service) Purge(ctx context.Context) error {
	for _, t := range []string{"access_tokens", "refresh_tokens", "email_tokens"} {
		if _, err := s.DB.Exec(ctx, `DELETE FROM `+t+` WHERE expires_at < $1`, s.Now().Add(-24*time.Hour)); err != nil {
			return err
		}
	}
	return nil
}

// SessionActive est vérifiée périodiquement par les connexions temps réel.
func (s *Service) SessionActive(ctx context.Context, sessionID string) bool {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.id=$1 AND s.revoked_at IS NULL
		AND NOT (u.status='deleted' OR (u.status='suspended' AND (u.suspended_until IS NULL OR u.suspended_until > $2))))`, sessionID, s.Now()).Scan(&ok)
	return err != nil || ok // une base momentanément indisponible ne coupe pas les duels
}
