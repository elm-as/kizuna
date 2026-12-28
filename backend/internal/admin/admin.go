// Package admin est l'API d'administration. Toute action qui modifie un état est journalisée dans la même transaction.
package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/catalog"
	"kizuna/backend/internal/identity"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/progression"
	"kizuna/backend/internal/store"
)

type Service struct {
	*platform.Core
	IP  func(*http.Request) string
	Hub interface{ Count() (int, int) }
}

func (s *Service) Routes(rt *platform.Router) {
	p := platform.Perm
	rt.Handle("GET", "/api/v1/admin/questions", p(identity.PermContentWrite), s.listQuestions)
	rt.Handle("POST", "/api/v1/admin/questions", p(identity.PermContentWrite), s.createQuestion)
	rt.Handle("POST", "/api/v1/admin/questions/import", p(identity.PermContentWrite), s.importQuestions)
	rt.Handle("GET", "/api/v1/admin/questions/quality", p(identity.PermContentWrite), s.quality)
	rt.Handle("PUT", "/api/v1/admin/questions/{id}", p(identity.PermContentWrite), s.updateQuestion)
	// La permission dépend de la transition demandée : elle est vérifiée dans le gestionnaire.
	rt.Handle("POST", "/api/v1/admin/questions/{id}/transition", platform.User, s.transition)
	rt.Handle("GET", "/api/v1/admin/review-queue", p(identity.PermContentReview), s.reviewQueue)
	rt.Handle("GET", "/api/v1/admin/stats", p(identity.PermStatsRead), s.stats)
	rt.Handle("GET", "/api/v1/admin/users", p(identity.PermUsersRead), s.users)
	rt.Handle("POST", "/api/v1/admin/users/{id}/suspend", p(identity.PermUsersSuspend), s.suspend)
	rt.Handle("POST", "/api/v1/admin/users/{id}/unsuspend", p(identity.PermUsersSuspend), s.unsuspend)
	rt.Handle("PUT", "/api/v1/admin/users/{id}/roles", p(identity.PermRolesGrant), s.setRoles)
	rt.Handle("GET", "/api/v1/admin/reports", p(identity.PermReportsHandle), s.reports)
	rt.Handle("POST", "/api/v1/admin/reports/{id}/resolve", p(identity.PermReportsHandle), s.resolveReport)
	rt.Handle("GET", "/api/v1/admin/signals", p(identity.PermReportsHandle), s.signals)
	rt.Handle("GET", "/api/v1/admin/audit", p(identity.PermAuditRead), s.audit)
	rt.Handle("GET", "/api/v1/admin/settings", p(identity.PermSettingsWrite), s.settings)
	rt.Handle("PUT", "/api/v1/admin/settings/{key}", p(identity.PermSettingsWrite), s.setSetting)
}

func (s *Service) log(ctx context.Context, tx store.Querier, r *http.Request, action, kind, id string, data any) error {
	return identity.Audit(ctx, tx, s.Now(), platform.Who(r).UserID, action, kind, id, data, s.IP(r))
}

type questionInput struct {
	Format       string                         `json:"format"`
	Difficulty   int                            `json:"difficulty"`
	Category     string                         `json:"category"`
	Work         *string                        `json:"work"`
	Solution     catalog.Solution               `json:"solution"`
	Media        []catalog.Media                `json:"media"`
	Tags         []string                       `json:"tags"`
	Translations map[string]catalog.Translation `json:"translations"`
}

// Input est aussi le format des lots d'import et des données initiales.
type Input = questionInput

func (in questionInput) question() *catalog.Question {
	return &catalog.Question{Format: in.Format, Difficulty: in.Difficulty, Category: in.Category, Work: in.Work, Solution: in.Solution,
		Media: append([]catalog.Media{}, in.Media...), Tags: append([]string{}, in.Tags...), Translations: in.Translations}
}

