// Package progression attribue XP, niveaux, séries et succès. C'est le seul endroit qui crédite de l'XP.
package progression

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/store"
)

type Service struct{ *platform.Core }

type Economy struct {
	DailyQuizXPCap   int     `json:"daily_quiz_xp_cap"`
	DuelWinXP        int     `json:"duel_win_xp"`
	DuelDrawXP       int     `json:"duel_draw_xp"`
	DuelLossXP       int     `json:"duel_loss_xp"`
	DuelDailyXPGames int     `json:"duel_daily_xp_games"`
	LevelBase        float64 `json:"level_base"`
	LevelExponent    float64 `json:"level_exponent"`
}

func (e Economy) Valid() bool {
	return e.DailyQuizXPCap >= 0 && e.DuelWinXP >= 0 && e.DuelDrawXP >= 0 && e.DuelLossXP >= 0 && e.DuelDailyXPGames >= 0 &&
		e.LevelBase >= 1 && e.LevelExponent >= 1 && e.LevelExponent <= 4
}

// Threshold est l'XP cumulée nécessaire pour atteindre le niveau n.
func (e Economy) Threshold(n int) int64 {
	if n <= 1 {
		return 0
	}
	return int64(math.Round(e.LevelBase * math.Pow(float64(n-1), e.LevelExponent)))
}

func (e Economy) Level(xp int64) int {
	n := 1
	for e.Threshold(n+1) <= xp && n < 1000 {
		n++
	}
	return n
}

func LoadEconomy(ctx context.Context, q store.Querier) (Economy, error) {
	var e Economy
	return e, q.QueryRow(ctx, `SELECT value FROM settings WHERE key='economy'`).Scan(&e)
}

type Unlocked struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Rarity string `json:"rarity"`
	XP     int    `json:"xp"`
}

type LevelView struct {
	Level  int   `json:"level"`
	XP     int64 `json:"xp"`
	Into   int64 `json:"xp_into_level"`
	Needed int64 `json:"xp_for_next"`
}

func (e Economy) View(xp int64) LevelView {
	n := e.Level(xp)
	return LevelView{Level: n, XP: xp, Into: xp - e.Threshold(n), Needed: e.Threshold(n+1) - e.Threshold(n)}
}

type Outcome struct {
	XPGained      int        `json:"xp_gained"`
	LevelBefore   int        `json:"level_before"`
	Level         LevelView  `json:"level"`
	Streak        int        `json:"streak"`
	StreakUpdated bool       `json:"streak_extended"`
	Achievements  []Unlocked `json:"achievements"`
}

// Grant décrit ce qu'une activité terminée rapporte. (Source, SourceID) la rend idempotente.
type Grant struct {
	Source, SourceID string
	XP               int
	Add              map[string]int64 // compteurs incrémentés
	Max              map[string]int64 // compteurs « meilleur atteint »
	Boards           map[string]int64 // points par classement
}

func Periods(now time.Time) []string {
	now = now.UTC()
	y, w := now.ISOWeek()
	return []string{"all", fmt.Sprintf("%d-W%02d", y, w), now.Format("2006-01")}
}

