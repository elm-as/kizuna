package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/catalog"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/progression"
	"kizuna/backend/internal/store"
)

// Une réponse envoyée à temps peut arriver un peu tard : on tolère le trajet.
const submitGrace = 1500 * time.Millisecond

// Une partie sans activité depuis ce délai est fermée sans gain.
const staleAfter = 24 * time.Hour

type Service struct {
	*platform.Core
	Progress *progression.Service
}

type Config struct {
	Questions     int      `json:"questions"` // 0 = sans fin
	QuestionMS    int      `json:"question_ms"`
	TotalMS       int      `json:"total_ms,omitempty"`
	Lives         int      `json:"lives,omitempty"`
	XPFactor      float64  `json:"xp_factor"`
	Progressive   bool     `json:"progressive,omitempty"`
	Challenge     string   `json:"challenge,omitempty"`
	MinDifficulty int      `json:"min_difficulty,omitempty"`
	Interactions  []string `json:"interactions,omitempty"`
}

func (s *Service) Routes(rt *platform.Router) {
	rt.Handle("GET", "/api/v1/quizzes/modes", platform.User, s.modes)
	rt.Handle("GET", "/api/v1/quizzes/categories", platform.User, s.categories)
	rt.Handle("POST", "/api/v1/sessions", platform.User, s.start)
	rt.Handle("GET", "/api/v1/sessions", platform.User, s.history)
	rt.Handle("GET", "/api/v1/sessions/{id}", platform.User, s.get)
	rt.Handle("POST", "/api/v1/sessions/{id}/next", platform.User, s.next)
	rt.Handle("POST", "/api/v1/sessions/{id}/answers", platform.User, s.answer)
	rt.Handle("POST", "/api/v1/sessions/{id}/hints", platform.User, s.hint)
	rt.Handle("POST", "/api/v1/sessions/{id}/abandon", platform.User, s.abandon)
	rt.Handle("GET", "/api/v1/sessions/{id}/review", platform.User, s.review)
}

type Mode struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Questions   int    `json:"questions"`
	Lives       int    `json:"lives"`
	TotalMS     int    `json:"total_ms"`
	Challenge   string `json:"challenge"`
	// Played indique qu'un défi à tentative unique a déjà été terminé.
	Played bool `json:"played"`
}

