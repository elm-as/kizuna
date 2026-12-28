package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/store"
)

// Avatars dessinés par l'application : aucun envoi de fichier, donc aucune modération d'image nécessaire.
var Avatars = []string{"ronin", "kitsune", "oni", "tengu", "neko", "ryu", "karasu", "tanuki"}

const timezoneCooldown = 7 * 24 * time.Hour

// Me est la vue privée du profil : seul son propriétaire la reçoit.
type Me struct {
	ID             string    `json:"id"`
	Username       string    `json:"username"`
	Email          string    `json:"email"`
	EmailVerified  bool      `json:"email_verified"`
	Bio            string    `json:"bio"`
	Avatar         string    `json:"avatar"`
	Country        *string   `json:"country"`
	Language       string    `json:"language"`
	Timezone       string    `json:"timezone"`
	Visibility     string    `json:"visibility"`
	FavoriteGenres []string  `json:"favorite_genres"`
	JoinedAt       time.Time `json:"joined_at"`
	Permissions    []string  `json:"permissions"`
}

func (s *Service) loadMe(ctx context.Context, q store.Querier, id string) (Me, error) {
	var m Me
	var roles []string
	err := q.QueryRow(ctx, `SELECT u.id, p.username, u.email, u.email_verified_at IS NOT NULL, p.bio, p.avatar_key, p.country, p.language, p.timezone,
		p.visibility, p.favorite_genres, p.created_at, ARRAY(SELECT role FROM user_roles r WHERE r.user_id=u.id)
		FROM users u JOIN profiles p ON p.user_id=u.id WHERE u.id=$1`, id).
		Scan(&m.ID, &m.Username, &m.Email, &m.EmailVerified, &m.Bio, &m.Avatar, &m.Country, &m.Language, &m.Timezone, &m.Visibility, &m.FavoriteGenres, &m.JoinedAt, &roles)
	m.Permissions = []string{}
	for p := range Permissions(roles) {
		m.Permissions = append(m.Permissions, p)
	}
	slices.Sort(m.Permissions)
	return m, err
}

func (s *Service) getMe(w http.ResponseWriter, r *http.Request) error {
	m, err := s.loadMe(r.Context(), s.DB, platform.Who(r).UserID)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, m)
}

func normalizeCountry(c string) (*string, bool) {
	if c == "" {
		return nil, true
	}
	c = strings.ToUpper(c)
	if len(c) != 2 || c[0] < 'A' || c[0] > 'Z' || c[1] < 'A' || c[1] > 'Z' {
		return nil, false
	}
	return &c, true
}

func (s *Service) updateMe(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Bio            *string   `json:"bio"`
		Avatar         *string   `json:"avatar"`
		Country        *string   `json:"country"`
		Language       *string   `json:"language"`
		Timezone       *string   `json:"timezone"`
		Visibility     *string   `json:"visibility"`
		FavoriteGenres *[]string `json:"favorite_genres"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me, now := r.Context(), platform.Who(r), s.Now()
	fields := map[string]string{}
	if in.Bio != nil && utf8.RuneCountInString(*in.Bio) > 280 {
		fields["bio"] = "at most 280 characters"
	}
	if in.Avatar != nil && !slices.Contains(Avatars, *in.Avatar) {
		fields["avatar"] = "unknown avatar"
	}
	if in.Language != nil && !platform.ValidLanguage(*in.Language) {
		fields["language"] = "unsupported language"
	}
	if in.Visibility != nil && !slices.Contains([]string{"public", "friends", "private"}, *in.Visibility) {
		fields["visibility"] = "public, friends or private"
	}
	if in.FavoriteGenres != nil && len(*in.FavoriteGenres) > 10 {
		fields["favorite_genres"] = "at most 10"
	}
	var country *string
	if in.Country != nil {
		var ok bool
		if country, ok = normalizeCountry(*in.Country); !ok {
			fields["country"] = "ISO 3166-1 alpha-2 code expected"
		}
	}
	if in.Timezone != nil {
		if _, err := time.LoadLocation(*in.Timezone); err != nil || *in.Timezone == "" || *in.Timezone == "Local" {
			fields["timezone"] = "unknown IANA time zone"
		}
	}
	if len(fields) > 0 {
		return platform.Invalid(fields)
	}
	var out Me
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if in.Timezone != nil {
			// Changer de fuseau déplace minuit : on limite la fréquence pour qu'on ne puisse pas gonfler une série de jours.
			tag, err := tx.Exec(ctx, `UPDATE profiles SET timezone=$2, timezone_changed_at=$3 WHERE user_id=$1 AND timezone <> $2
				AND (timezone_changed_at IS NULL OR timezone_changed_at < $4)`, me.UserID, *in.Timezone, now, now.Add(-timezoneCooldown))
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var cur string
				if err := tx.QueryRow(ctx, `SELECT timezone FROM profiles WHERE user_id=$1`, me.UserID).Scan(&cur); err != nil {
					return err
				}
				if cur != *in.Timezone {
					return platform.Conflict("timezone_cooldown", "the time zone can change once every 7 days")
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE profiles SET bio=coalesce($2,bio), avatar_key=coalesce($3,avatar_key), language=coalesce($4,language),
			visibility=coalesce($5,visibility), favorite_genres=coalesce($6,favorite_genres), country=CASE WHEN $7 THEN $8 ELSE country END WHERE user_id=$1`,
			me.UserID, in.Bio, in.Avatar, in.Language, in.Visibility, in.FavoriteGenres, in.Country != nil, country); err != nil {
			return err
		}
		var err error
		out, err = s.loadMe(ctx, tx, me.UserID)
		return err
	})
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, out)
}