// Save valide puis écrit une question en brouillon. id vide = création.
func Save(ctx context.Context, tx store.Querier, now time.Time, id string, in Input, author *string) (string, error) {
	q := in.question()
	if f := q.Validate(false); len(f) > 0 {
		return "", platform.Invalid(f)
	}
	if q.Work != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE slug=$1)`, *q.Work).Scan(&ok); err != nil {
			return "", err
		}
		if !ok {
			return "", platform.Invalid(map[string]string{"work": "unknown work " + *q.Work})
		}
	}
	var err error
	if id == "" {
		id = platform.NewID()
		_, err = tx.Exec(ctx, `INSERT INTO questions (id, format, interaction, difficulty, category_id, work_id, solution, media, tags, author_id, fingerprint, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,(SELECT id FROM works WHERE slug=$6),$7,$8,$9,$10,$11,$12,$12)`,
			id, q.Format, q.Interaction, q.Difficulty, q.Category, q.Work, q.Solution, q.Media, q.Tags, author, q.Fingerprint(), now)
	} else {
		_, err = tx.Exec(ctx, `UPDATE questions SET format=$2, interaction=$3, difficulty=$4, category_id=$5, work_id=(SELECT id FROM works WHERE slug=$6), solution=$7, media=$8, tags=$9, fingerprint=$10, updated_at=$11, version=version+1,
			served_count=0, correct_count=0 WHERE id=$1`,
			id, q.Format, q.Interaction, q.Difficulty, q.Category, q.Work, q.Solution, q.Media, q.Tags, q.Fingerprint(), now)
	}
	switch {
	case store.Violates(err, "questions_fingerprint_key"):
		return "", platform.Conflict("duplicate_question", "a question with the same wording already exists")
	case store.Violates(err, "questions_category_id_fkey"):
		return "", platform.Invalid(map[string]string{"category": "unknown category"})
	case err != nil:
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM question_translations WHERE question_id=$1`, id); err != nil {
		return "", err
	}
	for lang, t := range q.Translations {
		if t.Labels == nil {
			t.Labels = map[string]string{}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO question_translations (question_id, lang, prompt, explanation, labels, hints, accepted) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			id, lang, strings.TrimSpace(t.Prompt), strings.TrimSpace(t.Explanation), t.Labels, append([]string{}, t.Hints...), append([]string{}, t.Accepted...)); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (s *Service) createQuestion(w http.ResponseWriter, r *http.Request) error {
	var in questionInput
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	var id string
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) (err error) {
		if id, err = Save(ctx, tx, s.Now(), "", in, &me.UserID); err != nil {
			return err
		}
		return s.log(ctx, tx, r, "question.create", "question", id, nil)
	})
	if err != nil {
		return err
	}
	q, err := catalog.Load(ctx, s.DB, id)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusCreated, q)
}