func (s *Service) LoadModes(ctx context.Context, userID, lang string) ([]Mode, error) {
	rows, err := s.DB.Query(ctx, `SELECT m.code, m.name, m.description, m.config,
		EXISTS (SELECT 1 FROM quiz_sessions s WHERE s.user_id=$1 AND s.mode=m.code AND s.challenge_key IN ($2,$3) AND s.status <> 'active')
		FROM quiz_modes m WHERE m.active ORDER BY m.position`, userID, challengeKey("daily", s.Now()), challengeKey("weekly", s.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Mode{}
	for rows.Next() {
		var m Mode
		var n, d platform.Loc
		var c Config
		if err := rows.Scan(&m.Code, &n, &d, &c, &m.Played); err != nil {
			return nil, err
		}
		m.Name, m.Description, m.Questions, m.Lives, m.TotalMS, m.Challenge = n.In(lang), d.In(lang), c.Questions, c.Lives, c.TotalMS, c.Challenge
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) modes(w http.ResponseWriter, r *http.Request) error {
	me := platform.Who(r)
	m, err := s.LoadModes(r.Context(), me.UserID, me.Language)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.List[Mode]{Items: m})
}

type Category struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	Questions int    `json:"questions"`
}

func (s *Service) categories(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT c.id, c.name, c.icon, (SELECT count(*) FROM questions q WHERE q.category_id=c.id AND q.status='published')
		FROM categories c WHERE c.active ORDER BY c.position`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		var n platform.Loc
		if err := rows.Scan(&c.ID, &n, &c.Icon, &c.Questions); err != nil {
			return err
		}
		c.Name = n.In(platform.Who(r).Language)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.List[Category]{Items: out})
}

// Les défis suivent l'heure UTC : tout le monde reçoit les mêmes questions au même moment.
func challengeKey(kind string, now time.Time) string {
	now = now.UTC()
	if kind == "daily" {
		return "daily:" + now.Format("2006-01-02")
	}
	return "weekly:" + progression.Periods(now)[1]
}

type session struct {
	ID, UserID, Mode, Language, Status string
	Category                           *string
	Difficulty                         *int
	Config                             Config
	ChallengeKey                       *string
	Lives                              *int
	Score, Correct, Answered           int
	Combo, BestCombo                   int
	Result                             json.RawMessage
	StartedAt                          time.Time
	EndsAt, CompletedAt                *time.Time
}

type slot struct {
	Idx                  int
	QuestionID           string
	Presentation         catalog.Presentation
	Hints                int
	OpenedAt, DeadlineAt *time.Time
	AnsweredAt           *time.Time
	Answer               *catalog.Answer
	Correct              *bool
	Points               int
}

const sessionColumns = `id, user_id, mode, language, category_id, difficulty, status, config, challenge_key, lives_left, score, correct_count, answered_count, combo, best_combo, result, started_at, ends_at, completed_at`

func loadSession(ctx context.Context, q store.Querier, id, userID string, lock bool) (*session, error) {
	sql := `SELECT ` + sessionColumns + ` FROM quiz_sessions WHERE id=$1 AND user_id=$2`
	if lock {
		sql += ` FOR UPDATE`
	}
	var x session
	err := q.QueryRow(ctx, sql, id, userID).Scan(&x.ID, &x.UserID, &x.Mode, &x.Language, &x.Category, &x.Difficulty, &x.Status, &x.Config, &x.ChallengeKey,
		&x.Lives, &x.Score, &x.Correct, &x.Answered, &x.Combo, &x.BestCombo, &x.Result, &x.StartedAt, &x.EndsAt, &x.CompletedAt)
	if store.NoRows(err) {
		return nil, platform.NotFound("session") // la partie d'un autre joueur n'existe pas pour nous
	}
	return &x, err
}

func (x *session) save(ctx context.Context, q store.Querier, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE quiz_sessions SET status=$2, lives_left=$3, score=$4, correct_count=$5, answered_count=$6, combo=$7, best_combo=$8, result=$9, completed_at=$10, last_active_at=$11 WHERE id=$1`,
		x.ID, x.Status, x.Lives, x.Score, x.Correct, x.Answered, x.Combo, x.BestCombo, x.Result, x.CompletedAt, now)
	return err
}

const slotColumns = `idx, question_id, presentation, hints_used, opened_at, deadline_at, answered_at, answer, correct, points`

func scanSlot(row pgx.Row) (*slot, error) {
	var x slot
	err := row.Scan(&x.Idx, &x.QuestionID, &x.Presentation, &x.Hints, &x.OpenedAt, &x.DeadlineAt, &x.AnsweredAt, &x.Answer, &x.Correct, &x.Points)
	if store.NoRows(err) {
		return nil, nil
	}
	return &x, err
}

// openSlot renvoie la question affichée et pas encore répondue, s'il y en a une.
func openSlot(ctx context.Context, q store.Querier, id string) (*slot, error) {
	return scanSlot(q.QueryRow(ctx, `SELECT `+slotColumns+` FROM quiz_session_questions WHERE session_id=$1 AND opened_at IS NOT NULL AND answered_at IS NULL`, id))
}

type QuestionView struct {
	catalog.View
	Index       int `json:"index"`
	TimeLimitMS int `json:"time_limit_ms"`
	// RemainingMS est calculé par le serveur : le client n'utilise jamais son horloge murale.
	RemainingMS int `json:"remaining_ms"`
	MaxPoints   int `json:"max_points"`
}

type SessionView struct {
	ID          string          `json:"id"`
	Mode        string          `json:"mode"`
	Category    *string         `json:"category"`
	Difficulty  *int            `json:"difficulty"`
	Status      string          `json:"status"`
	Total       int             `json:"total_questions"`
	Answered    int             `json:"answered"`
	Correct     int             `json:"correct"`
	Score       int             `json:"score"`
	Combo       int             `json:"combo"`
	Lives       *int            `json:"lives"`
	RemainingMS *int            `json:"remaining_ms"`
	StartedAt   time.Time       `json:"started_at"`
	Question    *QuestionView   `json:"question"`
	Result      json.RawMessage `json:"result,omitempty"`
}

