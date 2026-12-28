// Package social gère amis, blocages et signalements.
package social

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/progression"
	"kizuna/backend/internal/realtime"
	"kizuna/backend/internal/store"
)

type Service struct{ *platform.Core }

func (s *Service) Routes(rt *platform.Router) {
	rt.Handle("GET", "/api/v1/users/search", platform.User, s.search)
	rt.Handle("GET", "/api/v1/friends", platform.User, s.friends)
	rt.Handle("POST", "/api/v1/friends/requests", platform.User, s.request)
	rt.Handle("POST", "/api/v1/friends/{id}/accept", platform.User, s.accept)
	rt.Handle("DELETE", "/api/v1/friends/{id}", platform.User, s.remove)
	rt.Handle("GET", "/api/v1/blocks", platform.User, s.blocks)
	rt.Handle("POST", "/api/v1/blocks", platform.User, s.block)
	rt.Handle("DELETE", "/api/v1/blocks/{id}", platform.User, s.unblock)
	rt.Handle("POST", "/api/v1/reports", platform.User, s.report)
}

type Person struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
	Level    int    `json:"level"`
	Rating   int    `json:"rating"`
	Relation string `json:"relation"`
}

func (s *Service) people(ctx context.Context, sql string, args ...any) ([]Person, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p Person, err error) {
		return p, r.Scan(&p.ID, &p.Username, &p.Avatar, &p.Level, &p.Rating, &p.Relation)
	})
	if out == nil {
		out = []Person{}
	}
	return out, err
}

const relation = `CASE WHEN f.status='accepted' THEN 'friend' WHEN f.requested_by=$1 THEN 'request_sent' WHEN f.status='pending' THEN 'request_received' ELSE 'none' END`

func (s *Service) search(w http.ResponseWriter, r *http.Request) error {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if utf8.RuneCountInString(q) < 2 {
		return platform.Invalid(map[string]string{"q": "at least 2 characters"})
	}
	me := platform.Who(r).UserID
	if err := s.Limit(r.Context(), "search:"+me, 60, time.Minute); err != nil {
		return err
	}
	q = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	out, err := s.people(r.Context(), `SELECT p.user_id::text, p.username, p.avatar_key, g.level, r.rating, `+relation+`
		FROM profiles p JOIN users u ON u.id=p.user_id AND u.status='active' JOIN player_progress g ON g.user_id=p.user_id JOIN player_ratings r ON r.user_id=p.user_id
		LEFT JOIN friendships f ON f.user_low=least(p.user_id,$1::uuid) AND f.user_high=greatest(p.user_id,$1::uuid)
		WHERE lower(p.username) LIKE $2 || '%' AND p.user_id <> $1
		  AND NOT EXISTS (SELECT 1 FROM blocks b WHERE (b.blocker_id=p.user_id AND b.blocked_id=$1) OR (b.blocker_id=$1 AND b.blocked_id=p.user_id))
		ORDER BY length(p.username), p.username LIMIT 20`, me, q)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.List[Person]{Items: out})
}

func (s *Service) friends(w http.ResponseWriter, r *http.Request) error {
	out, err := s.people(r.Context(), `SELECT p.user_id::text, p.username, p.avatar_key, g.level, r.rating, `+relation+`
		FROM friendships f JOIN profiles p ON p.user_id = CASE WHEN f.user_low=$1 THEN f.user_high ELSE f.user_low END
		JOIN player_progress g ON g.user_id=p.user_id JOIN player_ratings r ON r.user_id=p.user_id
		WHERE f.user_low=$1 OR f.user_high=$1 ORDER BY f.status DESC, lower(p.username) LIMIT 500`, platform.Who(r).UserID)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.List[Person]{Items: out})
}

func ordered(a, b string) (string, string) {
	if a < b {
		return a, b
	}
	return b, a
}

// target trouve un utilisateur actif ; un blocage dans un sens ou l'autre le rend introuvable.
func (s *Service) target(ctx context.Context, q store.Querier, me, username string, ignoreBlocks bool) (string, error) {
	var id string
	err := q.QueryRow(ctx, `SELECT p.user_id::text FROM profiles p JOIN users u ON u.id=p.user_id AND u.status <> 'deleted' WHERE lower(p.username)=lower($1)
		AND ($3 OR NOT EXISTS (SELECT 1 FROM blocks b WHERE (b.blocker_id=p.user_id AND b.blocked_id=$2) OR (b.blocker_id=$2 AND b.blocked_id=p.user_id)))`, username, me, ignoreBlocks).Scan(&id)
	if store.NoRows(err) {
		return "", platform.NotFound("user")
	}
	if id == me && err == nil {
		return "", platform.Conflict("self_target", "this is your own account")
	}
	return id, err
}