// Apply doit être appelé dans la transaction qui clôt l'activité. Pour plusieurs
// joueurs, appeler dans l'ordre croissant des identifiants (évite les interblocages).
func (s *Service) Apply(ctx context.Context, tx store.Querier, userID string, g Grant) (Outcome, error) {
	now := s.Now()
	out := Outcome{Achievements: []Unlocked{}}
	eco, err := LoadEconomy(ctx, tx)
	if err != nil {
		return out, err
	}
	var xp int64
	var last *time.Time
	var tz, lang string
	var streak, longest int
	if err := tx.QueryRow(ctx, `SELECT g.xp, g.level, g.streak_current, g.streak_longest, g.streak_last_day, p.timezone, p.language
		FROM player_progress g JOIN profiles p ON p.user_id=g.user_id WHERE g.user_id=$1 FOR UPDATE OF g`, userID).
		Scan(&xp, &out.LevelBefore, &streak, &longest, &last, &tz, &lang); err != nil {
		return out, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO xp_events (user_id, source, source_id, amount, created_at) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
		userID, g.Source, g.SourceID, g.XP, now)
	if err != nil {
		return out, err
	}
	if tag.RowsAffected() == 0 { // déjà crédité
		out.Level, out.Streak = eco.View(xp), streak
		return out, nil
	}
	out.XPGained = g.XP

	today := LocalDay(now, tz)
	if last == nil || today.After(*last) {
		if last != nil && today.Sub(*last) == 24*time.Hour {
			streak++
		} else {
			streak = 1
		}
		longest, out.StreakUpdated = max(longest, streak), true
		last = &today
	}
	out.Streak = streak
	if g.Max == nil {
		g.Max = map[string]int64{}
	}
	g.Max["best_streak_days"] = int64(longest)

	metrics := []string{}
	for m, v := range g.Add {
		if v == 0 {
			continue
		}
		metrics = append(metrics, m)
		if _, err := tx.Exec(ctx, `INSERT INTO user_counters (user_id, metric, value) VALUES ($1,$2,$3)
			ON CONFLICT (user_id, metric) DO UPDATE SET value=user_counters.value+excluded.value`, userID, m, v); err != nil {
			return out, err
		}
	}
	for m, v := range g.Max {
		metrics = append(metrics, m)
		if _, err := tx.Exec(ctx, `INSERT INTO user_counters (user_id, metric, value) VALUES ($1,$2,$3)
			ON CONFLICT (user_id, metric) DO UPDATE SET value=greatest(user_counters.value, excluded.value)`, userID, m, v); err != nil {
			return out, err
		}
	}
	rows, err := tx.Query(ctx, `INSERT INTO user_achievements (user_id, code, unlocked_at)
		SELECT $1, a.code, $3 FROM achievements a JOIN user_counters c ON c.user_id=$1 AND c.metric=a.metric AND c.value >= a.threshold
		WHERE a.active AND a.metric = ANY($2) ON CONFLICT DO NOTHING RETURNING code`, userID, metrics, now)
	if err != nil {
		return out, err
	}
	var codes []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return out, err
		}
		codes = append(codes, c)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	slices.Sort(codes)
	for _, code := range codes {
		var u Unlocked
		var name platform.Loc
		if err := tx.QueryRow(ctx, `SELECT code, name, icon, rarity, xp_reward FROM achievements WHERE code=$1`, code).Scan(&u.Code, &name, &u.Icon, &u.Rarity, &u.XP); err != nil {
			return out, err
		}
		u.Name = name.In(lang)
		if _, err := tx.Exec(ctx, `INSERT INTO xp_events (user_id, source, source_id, amount, created_at) VALUES ($1,'achievement',$2,$3,$4) ON CONFLICT DO NOTHING`, userID, code, u.XP, now); err != nil {
			return out, err
		}
		out.XPGained += u.XP
		out.Achievements = append(out.Achievements, u)
		if err := Notify(ctx, tx, now, userID, "achievement", "achievement:"+code, map[string]any{"code": code}); err != nil {
			return out, err
		}
	}

	xp += int64(out.XPGained)
	out.Level = eco.View(xp)
	if _, err := tx.Exec(ctx, `UPDATE player_progress SET xp=$2, level=$3, streak_current=$4, streak_longest=$5, streak_last_day=$6 WHERE user_id=$1`,
		userID, xp, out.Level.Level, streak, longest, last); err != nil {
		return out, err
	}
	if g.Boards == nil {
		g.Boards = map[string]int64{}
	}
	g.Boards["xp"] = int64(out.XPGained)
	for board, pts := range g.Boards {
		if pts <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO leaderboard_entries (board, period, user_id, score, updated_at) SELECT $1, unnest($2::text[]), $3, $4, $5
			ON CONFLICT (board, period, user_id) DO UPDATE SET score=leaderboard_entries.score+excluded.score, updated_at=excluded.updated_at`,
			board, Periods(now), userID, pts, now); err != nil {
			return out, err
		}
	}
	return out, nil
}

// LocalDay est la date du joueur, exprimée à minuit UTC pour se comparer simplement.
func LocalDay(now time.Time, tz string) time.Time {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	l := now.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

// Notify enregistre une notification une seule fois par clé.
func Notify(ctx context.Context, q store.Querier, now time.Time, userID, kind, dedupe string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO notifications (id, user_id, type, data, dedupe_key, created_at) VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
		platform.NewID(), userID, kind, raw, dedupe, now)
	return err
}

func (s *Service) Routes(rt *platform.Router) {
	rt.Handle("GET", "/api/v1/progress", platform.User, s.progress)
	rt.Handle("GET", "/api/v1/achievements", platform.User, s.achievements)
	rt.Handle("GET", "/api/v1/notifications", platform.User, s.notifications)
	rt.Handle("POST", "/api/v1/notifications/read", platform.User, s.markRead)
}

type StreakView struct {
	Current     int  `json:"current"`
	Longest     int  `json:"longest"`
	PlayedToday bool `json:"played_today"`
}

type Progress struct {
	LevelView
	Streak   StreakView       `json:"streak"`
	Counters map[string]int64 `json:"counters"`
}

func (s *Service) Load(ctx context.Context, userID string) (Progress, error) {
	var p Progress
	eco, err := LoadEconomy(ctx, s.DB)
	if err != nil {
		return p, err
	}
	var xp int64
	var last *time.Time
	var tz string
	if err := s.DB.QueryRow(ctx, `SELECT g.xp, g.streak_current, g.streak_longest, g.streak_last_day, p.timezone,
		(SELECT coalesce(json_object_agg(metric, value),'{}') FROM user_counters c WHERE c.user_id=g.user_id)
		FROM player_progress g JOIN profiles p ON p.user_id=g.user_id WHERE g.user_id=$1`, userID).
		Scan(&xp, &p.Streak.Current, &p.Streak.Longest, &last, &tz, &p.Counters); err != nil {
		return p, err
	}
	p.LevelView = eco.View(xp)
	today := LocalDay(s.Now(), tz)
	p.Streak.PlayedToday = last != nil && !today.After(*last)
	if last == nil || today.Sub(*last) > 24*time.Hour { // série rompue : la base ne l'apprendra qu'à la prochaine partie
		p.Streak.Current = 0
	}
	return p, nil
}

func (s *Service) progress(w http.ResponseWriter, r *http.Request) error {
	p, err := s.Load(r.Context(), platform.Who(r).UserID)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, p)
}

func (s *Service) achievements(w http.ResponseWriter, r *http.Request) error {
	type item struct {
		Code        string     `json:"code"`
		Name        string     `json:"name"`
		Description string     `json:"description"`
		Icon        string     `json:"icon"`
		Rarity      string     `json:"rarity"`
		XP          int        `json:"xp"`
		Progress    int64      `json:"progress"`
		Threshold   int64      `json:"threshold"`
		UnlockedAt  *time.Time `json:"unlocked_at"`
	}
	me := platform.Who(r)
	rows, err := s.DB.Query(r.Context(), `SELECT a.code, a.name, a.description, a.icon, a.rarity, a.xp_reward, least(coalesce(c.value,0),a.threshold), a.threshold, ua.unlocked_at
		FROM achievements a LEFT JOIN user_counters c ON c.user_id=$1 AND c.metric=a.metric LEFT JOIN user_achievements ua ON ua.user_id=$1 AND ua.code=a.code
		WHERE a.active ORDER BY a.position`, me.UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []item{}
	for rows.Next() {
		var i item
		var n, d platform.Loc
		if err := rows.Scan(&i.Code, &n, &d, &i.Icon, &i.Rarity, &i.XP, &i.Progress, &i.Threshold, &i.UnlockedAt); err != nil {
			return err
		}
		i.Name, i.Description = n.In(me.Language), d.In(me.Language)
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.List[item]{Items: items})
}

func (s *Service) notifications(w http.ResponseWriter, r *http.Request) error {
	type item struct {
		ID        string          `json:"id"`
		Type      string          `json:"type"`
		Data      json.RawMessage `json:"data"`
		CreatedAt time.Time       `json:"created_at"`
		ReadAt    *time.Time      `json:"read_at"`
	}
	pg := platform.ReadPage(r)
	if pg.Cursor != "" && !platform.ValidID(pg.Cursor) {
		pg.Cursor = ""
	}
	// Les identifiants UUIDv7 sont chronologiques : ils servent directement de curseur.
	rows, err := s.DB.Query(r.Context(), `SELECT id, type, data, created_at, read_at FROM notifications WHERE user_id=$1 AND ($2='' OR id < nullif($2,'')::uuid) ORDER BY id DESC LIMIT $3`,
		platform.Who(r).UserID, pg.Cursor, pg.Limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	var items []item
	for rows.Next() {
		var i item
		if err := rows.Scan(&i.ID, &i.Type, &i.Data, &i.CreatedAt, &i.ReadAt); err != nil {
			return err
		}
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.ListOf(items, pg.Limit, func(i item) string { return i.ID }))
}

func (s *Service) markRead(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.DB.Exec(r.Context(), `UPDATE notifications SET read_at=$2 WHERE user_id=$1 AND read_at IS NULL`, platform.Who(r).UserID, s.Now()); err != nil {
		return err
	}
	return platform.NoContent(w)
}