func (s *Service) view(ctx context.Context, q store.Querier, x *session, sl *slot) (SessionView, error) {
	v := SessionView{ID: x.ID, Mode: x.Mode, Category: x.Category, Difficulty: x.Difficulty, Status: x.Status, Total: x.Config.Questions,
		Answered: x.Answered, Correct: x.Correct, Score: x.Score, Combo: x.Combo, Lives: x.Lives, StartedAt: x.StartedAt, Result: x.Result}
	now := s.Now()
	if x.EndsAt != nil && x.Status == "active" {
		ms := int(max(0, x.EndsAt.Sub(now)).Milliseconds())
		v.RemainingMS = &ms
	}
	if sl != nil && x.Status == "active" {
		qu, err := catalog.Load(ctx, q, sl.QuestionID)
		if err != nil {
			return v, err
		}
		limit := sl.DeadlineAt.Sub(*sl.OpenedAt)
		v.Question = &QuestionView{View: qu.View(sl.Presentation, x.Language, sl.Hints+qu.FreeHints()), Index: sl.Idx,
			TimeLimitMS: int(limit.Milliseconds()), RemainingMS: int(max(0, sl.DeadlineAt.Sub(now)).Milliseconds()),
			MaxPoints: Points(qu.Difficulty, 0, limit, x.Combo, sl.Hints)}
	}
	return v, nil
}