func (s *Service) updateQuestion(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	var in questionInput
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM questions WHERE id=$1 FOR UPDATE`, id).Scan(&status)
		if store.NoRows(err) {
			return platform.NotFound("question")
		}
		if err != nil {
			return err
		}
		if status != "draft" {
			return platform.Conflict("not_editable", "only a draft can be edited: archive it, then reopen it")
		}
		if _, err := Save(ctx, tx, s.Now(), id, in, nil); err != nil {
			return err
		}
		return s.log(ctx, tx, r, "question.update", "question", id, nil)
	})
	if err != nil {
		return err
	}
	q, err := catalog.Load(ctx, s.DB, id)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, q)
}

// lifecycle associe à chaque transition la permission qu'elle exige.
var lifecycle = map[[2]string]string{
	{"draft", "review"}:       identity.PermContentWrite,
	{"review", "draft"}:       identity.PermContentReview,
	{"review", "approved"}:    identity.PermContentReview,
	{"approved", "published"}: identity.PermContentPublish,
	{"approved", "draft"}:     identity.PermContentPublish,
	{"published", "archived"}: identity.PermContentPublish,
	{"draft", "archived"}:     identity.PermContentWrite,
	{"archived", "draft"}:     identity.PermContentWrite,
}

func (s *Service) transition(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		To   string `json:"to"`
		Note string `json:"note"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	if !me.Permissions[identity.PermContentWrite] && !me.Permissions[identity.PermContentReview] && !me.Permissions[identity.PermContentPublish] {
		return platform.Forbidden("forbidden", "missing permission")
	}
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM questions WHERE id=$1 FOR UPDATE`, id); err != nil {
			return err
		}
		q, err := catalog.Load(ctx, tx, id)
		if err != nil {
			return err
		}
		perm, ok := lifecycle[[2]string{q.Status, in.To}]
		if !ok {
			return platform.Conflict("invalid_transition", "cannot go from "+q.Status+" to "+in.To)
		}
		if !me.Permissions[perm] {
			return platform.Forbidden("forbidden", "missing permission "+perm)
		}
		if in.To == "approved" && q.AuthorID != nil && *q.AuthorID == me.UserID && !me.Permissions[identity.PermSelfReview] {
			return platform.Forbidden("self_review", "someone else must review your question")
		}
		if in.To == "approved" || in.To == "published" {
			if f := q.Validate(true); len(f) > 0 {
				return platform.Invalid(f)
			}
		}
		if err := Move(ctx, tx, s.Now(), id, q.Status, in.To, &me.UserID, in.Note); err != nil {
			return err
		}
		return s.log(ctx, tx, r, "question."+in.To, "question", id, map[string]string{"from": q.Status, "note": in.Note})
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func Move(ctx context.Context, tx store.Querier, now time.Time, id, from, to string, actor *string, note string) error {
	if _, err := tx.Exec(ctx, `UPDATE questions SET status=$2, updated_at=$3, published_at=CASE WHEN $2='published' THEN $3 ELSE published_at END WHERE id=$1`, id, to, now); err != nil {
		if store.Violates(err, "questions_fingerprint_key") {
			return platform.Conflict("duplicate_question", "a question with the same wording already exists")
		}
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO question_reviews (question_id, from_status, to_status, actor_id, note, created_at) VALUES ($1,$2,$3,$4,$5,$6)`, id, from, to, actor, note, now)
	return err
}

func (s *Service) importQuestions(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Questions []json.RawMessage `json:"questions"`
	}
	if err := platform.DecodeMax(r, &in, 4<<20); err != nil {
		return err
	}
	if len(in.Questions) == 0 || len(in.Questions) > 500 {
		return platform.Invalid(map[string]string{"questions": "1 to 500 questions per batch"})
	}
	ctx, me := r.Context(), platform.Who(r)
	type rowError struct {
		Row    int               `json:"row"`
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields,omitempty"`
	}
	created, bad := []string{}, []rowError{}
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		created, bad = []string{}, []rowError{}
		for i, raw := range in.Questions {
			var q questionInput
			if err := json.Unmarshal(raw, &q); err != nil {
				bad = append(bad, rowError{Row: i, Code: "malformed_body", Fields: map[string]string{"json": err.Error()}})
				continue
			}
			var id string
			err := pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) (err error) { id, err = Save(ctx, sp, s.Now(), "", q, &me.UserID); return })
			if pe, ok := err.(*platform.Error); ok {
				bad = append(bad, rowError{Row: i, Code: pe.Code, Fields: pe.Fields})
				continue
			}
			if err != nil {
				return err
			}
			created = append(created, id)
		}
		return s.log(ctx, tx, r, "question.import", "question", "batch", map[string]int{"created": len(created), "rejected": len(bad)})
	})
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, map[string]any{"created": created, "errors": bad})
}

func (s *Service) questions(ctx context.Context, status, category, search string, pg platform.Page) (platform.List[*catalog.Question], error) {
	if pg.Cursor != "" && !platform.ValidID(pg.Cursor) {
		pg.Cursor = ""
	}
	rows, err := s.DB.Query(ctx, `SELECT id::text FROM questions q WHERE ($1='' OR status=$1) AND ($2='' OR category_id=$2)
		AND ($3='' OR EXISTS (SELECT 1 FROM question_translations t WHERE t.question_id=q.id AND strpos(lower(t.prompt), lower($3)) > 0))
		AND ($4='' OR id < nullif($4,'')::uuid) ORDER BY id DESC LIMIT $5`, status, category, search, pg.Cursor, pg.Limit+1)
	if err != nil {
		return platform.List[*catalog.Question]{}, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return platform.List[*catalog.Question]{}, err
	}
	var out []*catalog.Question
	for _, id := range ids {
		q, err := catalog.Load(ctx, s.DB, id)
		if err != nil {
			return platform.List[*catalog.Question]{}, err
		}
		out = append(out, q)
	}
	return platform.ListOf(out, pg.Limit, func(q *catalog.Question) string { return q.ID }), nil
}