// PublicProfile ne contient jamais l'adresse, le fuseau ni l'état du compte.
type PublicProfile struct {
	ID             string       `json:"id"`
	Username       string       `json:"username"`
	Avatar         string       `json:"avatar"`
	Bio            string       `json:"bio"`
	Country        *string      `json:"country"`
	JoinedAt       time.Time    `json:"joined_at"`
	FavoriteGenres []string     `json:"favorite_genres"`
	Restricted     bool         `json:"restricted"`
	Relation       string       `json:"relation"` // self, friend, request_sent, request_received, none
	Stats          *PublicStats `json:"stats,omitempty"`
	Achievements   []string     `json:"achievements,omitempty"`
}

type PublicStats struct {
	XP     int64 `json:"xp"`
	Level  int   `json:"level"`
	Rating int   `json:"rating"`
	Duels  int   `json:"duels"`
	Wins   int   `json:"wins"`
	Streak int   `json:"streak"`
}

func (s *Service) publicProfile(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), platform.Who(r)
	var p PublicProfile
	var st PublicStats
	var visibility string
	var status, requestedBy *string
	err := s.DB.QueryRow(ctx, `SELECT p.user_id, p.username, p.avatar_key, p.bio, p.country, p.created_at, p.favorite_genres, p.visibility,
		g.xp, g.level, g.streak_current, r.rating, r.games, r.wins, f.status, f.requested_by::text
		FROM profiles p JOIN users u ON u.id=p.user_id AND u.status <> 'deleted'
		JOIN player_progress g ON g.user_id=p.user_id JOIN player_ratings r ON r.user_id=p.user_id
		LEFT JOIN friendships f ON f.user_low=least(p.user_id,$2::uuid) AND f.user_high=greatest(p.user_id,$2::uuid)
		WHERE lower(p.username)=lower($1)
		  AND NOT EXISTS (SELECT 1 FROM blocks b WHERE (b.blocker_id=p.user_id AND b.blocked_id=$2) OR (b.blocker_id=$2 AND b.blocked_id=p.user_id))`,
		r.PathValue("username"), me.UserID).
		Scan(&p.ID, &p.Username, &p.Avatar, &p.Bio, &p.Country, &p.JoinedAt, &p.FavoriteGenres, &visibility,
			&st.XP, &st.Level, &st.Streak, &st.Rating, &st.Duels, &st.Wins, &status, &requestedBy)
	if store.NoRows(err) {
		return platform.NotFound("profile") // un blocage est indiscernable d'une absence
	}
	if err != nil {
		return err
	}
	p.Relation = "none"
	switch {
	case p.ID == me.UserID:
		p.Relation = "self"
	case status != nil && *status == "accepted":
		p.Relation = "friend"
	case status != nil && *requestedBy == me.UserID:
		p.Relation = "request_sent"
	case status != nil:
		p.Relation = "request_received"
	}
	allowed := p.Relation == "self" || visibility == "public" || (visibility == "friends" && p.Relation == "friend")
	if !allowed {
		p.Restricted, p.Bio, p.Country, p.FavoriteGenres = true, "", nil, []string{}
		return platform.JSON(w, http.StatusOK, p)
	}
	p.Stats = &st
	rows, err := s.DB.Query(ctx, `SELECT code FROM user_achievements WHERE user_id=$1 ORDER BY unlocked_at DESC`, p.ID)
	if err != nil {
		return err
	}
	if p.Achievements, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, p)
}