func (s *Service) start(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Mode       string  `json:"mode"`
		Category   *string `json:"category"`
		Difficulty *int    `json:"difficulty"`
		Language   string  `json:"language"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me, now := r.Context(), platform.Who(r), s.Now()
	if err := s.Limit(ctx, "session:"+me.UserID, 30, time.Minute); err != nil {
		return err
	}
	if in.Language == "" {
		in.Language = me.Language
	}
	if !platform.ValidLanguage(in.Language) {
		return platform.Invalid(map[string]string{"language": "unsupported language"})
	}
	if in.Difficulty != nil && (*in.Difficulty < 1 || *in.Difficulty > 5) {
		return platform.Invalid(map[string]string{"difficulty": "1 to 5"})
	}
	var cfg Config
	err := s.DB.QueryRow(ctx, `SELECT config FROM quiz_modes WHERE code=$1 AND active`, in.Mode).Scan(&cfg)
	if store.NoRows(err) {
		return platform.Invalid(map[string]string{"mode": "unknown mode"})
	}
	if err != nil {
		return err
	}
	if in.Category != nil {
		var ok bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE id=$1 AND active)`, *in.Category).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return platform.Invalid(map[string]string{"category": "unknown category"})
		}
	}
	if cfg.Challenge != "" {
		in.Category, in.Difficulty = nil, nil // un défi est identique pour tous
	}

	x := &session{ID: platform.NewID(), UserID: me.UserID, Mode: in.Mode, Language: in.Language, Status: "active", Category: in.Category, Difficulty: in.Difficulty, Config: cfg, StartedAt: now}
	if cfg.Lives > 0 {
		x.Lives = &cfg.Lives
	}
	if cfg.TotalMS > 0 {
		t := now.Add(time.Duration(cfg.TotalMS) * time.Millisecond)
		x.EndsAt = &t
	}
	status := http.StatusCreated
	var out SessionView
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var ids []string
		if cfg.Challenge != "" {
			key := challengeKey(cfg.Challenge, now)
			x.ChallengeKey = &key
			var existing string
			err := tx.QueryRow(ctx, `SELECT id::text FROM quiz_sessions WHERE user_id=$1 AND challenge_key=$2`, me.UserID, key).Scan(&existing)
			if err == nil { // reprise du défi commencé
				cur, err := loadSession(ctx, tx, existing, me.UserID, true)
				if err != nil {
					return err
				}
				if cur.Status != "active" {
					return platform.Conflict("challenge_already_played", "this challenge allows a single attempt")
				}
				sl, err := openSlot(ctx, tx, existing)
				if err != nil {
					return err
				}
				status = http.StatusOK
				out, err = s.view(ctx, tx, cur, sl)
				return err
			}
			if !store.NoRows(err) {
				return err
			}
			if ids, err = s.challenge(ctx, tx, key, cfg); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE quiz_sessions SET status='abandoned', completed_at=$2 WHERE user_id=$1 AND status='active' AND challenge_key IS NULL`, me.UserID, now); err != nil {
				return err
			}
			if cfg.Questions > 0 {
				p := x.pick(cfg.Questions)
				var err error
				if ids, err = catalog.Select(ctx, tx, p); err != nil {
					return err
				}
				if cfg.Progressive {
					if ids, err = byDifficulty(ctx, tx, ids); err != nil {
						return err
					}
				}
			}
		}
		if cfg.Questions > 0 {
			if len(ids) == 0 {
				return platform.Conflict("not_enough_questions", "no question matches these filters yet")
			}
			x.Config.Questions = len(ids)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO quiz_sessions (id, user_id, mode, language, category_id, difficulty, config, challenge_key, lives_left, started_at, ends_at, last_active_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$10)`,
			x.ID, x.UserID, x.Mode, x.Language, x.Category, x.Difficulty, x.Config, x.ChallengeKey, x.Lives, now, x.EndsAt); err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO quiz_session_questions (session_id, idx, question_id) SELECT $1, n-1, q FROM unnest($2::uuid[]) WITH ORDINALITY AS t(q,n)`, x.ID, ids); err != nil {
				return err
			}
		}
		// La première question s'ouvre avec la partie : un aller-retour de moins.
		sl, err := s.open(ctx, tx, x)
		if err != nil {
			return err
		}
		if sl == nil {
			return platform.Conflict("not_enough_questions", "no question matches these filters yet")
		}
		out, err = s.view(ctx, tx, x, sl)
		return err
	})
	if store.Violates(err, "quiz_sessions_challenge_once") {
		return platform.Conflict("challenge_already_started", "this challenge was just started elsewhere, try again")
	}
	if err != nil {
		return err
	}
	return platform.JSON(w, status, out)
}

func (x *session) pick(n int) catalog.Pick {
	p := catalog.Pick{N: n, Category: x.Category, Min: x.Config.MinDifficulty, Interactions: x.Config.Interactions, UserIDs: []string{x.UserID}}
	if x.Difficulty != nil {
		p.Min, p.Max = max(p.Min, *x.Difficulty), *x.Difficulty
	}
	return p
}

func byDifficulty(ctx context.Context, q store.Querier, ids []string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT id::text FROM questions WHERE id = ANY($1::uuid[]) ORDER BY difficulty, random()`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// challenge fixe les questions d'un défi au premier appel ; les suivants les relisent.
func (s *Service) challenge(ctx context.Context, tx pgx.Tx, key string, cfg Config) ([]string, error) {
	const read = `SELECT question_ids::text[] FROM challenges WHERE key=$1`
	var ids []string
	err := tx.QueryRow(ctx, read, key).Scan(&ids)
	if err == nil || !store.NoRows(err) {
		return ids, err
	}
	if ids, err = catalog.Select(ctx, tx, catalog.Pick{N: cfg.Questions, Min: cfg.MinDifficulty, Interactions: cfg.Interactions}); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if ids, err = byDifficulty(ctx, tx, ids); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO challenges (key, question_ids, created_at) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, key, ids, s.Now()); err != nil {
		return nil, err
	}
	return ids, tx.QueryRow(ctx, read, key).Scan(&ids)
}