func (s *Service) listQuestions(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	l, err := s.questions(r.Context(), q.Get("status"), q.Get("category"), q.Get("q"), platform.ReadPage(r))
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, l)
}

func (s *Service) reviewQueue(w http.ResponseWriter, r *http.Request) error {
	l, err := s.questions(r.Context(), "review", "", "", platform.ReadPage(r))
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, l)
}

// rowsJSON sert les listes d'administration simples telles que la base les décrit.
func (s *Service) rowsJSON(w http.ResponseWriter, r *http.Request, sql string, args ...any) error {
	var raw json.RawMessage
	if err := s.DB.QueryRow(r.Context(), `SELECT coalesce(json_agg(t),'[]') FROM (`+sql+`) t`, args...).Scan(&raw); err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, map[string]any{"items": raw})
}

// quality repère les questions dont les résultats contredisent la difficulté annoncée, ou signalées par des joueurs.
func (s *Service) quality(w http.ResponseWriter, r *http.Request) error {
	return s.rowsJSON(w, r, `SELECT q.id, t.prompt, q.difficulty, q.category_id AS category, q.served_count, round(q.correct_count::numeric/greatest(q.served_count,1),2) AS success_rate,
			(SELECT count(*) FROM reports x WHERE x.target_type='question' AND x.target_id=q.id::text AND x.status='open') AS open_reports,
			CASE WHEN q.served_count >= 30 AND q.correct_count < q.served_count*0.15 THEN 'almost_always_wrong'
			     WHEN q.served_count >= 30 AND q.correct_count > q.served_count*0.97 AND q.difficulty > 1 THEN 'too_easy' ELSE 'reported' END AS issue
		FROM questions q JOIN question_translations t ON t.question_id=q.id AND t.lang='en'
		WHERE q.status='published' AND ((q.served_count >= 30 AND (q.correct_count < q.served_count*0.15 OR (q.correct_count > q.served_count*0.97 AND q.difficulty > 1)))
			OR EXISTS (SELECT 1 FROM reports x WHERE x.target_type='question' AND x.target_id=q.id::text AND x.status='open'))
		ORDER BY open_reports DESC, q.served_count DESC LIMIT 200`)
}