func (s *Service) request(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Username string `json:"username"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me, now := r.Context(), platform.Who(r).UserID, s.Now()
	if err := s.Limit(ctx, "friend:"+me, 30, time.Hour); err != nil {
		return err
	}
	var id, status string
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		if id, err = s.target(ctx, tx, me, in.Username, false); err != nil {
			return err
		}
		lo, hi := ordered(me, id)
		// Deux demandes croisées valent acceptation.
		if err := tx.QueryRow(ctx, `INSERT INTO friendships (user_low, user_high, requested_by, status, created_at) VALUES ($1,$2,$3,'pending',$4)
			ON CONFLICT (user_low, user_high) DO UPDATE SET
			  status=CASE WHEN friendships.requested_by<>$3 THEN 'accepted' ELSE friendships.status END,
			  responded_at=CASE WHEN friendships.requested_by<>$3 AND friendships.status='pending' THEN $4 ELSE friendships.responded_at END
			RETURNING status`, lo, hi, me, now).Scan(&status); err != nil {
			return err
		}
		kind := "friend_request"
		if status == "accepted" {
			kind = "friend_accepted"
		}
		return progression.Notify(ctx, tx, now, id, kind, kind+":"+me+":"+now.Format("2006-01-02"), map[string]any{"user_id": me})
	})
	if err != nil {
		return err
	}
	realtime.Send(ctx, s.Bus, id, realtime.Message{Type: "friends.changed", Data: map[string]any{}})
	return platform.JSON(w, http.StatusOK, map[string]string{"id": id, "relation": map[string]string{"accepted": "friend", "pending": "request_sent"}[status]})
}

func (s *Service) accept(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx, me, now := r.Context(), platform.Who(r).UserID, s.Now()
	lo, hi := ordered(me, id)
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE friendships SET status='accepted', responded_at=$4 WHERE user_low=$1 AND user_high=$2 AND status='pending' AND requested_by<>$3`, lo, hi, me, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return platform.NotFound("friend request")
		}
		return progression.Notify(ctx, tx, now, id, "friend_accepted", "friend_accepted:"+me+":"+now.Format("2006-01-02"), map[string]any{"user_id": me})
	})
	if err != nil {
		return err
	}
	realtime.Send(ctx, s.Bus, id, realtime.Message{Type: "friends.changed", Data: map[string]any{}})
	return platform.NoContent(w)
}

// remove couvre refus, annulation et suppression : dans les trois cas la relation disparaît.
func (s *Service) remove(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	lo, hi := ordered(platform.Who(r).UserID, id)
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM friendships WHERE user_low=$1 AND user_high=$2`, lo, hi); err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) blocks(w http.ResponseWriter, r *http.Request) error {
	out, err := s.people(r.Context(), `SELECT p.user_id::text, p.username, p.avatar_key, 0, 0, 'blocked' FROM blocks b JOIN profiles p ON p.user_id=b.blocked_id WHERE b.blocker_id=$1 ORDER BY b.created_at DESC LIMIT 500`, platform.Who(r).UserID)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.List[Person]{Items: out})
}

// block coupe toutes les voies de contact : amitié, invitations de duel en attente, recherche, profil et appariement.
func (s *Service) block(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Username string `json:"username"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me, now := r.Context(), platform.Who(r).UserID, s.Now()
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := s.target(ctx, tx, me, in.Username, true)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO blocks (blocker_id, blocked_id, created_at) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, me, id, now); err != nil {
			return err
		}
		lo, hi := ordered(me, id)
		if _, err := tx.Exec(ctx, `DELETE FROM friendships WHERE user_low=$1 AND user_high=$2`, lo, hi); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE duels SET state='CANCELLED', end_reason='declined', next_at=NULL, seq=seq+1, finished_at=$3
			WHERE state='WAITING' AND ((created_by=$1 AND invited_id=$2) OR (created_by=$2 AND invited_id=$1))`, me, id, now)
		return err
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) unblock(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM blocks WHERE blocker_id=$1 AND blocked_id=$2`, platform.Who(r).UserID, id); err != nil {
		return err
	}
	return platform.NoContent(w)
}

var reasons = map[string][]string{
	"user":     {"harassment", "impersonation", "offensive_name", "cheating", "spam", "other"},
	"question": {"wrong_answer", "ambiguous", "typo", "offensive", "other"},
}

func (s *Service) report(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		TargetType string `json:"target_type"`
		Username   string `json:"username"`
		// Une question est désignée par la partie où elle est apparue : le client ne connaît pas son identifiant.
		SessionID string `json:"session_id"`
		Index     int    `json:"index"`
		Reason    string `json:"reason"`
		Note      string `json:"note"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r).UserID
	if !slices.Contains(reasons[in.TargetType], in.Reason) {
		return platform.Invalid(map[string]string{"reason": "unknown reason for this target"})
	}
	if utf8.RuneCountInString(in.Note) > 500 {
		return platform.Invalid(map[string]string{"note": "at most 500 characters"})
	}
	if err := s.Limit(ctx, "report:"+me, 20, time.Hour); err != nil {
		return err
	}
	var target string
	var err error
	if in.TargetType == "user" {
		target, err = s.target(ctx, s.DB, me, in.Username, true)
	} else {
		if !platform.ValidID(in.SessionID) {
			return platform.NotFound("question")
		}
		err = s.DB.QueryRow(ctx, `SELECT q.question_id::text FROM quiz_session_questions q JOIN quiz_sessions s ON s.id=q.session_id WHERE s.id=$1 AND s.user_id=$2 AND q.idx=$3 AND q.opened_at IS NOT NULL`, in.SessionID, me, in.Index).Scan(&target)
		if store.NoRows(err) {
			return platform.NotFound("question")
		}
	}
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO reports (id, reporter_id, target_type, target_id, reason, note, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`,
		platform.NewID(), me, in.TargetType, target, in.Reason, in.Note, s.Now()); err != nil {
		return err
	}
	return platform.NoContent(w)
}