// open démarre le chronomètre de la question suivante. nil signifie que la partie n'a plus de question.
func (s *Service) open(ctx context.Context, tx pgx.Tx, x *session) (*slot, error) {
	now := s.Now()
	if (x.Lives != nil && *x.Lives <= 0) || (x.EndsAt != nil && !now.Before(*x.EndsAt)) {
		return nil, nil
	}
	sl, err := scanSlot(tx.QueryRow(ctx, `SELECT `+slotColumns+` FROM quiz_session_questions WHERE session_id=$1 AND opened_at IS NULL ORDER BY idx LIMIT 1`, x.ID))
	if err != nil {
		return nil, err
	}
	if sl == nil {
		if x.Config.Questions > 0 {
			return nil, nil
		}
		p := x.pick(1)
		p.ExcludeSession = x.ID
		if x.Config.Progressive {
			p.Target = min(5, 1+x.Answered/4)
		}
		ids, err := catalog.Select(ctx, tx, p)
		if err != nil || len(ids) == 0 {
			return nil, err
		}
		sl = &slot{QuestionID: ids[0]}
		if err := tx.QueryRow(ctx, `INSERT INTO quiz_session_questions (session_id, idx, question_id) SELECT $1, coalesce(max(idx)+1,0), $2 FROM quiz_session_questions WHERE session_id=$1 RETURNING idx`, x.ID, ids[0]).Scan(&sl.Idx); err != nil {
			return nil, err
		}
	}
	q, err := catalog.Load(ctx, tx, sl.QuestionID)
	if err != nil {
		return nil, err
	}
	deadline := now.Add(time.Duration(x.Config.QuestionMS) * time.Millisecond)
	if x.EndsAt != nil && deadline.After(*x.EndsAt) {
		deadline = *x.EndsAt
	}
	sl.Presentation, sl.OpenedAt, sl.DeadlineAt = q.Present(), &now, &deadline
	if _, err := tx.Exec(ctx, `UPDATE quiz_session_questions SET presentation=$3, opened_at=$4, deadline_at=$5 WHERE session_id=$1 AND idx=$2`, x.ID, sl.Idx, sl.Presentation, now, deadline); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `UPDATE quiz_sessions SET last_active_at=$2 WHERE id=$1`, x.ID, now)
	return sl, err
}