func (s *Service) stats(w http.ResponseWriter, r *http.Request) error {
	now := s.Now()
	day, week := now.Add(-24*time.Hour), now.Add(-7*24*time.Hour)
	var raw json.RawMessage
	err := s.DB.QueryRow(r.Context(), `SELECT json_build_object(
		'users', (SELECT count(*) FROM users WHERE status<>'deleted'),
		'registrations_7d', (SELECT count(*) FROM users WHERE created_at > $2),
		'active_24h', (SELECT count(DISTINCT user_id) FROM xp_events WHERE created_at > $1),
		'active_7d', (SELECT count(DISTINCT user_id) FROM xp_events WHERE created_at > $2),
		'sessions_7d', (SELECT count(*) FROM quiz_sessions WHERE started_at > $2),
		'completion_rate_7d', (SELECT round(avg((status='completed')::int),3) FROM quiz_sessions WHERE started_at > $2 AND status<>'active'),
		'accuracy_7d', (SELECT round(sum(correct_count)::numeric/nullif(sum(answered_count),0),3) FROM quiz_sessions WHERE started_at > $2),
		'duels_7d', (SELECT count(*) FROM duels WHERE state IN ('FINISHED','ABANDONED') AND finished_at > $2),
		'duel_abandon_rate_7d', (SELECT round(avg((state='ABANDONED')::int),3) FROM duels WHERE state IN ('FINISHED','ABANDONED') AND finished_at > $2),
		'questions', (SELECT json_object_agg(status, n) FROM (SELECT status, count(*) n FROM questions GROUP BY 1) t),
		'open_reports', (SELECT count(*) FROM reports WHERE status='open'),
		'daily', (SELECT coalesce(json_agg(t),'[]') FROM (SELECT started_at::date AS day, count(*) AS sessions, count(DISTINCT user_id) AS players FROM quiz_sessions WHERE started_at > $2 GROUP BY 1 ORDER BY 1) t))`, day, week).Scan(&raw)
	if err != nil {
		return err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	users, conns := s.Hub.Count()
	out["realtime_this_instance"] = map[string]int{"users": users, "connections": conns}
	return platform.JSON(w, http.StatusOK, out)
}

func (s *Service) users(w http.ResponseWriter, r *http.Request) error {
	return s.rowsJSON(w, r, `SELECT u.id, p.username, u.email, u.status, u.suspended_until, u.suspended_reason, u.email_verified_at IS NOT NULL AS email_verified, u.created_at, g.level, pr.rating,
			ARRAY(SELECT role FROM user_roles x WHERE x.user_id=u.id) AS roles,
			(SELECT count(*) FROM reports x WHERE x.target_type='user' AND x.target_id=u.id::text AND x.status='open') AS open_reports
		FROM users u JOIN profiles p ON p.user_id=u.id JOIN player_progress g ON g.user_id=u.id JOIN player_ratings pr ON pr.user_id=u.id
		WHERE u.status<>'deleted' AND ($1='' OR strpos(lower(p.username), lower($1))>0 OR lower(u.email)=lower($1) OR u.id::text=$1) ORDER BY u.created_at DESC LIMIT 100`, r.URL.Query().Get("q"))
}

// guard empêche d'agir sur soi-même ou sur un super administrateur sans l'être.
func (s *Service) guard(ctx context.Context, tx pgx.Tx, r *http.Request, id string) error {
	me := platform.Who(r)
	if id == me.UserID {
		return platform.Conflict("self_target", "you cannot do this to your own account")
	}
	var exists, super bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id=$1 AND status<>'deleted'), EXISTS (SELECT 1 FROM user_roles WHERE user_id=$1 AND role IN ('super_admin','administrator'))`, id).Scan(&exists, &super); err != nil {
		return err
	}
	if !exists {
		return platform.NotFound("user")
	}
	if super && !me.Permissions[identity.PermRolesGrant] {
		return platform.Forbidden("forbidden", "only a super admin can act on an administrator")
	}
	return nil
}

func (s *Service) suspend(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Days   int    `json:"days"` // 0 = durée indéterminée
		Reason string `json:"reason"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Reason) == "" || in.Days < 0 || in.Days > 3650 {
		return platform.Invalid(map[string]string{"reason": "a reason is required"})
	}
	ctx, now := r.Context(), s.Now()
	var until *time.Time
	if in.Days > 0 {
		t := now.Add(time.Duration(in.Days) * 24 * time.Hour)
		until = &t
	}
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.guard(ctx, tx, r, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET status='suspended', suspended_until=$2, suspended_reason=$3 WHERE id=$1`, id, until, in.Reason); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM matchmaking_tickets WHERE user_id=$1`, id); err != nil {
			return err
		}
		return s.log(ctx, tx, r, "user.suspend", "user", id, in)
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) unsuspend(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.guard(ctx, tx, r, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET status='active', suspended_until=NULL, suspended_reason=NULL WHERE id=$1`, id); err != nil {
			return err
		}
		return s.log(ctx, tx, r, "user.unsuspend", "user", id, nil)
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) setRoles(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Roles []string `json:"roles"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	for _, role := range in.Roles {
		if _, ok := identity.Roles[role]; !ok {
			return platform.Invalid(map[string]string{"roles": "unknown role " + role})
		}
	}
	ctx := r.Context()
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.guard(ctx, tx, r, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id=$1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role, granted_by, granted_at) SELECT DISTINCT $1::uuid, x, $3::uuid, $4::timestamptz FROM unnest($2::text[]) x`, id, append([]string{}, in.Roles...), platform.Who(r).UserID, s.Now()); err != nil {
			return err
		}
		return s.log(ctx, tx, r, "user.roles", "user", id, in)
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) reports(w http.ResponseWriter, r *http.Request) error {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	return s.rowsJSON(w, r, `SELECT x.id, x.target_type, x.target_id, x.reason, x.note, x.status, x.created_at, x.resolution, rp.username AS reporter,
			CASE x.target_type WHEN 'user' THEN (SELECT username FROM profiles WHERE user_id::text=x.target_id)
			ELSE (SELECT prompt FROM question_translations WHERE question_id::text=x.target_id AND lang='en') END AS target
		FROM reports x LEFT JOIN profiles rp ON rp.user_id=x.reporter_id WHERE x.status=$1 ORDER BY x.created_at LIMIT 200`, status)
}

func (s *Service) resolveReport(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Status     string `json:"status"`
		Resolution string `json:"resolution"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	if in.Status != "resolved" && in.Status != "dismissed" {
		return platform.Invalid(map[string]string{"status": "resolved or dismissed"})
	}
	ctx := r.Context()
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE reports SET status=$2, resolution=$3, handled_by=$4, handled_at=$5 WHERE id=$1 AND status='open'`, id, in.Status, in.Resolution, platform.Who(r).UserID, s.Now())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return platform.NotFound("open report")
		}
		return s.log(ctx, tx, r, "report."+in.Status, "report", id, in)
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) signals(w http.ResponseWriter, r *http.Request) error {
	return s.rowsJSON(w, r, `SELECT x.id, p.username, x.user_id, x.kind, x.data, x.created_at, count(*) OVER (PARTITION BY x.user_id) AS total FROM security_signals x JOIN profiles p ON p.user_id=x.user_id ORDER BY x.id DESC LIMIT 200`)
}

func (s *Service) audit(w http.ResponseWriter, r *http.Request) error {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	return s.rowsJSON(w, r, `SELECT a.id, p.username AS actor, a.action, a.target_type, a.target_id, a.data, a.created_at FROM audit_logs a LEFT JOIN profiles p ON p.user_id=a.actor_id WHERE $1=0 OR a.id < $1 ORDER BY a.id DESC LIMIT 100`, before)
}

func (s *Service) settings(w http.ResponseWriter, r *http.Request) error {
	return s.rowsJSON(w, r, `SELECT key, value, updated_at FROM settings ORDER BY key`)
}

var homeSections = []string{"daily", "resume", "quick", "duel", "ranking", "modes"}

func validSetting(key string, raw json.RawMessage) error {
	bad := func(m string) error { return platform.Invalid(map[string]string{"value": m}) }
	switch key {
	case "home.sections":
		var v []string
		if json.Unmarshal(raw, &v) != nil {
			return bad("list of section names expected")
		}
		for _, x := range v {
			if !slices.Contains(homeSections, x) {
				return bad(fmt.Sprintf("unknown section %q", x))
			}
		}
	case "economy":
		var v progression.Economy
		if json.Unmarshal(raw, &v) != nil || !v.Valid() {
			return bad("invalid economy values")
		}
	default:
		return platform.NotFound("setting")
	}
	return nil
}

func (s *Service) setSetting(w http.ResponseWriter, r *http.Request) error {
	key := r.PathValue("key")
	var in struct {
		Value json.RawMessage `json:"value"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	if err := validSetting(key, in.Value); err != nil {
		return err
	}
	ctx := r.Context()
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE settings SET value=$2, updated_at=$3 WHERE key=$1`, key, in.Value, s.Now()); err != nil {
			return err
		}
		return s.log(ctx, tx, r, "setting.update", "setting", key, in)
	})
	if err != nil {
		return err
	}
	return platform.NoContent(w)
}
