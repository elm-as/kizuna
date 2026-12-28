// Package ranking lit les classements et compose l'accueil.
package ranking

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/progression"
	"kizuna/backend/internal/quiz"
	"kizuna/backend/internal/store"
)

type Service struct {
	*platform.Core
	Progress *progression.Service
	Quiz     *quiz.Service
}

func (s *Service) Routes(rt *platform.Router) {
	rt.Handle("GET", "/api/v1/leaderboards", platform.User, s.leaderboard)
	rt.Handle("GET", "/api/v1/home", platform.User, s.home)
}

type Row struct {
	Rank     int     `json:"rank"`
	Username string  `json:"username"`
	Avatar   string  `json:"avatar"`
	Country  *string `json:"country"`
	Level    int     `json:"level"`
	Score    int64   `json:"score"`
	IsMe     bool    `json:"is_me"`
}

type Board struct {
	Board  string `json:"board"`
	Period string `json:"period"`
	Scope  string `json:"scope"`
	Items  []Row  `json:"items"`
	Me     *Row   `json:"me"`
}

func (s *Service) Load(ctx context.Context, userID, board, period, scope string, limit int) (*Board, error) {
	bad := map[string]string{}
	if board != "xp" && board != "quiz" && board != "duel" && !strings.HasPrefix(board, "category:") {
		bad["board"] = "xp, quiz, duel or category:<id>"
	}
	idx, ok := map[string]int{"all": 0, "week": 1, "month": 2}[period]
	if !ok || (board == "duel" && period != "all") {
		bad["period"] = "week, month or all (all only for duel)"
	}
	where, ok := map[string]string{
		"global":  "true",
		"country": "p.country = (SELECT country FROM profiles WHERE user_id=$1)",
		"friends": "(e.user_id=$1 OR EXISTS (SELECT 1 FROM friendships f WHERE f.status='accepted' AND f.user_low=least(e.user_id,$1::uuid) AND f.user_high=greatest(e.user_id,$1::uuid)))",
	}[scope]
	if !ok {
		bad["scope"] = "global, country or friends"
	}
	if len(bad) > 0 {
		return nil, platform.Invalid(bad)
	}
	source := `SELECT user_id, score, updated_at FROM leaderboard_entries WHERE board=$2 AND period=$3`
	if board == "duel" { // $2 et $3 restent référencés pour garder une seule liste d'arguments
		source = `SELECT user_id, rating::bigint AS score, 'epoch'::timestamptz AS updated_at FROM player_ratings WHERE games > 0 AND $2 <> '' AND $3 <> ''`
	}
	// À score égal, le premier arrivé garde sa place.
	sql := `WITH e AS (` + source + `), ranked AS (
			SELECT rank() OVER (ORDER BY e.score DESC) AS rank, row_number() OVER (ORDER BY e.score DESC, e.updated_at, e.user_id) AS n,
			       p.username, p.avatar_key, CASE WHEN p.visibility='private' THEN NULL ELSE p.country END AS country, g.level, e.score, e.user_id=$1 AS me
			FROM e JOIN profiles p ON p.user_id=e.user_id JOIN users u ON u.id=e.user_id AND u.status='active' JOIN player_progress g ON g.user_id=e.user_id
			WHERE ` + where + `)
		SELECT rank, username, avatar_key, country, level, score, me FROM ranked WHERE n <= $4 OR me ORDER BY n`
	rows, err := s.DB.Query(ctx, sql, userID, board, progression.Periods(s.Now())[idx], limit)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (x Row, err error) {
		return x, r.Scan(&x.Rank, &x.Username, &x.Avatar, &x.Country, &x.Level, &x.Score, &x.IsMe)
	})
	if err != nil {
		return nil, err
	}
	out := &Board{Board: board, Period: period, Scope: scope, Items: []Row{}}
	for i := range list {
		if list[i].IsMe {
			out.Me = &list[i]
		}
		if i < limit {
			out.Items = append(out.Items, list[i])
		}
	}
	return out, nil
}

func (s *Service) leaderboard(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	def := func(k, d string) string {
		if v := q.Get(k); v != "" {
			return v
		}
		return d
	}
	b, err := s.Load(r.Context(), platform.Who(r).UserID, def("board", "xp"), def("period", "all"), def("scope", "global"), 50)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, b)
}

type Section struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// home renvoie des blocs typés dans l'ordre choisi par l'administration. Une
// application ignore les types qu'elle ne connaît pas, donc on peut en ajouter sans la mettre à jour.
func (s *Service) home(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), platform.Who(r)
	var order []string
	if err := s.DB.QueryRow(ctx, `SELECT value FROM settings WHERE key='home.sections'`).Scan(&order); err != nil && !store.NoRows(err) {
		return err
	}
	progress, err := s.Progress.Load(ctx, me.UserID)
	if err != nil {
		return err
	}
	modes, err := s.Quiz.LoadModes(ctx, me.UserID, me.Language)
	if err != nil {
		return err
	}
	mode := func(code string) *quiz.Mode {
		for i := range modes {
			if modes[i].Code == code {
				return &modes[i]
			}
		}
		return nil
	}
	sections := []Section{}
	for _, t := range order {
		switch t {
		case "daily", "quick":
			if m := mode(t); m != nil {
				sections = append(sections, Section{t, m})
			}
		case "resume":
			a, err := s.Quiz.Active(ctx, me.UserID)
			if err != nil {
				return err
			}
			if a != nil {
				sections = append(sections, Section{t, a})
			}
		case "duel":
			var rating, games, wins int
			var div platform.Loc
			if err := s.DB.QueryRow(ctx, `SELECT rating, games, wins, (SELECT name FROM divisions d WHERE d.min_rating <= r.rating ORDER BY min_rating DESC LIMIT 1) FROM player_ratings r WHERE user_id=$1`, me.UserID).Scan(&rating, &games, &wins, &div); err != nil {
				return err
			}
			sections = append(sections, Section{t, map[string]any{"rating": rating, "games": games, "wins": wins, "division": div.In(me.Language)}})
		case "ranking":
			b, err := s.Load(ctx, me.UserID, "xp", "week", "global", 3)
			if err != nil {
				return err
			}
			if len(b.Items) > 0 {
				sections = append(sections, Section{t, b})
			}
		case "modes":
			sections = append(sections, Section{t, platform.List[quiz.Mode]{Items: modes}})
		}
	}
	var unread int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id=$1 AND read_at IS NULL`, me.UserID).Scan(&unread); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, map[string]any{"progress": progress, "unread_notifications": unread, "sections": sections})
}