// settle corrige une question. a == nil vaut « pas de réponse ».
func (s *Service) settle(ctx context.Context, tx pgx.Tx, x *session, sl *slot, q *catalog.Question, a *catalog.Answer) error {
	now := s.Now()
	limit, elapsed := sl.DeadlineAt.Sub(*sl.OpenedAt), now.Sub(*sl.OpenedAt)
	correct := false
	if a != nil && now.Sub(*sl.DeadlineAt) <= submitGrace {
		var err error
		if correct, err = q.Grade(sl.Presentation, x.Language, *a); err != nil {
			return err
		}
	}
	elapsed = min(elapsed, limit)
	sl.Correct, sl.AnsweredAt, sl.Answer, sl.Points = &correct, &now, a, 0
	x.Answered++
	if correct {
		sl.Points = Points(q.Difficulty, elapsed, limit, x.Combo, sl.Hints)
		x.Correct++
		x.Combo++
		x.BestCombo = max(x.BestCombo, x.Combo)
		x.Score += sl.Points
	} else {
		x.Combo = 0
		if x.Lives != nil {
			left := *x.Lives - 1
			x.Lives = &left
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE quiz_session_questions SET answered_at=$3, answer=$4, correct=$5, points=$6, elapsed_ms=$7 WHERE session_id=$1 AND idx=$2`,
		x.ID, sl.Idx, now, a, correct, sl.Points, elapsed.Milliseconds()); err != nil {
		return err
	}
	return catalog.RecordResult(ctx, tx, sl.QuestionID, correct)
}

func (x *session) over(now time.Time) bool {
	return (x.Config.Questions > 0 && x.Answered >= x.Config.Questions) || (x.Lives != nil && *x.Lives <= 0) || (x.EndsAt != nil && !now.Before(*x.EndsAt))
}

type Result struct {
	Score       int                 `json:"score"`
	Correct     int                 `json:"correct"`
	Answered    int                 `json:"answered"`
	Accuracy    float64             `json:"accuracy"`
	BestCombo   int                 `json:"best_combo"`
	Perfect     bool                `json:"perfect"`
	XPCapped    bool                `json:"xp_capped"`
	Progression progression.Outcome `json:"progression"`
}

func (s *Service) finish(ctx context.Context, tx pgx.Tx, x *session) error {
	now := s.Now()
	res := Result{Score: x.Score, Correct: x.Correct, Answered: x.Answered, BestCombo: x.BestCombo}
	if x.Answered > 0 {
		res.Accuracy = math.Round(float64(x.Correct)/float64(x.Answered)*1000) / 1000
	}
	res.Perfect = x.Config.Questions >= 5 && x.Correct == x.Config.Questions
	xp := 0.0
	if x.Correct > 0 {
		xp = 10
	}
	boards := map[string]int64{"quiz": int64(x.Score)}
	rows, err := tx.Query(ctx, `SELECT q.difficulty, q.category_id, sq.points FROM quiz_session_questions sq JOIN questions q ON q.id=sq.question_id WHERE sq.session_id=$1 AND sq.correct`, x.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d, pts int
		var cat string
		if err := rows.Scan(&d, &cat, &pts); err != nil {
			return err
		}
		xp += float64(Base(d)) / 10
		boards["category:"+cat] += int64(pts)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if res.Perfect {
		xp *= 1.5
	}
	gain := int(xp * x.Config.XPFactor)
	// Plafond quotidien : jouer en boucle ne doit pas l'emporter sur jouer bien.
	eco, err := progression.LoadEconomy(ctx, tx)
	if err != nil {
		return err
	}
	var today int
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(amount),0) FROM xp_events WHERE user_id=$1 AND source='quiz' AND created_at >= $2`, x.UserID, now.UTC().Truncate(24*time.Hour)).Scan(&today); err != nil {
		return err
	}
	if room := max(0, eco.DailyQuizXPCap-today); gain > room {
		gain, res.XPCapped = room, true
	}
	add := map[string]int64{"quizzes_completed": 1, "correct_answers": int64(x.Correct)}
	if res.Perfect {
		add["perfect_quizzes"] = 1
	}
	if x.Mode == "expert" && res.Accuracy >= 0.7 {
		add["expert_cleared"] = 1
	}
	if res.Progression, err = s.Progress.Apply(ctx, tx, x.UserID, progression.Grant{Source: "quiz", SourceID: x.ID, XP: gain, Add: add, Boards: boards}); err != nil {
		return err
	}
	x.Status, x.CompletedAt = "completed", &now
	x.Result, err = json.Marshal(res)
	if err != nil {
		return err
	}
	return s.flagSuspicious(ctx, tx, x)
}

// flagSuspicious note les rythmes de réponse inhumains pour examen, sans sanction.
func (s *Service) flagSuspicious(ctx context.Context, tx pgx.Tx, x *session) error {
	if x.Correct < 5 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO security_signals (user_id, kind, data, created_at)
		SELECT $2, 'fast_answers', jsonb_build_object('session', $1::text, 'median_ms', m, 'correct', $4::int), $3
		FROM (SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY elapsed_ms) AS m FROM quiz_session_questions WHERE session_id=$1::uuid AND correct) t WHERE m < 700`,
		x.ID, x.UserID, s.Now(), x.Correct)
	return err
}

func (s *Service) withSession(r *http.Request, fn func(ctx context.Context, tx pgx.Tx, x *session) error) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	return store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		x, err := loadSession(ctx, tx, id, platform.Who(r).UserID, true)
		if err != nil {
			return err
		}
		return fn(ctx, tx, x)
	})
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	x, err := loadSession(r.Context(), s.DB, id, platform.Who(r).UserID, false)
	if err != nil {
		return err
	}
	sl, err := openSlot(r.Context(), s.DB, id)
	if err != nil {
		return err
	}
	v, err := s.view(r.Context(), s.DB, x, sl)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, v)
}

// next est idempotent : tant que la question ouverte n'est pas répondue ni expirée, il la renvoie avec le même chronomètre.
func (s *Service) next(w http.ResponseWriter, r *http.Request) error {
	var out SessionView
	err := s.withSession(r, func(ctx context.Context, tx pgx.Tx, x *session) error {
		now := s.Now()
		if x.Status != "active" {
			var err error
			out, err = s.view(ctx, tx, x, nil)
			return err
		}
		sl, err := openSlot(ctx, tx, x.ID)
		if err != nil {
			return err
		}
		if sl != nil && now.After(*sl.DeadlineAt) { // jamais répondue : comptée fausse
			q, err := catalog.Load(ctx, tx, sl.QuestionID)
			if err != nil {
				return err
			}
			if err := s.settle(ctx, tx, x, sl, q, nil); err != nil {
				return err
			}
			sl = nil
		}
		if sl == nil {
			if !x.over(now) {
				if sl, err = s.open(ctx, tx, x); err != nil {
					return err
				}
			}
			if sl == nil {
				if err := s.finish(ctx, tx, x); err != nil {
					return err
				}
			}
			if err := x.save(ctx, tx, now); err != nil {
				return err
			}
		}
		out, err = s.view(ctx, tx, x, sl)
		return err
	})
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, out)
}

type AnswerView struct {
	Index       int            `json:"index"`
	Correct     bool           `json:"correct"`
	TimedOut    bool           `json:"timed_out"`
	Points      int            `json:"points"`
	Solution    catalog.Answer `json:"solution"`
	Explanation string         `json:"explanation"`
	Session     SessionView    `json:"session"`
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Index  int             `json:"index"`
		Answer *catalog.Answer `json:"answer"` // null : le joueur passe ou le temps est écoulé
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	var out AnswerView
	err := s.withSession(r, func(ctx context.Context, tx pgx.Tx, x *session) error {
		sl, err := scanSlot(tx.QueryRow(ctx, `SELECT `+slotColumns+` FROM quiz_session_questions WHERE session_id=$1 AND idx=$2`, x.ID, in.Index))
		if err != nil {
			return err
		}
		if sl == nil || sl.OpenedAt == nil {
			return platform.Conflict("question_not_open", "this question is not open")
		}
		q, err := catalog.Load(ctx, tx, sl.QuestionID)
		if err != nil {
			return err
		}
		if sl.AnsweredAt == nil { // sinon : renvoi réseau, on redonne le premier verdict
			if x.Status != "active" {
				return platform.Conflict("session_closed", "this session is over")
			}
			if err := s.settle(ctx, tx, x, sl, q, in.Answer); err != nil {
				return err
			}
			if x.over(s.Now()) {
				if err := s.finish(ctx, tx, x); err != nil {
					return err
				}
			}
			if err := x.save(ctx, tx, s.Now()); err != nil {
				return err
			}
		}
		out = AnswerView{Index: sl.Idx, Correct: *sl.Correct, Points: sl.Points, TimedOut: sl.AnsweredAt.Sub(*sl.DeadlineAt) > submitGrace,
			Solution: q.Reveal(sl.Presentation, x.Language), Explanation: q.Translations[x.Language].Explanation}
		out.Session, err = s.view(ctx, tx, x, nil)
		return err
	})
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, out)
}

func (s *Service) hint(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Index int `json:"index"`
		// Known est le nombre d'indices affichés : un renvoi réseau ne consomme pas un second indice.
		Known int `json:"known"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	var out SessionView
	err := s.withSession(r, func(ctx context.Context, tx pgx.Tx, x *session) error {
		sl, err := openSlot(ctx, tx, x.ID)
		if err != nil {
			return err
		}
		if x.Status != "active" || sl == nil || sl.Idx != in.Index || s.Now().After(*sl.DeadlineAt) {
			return platform.Conflict("question_not_open", "this question is not open")
		}
		q, err := catalog.Load(ctx, tx, sl.QuestionID)
		if err != nil {
			return err
		}
		shown := sl.Hints + q.FreeHints()
		if in.Known == shown {
			if shown >= len(q.Translations[x.Language].Hints) {
				return platform.Conflict("no_more_hints", "every hint is already visible")
			}
			sl.Hints++
			if _, err := tx.Exec(ctx, `UPDATE quiz_session_questions SET hints_used=$3 WHERE session_id=$1 AND idx=$2`, x.ID, sl.Idx, sl.Hints); err != nil {
				return err
			}
		}
		out, err = s.view(ctx, tx, x, sl)
		return err
	})
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, out)
}