// deleteMe efface les données personnelles. Les résultats de duels restent, rattachés
// à un compte anonyme, pour ne pas fausser l'historique des adversaires.
func (s *Service) deleteMe(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me, now := r.Context(), platform.Who(r), s.Now()
	if err := s.Limit(ctx, "delete:"+me.UserID, 5, 10*time.Minute); err != nil {
		return err
	}
	var hash string
	if err := s.DB.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, me.UserID).Scan(&hash); err != nil {
		return err
	}
	if !CheckPassword(in.Password, hash) {
		return platform.Forbidden("wrong_password", "wrong password")
	}
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		anon := "x" + strings.ReplaceAll(me.UserID, "-", "")
		if _, err := tx.Exec(ctx, `UPDATE users SET status='deleted', email=$2, password_hash='', deleted_at=$3 WHERE id=$1`, me.UserID, anon, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE profiles SET username=$2, username_canonical=$2, bio='', avatar_key='ronin', country=NULL, timezone='UTC', visibility='private', favorite_genres='{}' WHERE user_id=$1`, me.UserID, anon); err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM sessions WHERE user_id=$1`, `DELETE FROM email_tokens WHERE user_id=$1`, `DELETE FROM user_roles WHERE user_id=$1`,
			`DELETE FROM friendships WHERE user_low=$1 OR user_high=$1`, `DELETE FROM blocks WHERE blocker_id=$1 OR blocked_id=$1`,
			`DELETE FROM notifications WHERE user_id=$1`, `DELETE FROM matchmaking_tickets WHERE user_id=$1`, `DELETE FROM quiz_sessions WHERE user_id=$1`,
			`DELETE FROM leaderboard_entries WHERE user_id=$1`, `DELETE FROM xp_events WHERE user_id=$1`, `DELETE FROM user_counters WHERE user_id=$1`,
			`DELETE FROM user_achievements WHERE user_id=$1`, `DELETE FROM security_signals WHERE user_id=$1`,
			`UPDATE player_ratings SET games=0 WHERE user_id=$1`, `UPDATE reports SET reporter_id=NULL WHERE reporter_id=$1`,
		} {
			if _, err := tx.Exec(ctx, q, me.UserID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

// exportMe rend à l'utilisateur ses données dans un format lisible par machine.
func (s *Service) exportMe(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), platform.Who(r)
	if err := s.Limit(ctx, "export:"+me.UserID, 5, time.Hour); err != nil {
		return err
	}
	profile, err := s.loadMe(ctx, s.DB, me.UserID)
	if err != nil {
		return err
	}
	out := map[string]any{"exported_at": s.Now(), "profile": profile}
	for key, q := range map[string]string{
		"sessions":      `SELECT device_name, platform, created_at, last_seen_at, revoked_at FROM sessions WHERE user_id=$1 ORDER BY created_at`,
		"progress":      `SELECT xp, level, streak_current, streak_longest, streak_last_day FROM player_progress WHERE user_id=$1`,
		"xp_events":     `SELECT source, amount, created_at FROM xp_events WHERE user_id=$1 ORDER BY id`,
		"achievements":  `SELECT code, unlocked_at FROM user_achievements WHERE user_id=$1 ORDER BY unlocked_at`,
		"quiz_sessions": `SELECT mode, language, status, score, correct_count, answered_count, started_at, completed_at FROM quiz_sessions WHERE user_id=$1 ORDER BY started_at`,
		"duels":         `SELECT d.kind, d.state, p.score, p.correct, p.rating_delta, d.created_at, d.finished_at FROM duel_participants p JOIN duels d ON d.id=p.duel_id WHERE p.user_id=$1 ORDER BY d.created_at`,
		"friends":       `SELECT p.username, f.status, f.created_at FROM friendships f JOIN profiles p ON p.user_id = CASE WHEN f.user_low=$1 THEN f.user_high ELSE f.user_low END WHERE f.user_low=$1 OR f.user_high=$1`,
		"blocked":       `SELECT p.username, b.created_at FROM blocks b JOIN profiles p ON p.user_id=b.blocked_id WHERE b.blocker_id=$1`,
		"reports":       `SELECT target_type, reason, note, status, created_at FROM reports WHERE reporter_id=$1`,
	} {
		var raw json.RawMessage
		if err := s.DB.QueryRow(ctx, `SELECT coalesce(json_agg(t),'[]') FROM (`+q+`) t`, me.UserID).Scan(&raw); err != nil {
			return err
		}
		out[key] = raw
	}
	w.Header().Set("Content-Disposition", `attachment; filename="kizuna-export.json"`)
	return platform.JSON(w, http.StatusOK, out)
}