func (s *Service) abandon(w http.ResponseWriter, r *http.Request) error {
	err := s.withSession(r, func(ctx context.Context, tx pgx.Tx, x *session) error {
		if x.Status != "active" {
			return nil
		}
		now := s.Now()
		x.Status, x.CompletedAt = "abandoned", &now
		return x.save(ctx, tx, now)
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) history(w http.ResponseWriter, r *http.Request) error {
	type item struct {
		ID        string    `json:"id"`
		Mode      string    `json:"mode"`
		ModeName  string    `json:"mode_name"`
		Category  *string   `json:"category"`
		Status    string    `json:"status"`
		Score     int       `json:"score"`
		Correct   int       `json:"correct"`
		Answered  int       `json:"answered"`
		StartedAt time.Time `json:"started_at"`
	}
	pg, me := platform.ReadPage(r), platform.Who(r)
	if pg.Cursor != "" && !platform.ValidID(pg.Cursor) {
		pg.Cursor = ""
	}
	rows, err := s.DB.Query(r.Context(), `SELECT s.id, s.mode, m.name, s.category_id, s.status, s.score, s.correct_count, s.answered_count, s.started_at
		FROM quiz_sessions s JOIN quiz_modes m ON m.code=s.mode WHERE s.user_id=$1 AND ($2='' OR s.id < nullif($2,'')::uuid) ORDER BY s.id DESC LIMIT $3`, me.UserID, pg.Cursor, pg.Limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	var items []item
	for rows.Next() {
		var i item
		var n platform.Loc
		if err := rows.Scan(&i.ID, &i.Mode, &n, &i.Category, &i.Status, &i.Score, &i.Correct, &i.Answered, &i.StartedAt); err != nil {
			return err
		}
		i.ModeName = n.In(me.Language)
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.ListOf(items, pg.Limit, func(i item) string { return i.ID }))
}

type ReviewItem struct {
	catalog.View
	Index       int             `json:"index"`
	Correct     bool            `json:"correct"`
	Points      int             `json:"points"`
	Answer      *catalog.Answer `json:"answer"`
	Solution    catalog.Answer  `json:"solution"`
	Explanation string          `json:"explanation"`
}

// review n'existe qu'une fois la partie terminée, et seulement pour les questions vues.
func (s *Service) review(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	x, err := loadSession(ctx, s.DB, id, platform.Who(r).UserID, false)
	if err != nil {
		return err
	}
	if x.Status == "active" {
		return platform.Conflict("session_active", "finish the session first")
	}
	rows, err := s.DB.Query(ctx, `SELECT `+slotColumns+` FROM quiz_session_questions WHERE session_id=$1 AND answered_at IS NOT NULL ORDER BY idx LIMIT 200`, id)
	if err != nil {
		return err
	}
	slots, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*slot, error) { return scanSlot(row) })
	if err != nil {
		return err
	}
	out := []ReviewItem{}
	for _, sl := range slots {
		q, err := catalog.Load(ctx, s.DB, sl.QuestionID)
		if err != nil {
			var pe *platform.Error
			if errors.As(err, &pe) {
				continue
			}
			return err
		}
		out = append(out, ReviewItem{View: q.View(sl.Presentation, x.Language, 99), Index: sl.Idx, Correct: *sl.Correct, Points: sl.Points,
			Answer: sl.Answer, Solution: q.Reveal(sl.Presentation, x.Language), Explanation: q.Translations[x.Language].Explanation})
	}
	return platform.JSON(w, http.StatusOK, platform.List[ReviewItem]{Items: out})
}

// Sweep ferme les parties oubliées.
func (s *Service) Sweep(ctx context.Context) error {
	now := s.Now()
	_, err := s.DB.Exec(ctx, `UPDATE quiz_sessions SET status='expired', completed_at=$1 WHERE status='active' AND last_active_at < $2`, now, now.Add(-staleAfter))
	return err
}

// Active renvoie la partie à reprendre, pour l'accueil.
func (s *Service) Active(ctx context.Context, userID string) (*SessionView, error) {
	var id string
	err := s.DB.QueryRow(ctx, `SELECT id::text FROM quiz_sessions WHERE user_id=$1 AND status='active' AND (ends_at IS NULL OR ends_at > $2) ORDER BY last_active_at DESC LIMIT 1`, userID, s.Now()).Scan(&id)
	if store.NoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	x, err := loadSession(ctx, s.DB, id, userID, false)
	if err != nil {
		return nil, err
	}
	v, err := s.view(ctx, s.DB, x, nil)
	return &v, err
}

// ValidConfig protège l'administration contre un mode injouable.
func (c Config) Valid() bool {
	return c.Questions >= 0 && c.Questions <= 50 && c.QuestionMS >= 5000 && c.QuestionMS <= 120000 && c.TotalMS >= 0 && c.Lives >= 0 && c.XPFactor >= 0 && c.XPFactor <= 5 &&
		(c.Questions > 0 || c.Lives > 0 || c.TotalMS > 0) && slices.Contains([]string{"", "daily", "weekly"}, c.Challenge)
}
