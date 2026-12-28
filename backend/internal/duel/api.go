package duel

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/catalog"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/progression"
	"kizuna/backend/internal/realtime"
	"kizuna/backend/internal/store"
)

func asError(err error, target **platform.Error) bool { return errors.As(err, target) }

func (s *Service) Routes(rt *platform.Router) {
	rt.Handle("GET", "/api/v1/matchmaking", platform.User, s.queueStatus)
	rt.Handle("POST", "/api/v1/matchmaking", platform.User, s.enqueue)
	rt.Handle("DELETE", "/api/v1/matchmaking", platform.User, s.dequeue)
	rt.Handle("GET", "/api/v1/duels", platform.User, s.history)
	rt.Handle("POST", "/api/v1/duels", platform.User, s.invite)
	rt.Handle("POST", "/api/v1/duels/join", platform.User, s.joinByCode)
	rt.Handle("GET", "/api/v1/duels/{id}", platform.User, s.get)
	rt.Handle("POST", "/api/v1/duels/{id}/accept", platform.User, s.accept)
	rt.Handle("POST", "/api/v1/duels/{id}/decline", platform.User, s.decline)
	rt.Handle("POST", "/api/v1/duels/{id}/answers", platform.User, s.answer)
	rt.Handle("POST", "/api/v1/duels/{id}/forfeit", platform.User, s.forfeit)
	rt.Handle("POST", "/api/v1/duels/{id}/rematch", platform.User, s.rematch)
}

type PlayerView struct {
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
	Rating   int    `json:"rating"`
	Division string `json:"division"`
	Score    int    `json:"score"`
	Correct  int    `json:"correct"`
	TotalMS  int    `json:"total_ms"`
	// Answered indique que le joueur a répondu à la manche en cours, sans dire quoi.
	Answered bool `json:"answered"`
}

type RoundView struct {
	catalog.View
	Round       int     `json:"round"`
	TimeLimitMS int     `json:"time_limit_ms"`
	RemainingMS int     `json:"remaining_ms"`
	MyChoice    *string `json:"my_choice"`
	// Renseignés seulement une fois la manche terminée.
	Solution       *string `json:"solution"`
	Explanation    string  `json:"explanation"`
	OpponentChoice *string `json:"opponent_choice"`
	MyPoints       int     `json:"my_points"`
	OpponentPoints int     `json:"opponent_points"`
}

type ResultView struct {
	Outcome      string `json:"outcome"` // win, loss, draw, none
	Reason       string `json:"reason"`
	RatingBefore *int   `json:"rating_before"`
	RatingDelta  *int   `json:"rating_delta"`
	XP           int    `json:"xp"`
}

type View struct {
	ID          string      `json:"id"`
	Seq         int64       `json:"seq"`
	Kind        string      `json:"kind"`
	State       State       `json:"state"`
	Category    *string     `json:"category"`
	Round       int         `json:"round"`
	TotalRounds int         `json:"total_rounds"`
	RemainingMS int         `json:"remaining_ms"` // jusqu'à la prochaine étape
	InviteCode  *string     `json:"invite_code"`
	Me          *PlayerView `json:"me"`
	Opponent    *PlayerView `json:"opponent"`
	Current     *RoundView  `json:"current"`
	Result      *ResultView `json:"result"`
	CreatedAt   time.Time   `json:"created_at"`
}

func (s *Service) playerView(ctx context.Context, p *player, lang string) (*PlayerView, error) {
	v := &PlayerView{Score: p.Score, Correct: p.Correct, TotalMS: p.TotalMS}
	var name platform.Loc
	var deleted bool
	err := s.DB.QueryRow(ctx, `SELECT p.username, p.avatar_key, r.rating, (SELECT name FROM divisions d WHERE d.min_rating <= r.rating ORDER BY d.min_rating DESC LIMIT 1), u.status='deleted'
		FROM profiles p JOIN users u ON u.id=p.user_id JOIN player_ratings r ON r.user_id=p.user_id WHERE p.user_id=$1`, p.UserID).Scan(&v.Username, &v.Avatar, &v.Rating, &name, &deleted)
	v.Division = name.In(lang)
	if deleted {
		v.Username = ""
	}
	return v, err
}

// view construit ce que userID a le droit de voir : jamais la solution d'une manche ouverte, ni la réponse adverse.
func (s *Service) view(ctx context.Context, d *duel, userID string) (*View, error) {
	me, other := d.player(userID)
	v := &View{ID: d.ID, Seq: d.Seq, Kind: d.Kind, State: d.State, Category: d.Category, Round: d.Round, TotalRounds: d.Total, CreatedAt: d.CreatedAt}
	now := s.Now()
	if d.NextAt != nil {
		v.RemainingMS = int(max(0, d.NextAt.Sub(now)).Milliseconds())
	}
	lang := "en"
	var err error
	if me != nil {
		lang = me.Language
		if v.Me, err = s.playerView(ctx, me, lang); err != nil {
			return nil, err
		}
		if d.State == Waiting && d.CreatedBy != nil && *d.CreatedBy == userID {
			v.InviteCode = d.InviteCode
		}
	}
	if other != nil {
		if v.Opponent, err = s.playerView(ctx, other, lang); err != nil {
			return nil, err
		}
	}
	if d.Round > 0 && me != nil && other != nil {
		var qid string
		var pres catalog.Presentation
		var closes *time.Time
		if err := s.DB.QueryRow(ctx, `SELECT question_id::text, presentation, closes_at FROM duel_rounds WHERE duel_id=$1 AND idx=$2`, d.ID, d.Round).Scan(&qid, &pres, &closes); err != nil {
			return nil, err
		}
		q, err := catalog.Load(ctx, s.DB, qid)
		if err != nil {
			return nil, err
		}
		got, err := answers(ctx, s.DB, d.ID, d.Round)
		if err != nil {
			return nil, err
		}
		mine, iAnswered := got[userID]
		theirs, theyAnswered := got[other.UserID]
		v.Me.Answered, v.Opponent.Answered = iAnswered, theyAnswered
		r := &RoundView{View: q.View(pres, lang, 0), Round: d.Round, TimeLimitMS: d.RoundMS}
		if iAnswered {
			r.MyChoice = &mine.Choice
		}
		if d.State == InProgress {
			r.RemainingMS = int(max(0, closes.Sub(now)).Milliseconds())
		} else {
			sol := q.Reveal(pres, lang).Choice
			r.Solution, r.Explanation = &sol, q.Translations[lang].Explanation
			r.MyPoints, r.OpponentPoints = mine.Points, theirs.Points
			if theyAnswered {
				r.OpponentChoice = &theirs.Choice
			}
		}
		v.Current = r
	}
	if d.State.Terminal() && me != nil {
		r := &ResultView{Outcome: "none", RatingBefore: me.RatingBefore, RatingDelta: me.Delta, XP: me.XP}
		if d.EndReason != nil {
			r.Reason = *d.EndReason
		}
		if d.State == Finished || d.State == Abandoned {
			switch {
			case d.WinnerID == nil:
				r.Outcome = "draw"
			case *d.WinnerID == userID:
				r.Outcome = "win"
			default:
				r.Outcome = "loss"
			}
		}
		v.Result = r
	}
	return v, nil
}

func (s *Service) reply(w http.ResponseWriter, r *http.Request, status int, id string) error {
	d, err := load(r.Context(), s.DB, id, "")
	if err != nil {
		return err
	}
	v, err := s.view(r.Context(), d, platform.Who(r).UserID)
	if err != nil {
		return err
	}
	return platform.JSON(w, status, v)
}

func (s *Service) activeDuel(ctx context.Context, userID string) (*string, error) {
	var id *string
	err := s.DB.QueryRow(ctx, `SELECT d.id::text FROM duels d JOIN duel_participants p ON p.duel_id=d.id WHERE p.user_id=$1 AND d.state IN ('READY','IN_PROGRESS','ROUND_COMPLETED') LIMIT 1`, userID).Scan(&id)
	if store.NoRows(err) {
		return nil, nil
	}
	return id, err
}

// Resume est appelé à l'ouverture d'une connexion temps réel : un joueur déconnecté retrouve son duel.
func (s *Service) Resume(ctx context.Context, userID string) []realtime.Message {
	id, err := s.activeDuel(ctx, userID)
	if err != nil || id == nil {
		return nil
	}
	d, err := load(ctx, s.DB, *id, "")
	if err != nil {
		return nil
	}
	v, err := s.view(ctx, d, userID)
	if err != nil {
		return nil
	}
	return []realtime.Message{{Type: "duel.state", Data: v}}
}

func (s *Service) queueStatus(w http.ResponseWriter, r *http.Request) error {
	me := platform.Who(r)
	id, err := s.activeDuel(r.Context(), me.UserID)
	if err != nil {
		return err
	}
	out := map[string]any{"status": "idle", "duel_id": id, "waited_ms": 0}
	var since time.Time
	err = s.DB.QueryRow(r.Context(), `SELECT enqueued_at FROM matchmaking_tickets WHERE user_id=$1`, me.UserID).Scan(&since)
	if err == nil {
		out["status"], out["waited_ms"] = "searching", s.Now().Sub(since).Milliseconds()
	} else if !store.NoRows(err) {
		return err
	}
	if id != nil {
		out["status"] = "matched"
	}
	return platform.JSON(w, http.StatusOK, out)
}

func (s *Service) checkCategory(ctx context.Context, c *string) error {
	if c == nil {
		return nil
	}
	var ok bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE id=$1 AND active)`, *c).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return platform.Invalid(map[string]string{"category": "unknown category"})
	}
	return nil
}

func (s *Service) enqueue(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Kind     string  `json:"kind"`
		Category *string `json:"category"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me, now := r.Context(), platform.Who(r), s.Now()
	if in.Kind != "ranked" && in.Kind != "casual" {
		return platform.Invalid(map[string]string{"kind": "ranked or casual"})
	}
	if in.Kind == "ranked" && !me.EmailVerified {
		return platform.Forbidden("email_not_verified", "verify your email to play ranked duels")
	}
	if err := s.checkCategory(ctx, in.Category); err != nil {
		return err
	}
	if err := s.Limit(ctx, "queue:"+me.UserID, 30, time.Minute); err != nil {
		return err
	}
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.reserve(ctx, tx, "", me.UserID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO matchmaking_tickets (user_id, kind, category_id, language, rating, enqueued_at, expires_at)
			SELECT $1,$2,$3,$4,rating,$5,$6 FROM player_ratings WHERE user_id=$1`, me.UserID, in.Kind, in.Category, me.Language, now, now.Add(ticketTTL))
		return err
	})
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusAccepted, map[string]any{"status": "searching", "duel_id": nil, "waited_ms": 0})
}

func (s *Service) dequeue(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM matchmaking_tickets WHERE user_id=$1`, platform.Who(r).UserID); err != nil {
		return err
	}
	return platform.NoContent(w)
}

func (s *Service) newInvite(me *platform.Principal, category, invited, rematchOf *string) *duel {
	now := s.Now()
	exp, code := now.Add(inviteTTL), platform.NewCode(6)
	return &duel{ID: platform.NewID(), Kind: "friend", Category: category, State: Waiting, Total: rounds, RoundMS: int(roundTime.Milliseconds()), NextAt: &exp,
		InviteCode: &code, InvitedID: invited, CreatedBy: &me.UserID, RematchOf: rematchOf, CreatedAt: now, Players: []*player{{UserID: me.UserID, Language: me.Language}}}
}

func (s *Service) invite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Opponent *string `json:"opponent"` // pseudo d'un ami, ou null pour un simple code à partager
		Category *string `json:"category"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	if err := s.checkCategory(ctx, in.Category); err != nil {
		return err
	}
	if err := s.Limit(ctx, "invite:"+me.UserID, 10, 5*time.Minute); err != nil {
		return err
	}
	var invited *string
	if in.Opponent != nil {
		var id string
		// Seul un ami accepté peut être défié directement ; bloquer quelqu'un supprime l'amitié, donc ferme aussi cette voie.
		err := s.DB.QueryRow(ctx, `SELECT p.user_id::text FROM profiles p JOIN friendships f ON f.status='accepted' AND f.user_low=least(p.user_id,$2::uuid) AND f.user_high=greatest(p.user_id,$2::uuid)
			WHERE lower(p.username)=lower($1)`, *in.Opponent, me.UserID).Scan(&id)
		if store.NoRows(err) {
			return platform.Forbidden("not_friends", "you can only challenge a friend directly")
		}
		if err != nil {
			return err
		}
		invited = &id
	}
	d := s.newInvite(me, in.Category, invited, nil)
	if err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error { return s.createInvite(ctx, tx, me, d) }); err != nil {
		return err
	}
	return s.reply(w, r, http.StatusCreated, d.ID)
}

func (s *Service) createInvite(ctx context.Context, tx pgx.Tx, me *platform.Principal, d *duel) error {
	if err := s.reserve(ctx, tx, "", me.UserID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE duels SET state='CANCELLED', end_reason='replaced', next_at=NULL, seq=seq+1, finished_at=$2 WHERE created_by=$1 AND state='WAITING'`, me.UserID, s.Now()); err != nil {
		return err
	}
	if err := s.insert(ctx, tx, d); err != nil {
		return err
	}
	if d.InvitedID == nil {
		return nil
	}
	if err := progression.Notify(ctx, tx, s.Now(), *d.InvitedID, "duel_invitation", "duel:"+d.ID, map[string]any{"duel_id": d.ID, "from": me.UserID}); err != nil {
		return err
	}
	realtime.Send(ctx, s.Bus, *d.InvitedID, realtime.Message{Type: "duel.invitation", Data: map[string]any{"duel_id": d.ID}})
	return nil
}

func (s *Service) joinByCode(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	if err := s.Limit(r.Context(), "join:"+platform.Who(r).UserID, 10, time.Minute); err != nil {
		return err
	}
	var id string
	err := s.DB.QueryRow(r.Context(), `SELECT id::text FROM duels WHERE invite_code=$1 AND state='WAITING' AND invited_id IS NULL`, strings.ToUpper(strings.TrimSpace(in.Code))).Scan(&id)
	if store.NoRows(err) {
		return platform.Err(http.StatusNotFound, "invite_not_found", "this code is wrong or expired")
	}
	if err != nil {
		return err
	}
	return s.enter(w, r, id, true)
}

func (s *Service) accept(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	return s.enter(w, r, id, false)
}

func (s *Service) enter(w http.ResponseWriter, r *http.Request, id string, byCode bool) error {
	ctx, me := r.Context(), platform.Who(r)
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		// Même ordre de verrous que partout ailleurs : joueurs d'abord, duel ensuite.
		var creator string
		var invited *string
		if err := tx.QueryRow(ctx, `SELECT created_by::text, invited_id::text FROM duels WHERE id=$1 AND created_by IS NOT NULL`, id).Scan(&creator, &invited); store.NoRows(err) {
			return platform.NotFound("duel")
		} else if err != nil {
			return err
		}
		if !byCode && (invited == nil || *invited != me.UserID) {
			return platform.NotFound("duel")
		}
		if creator == me.UserID {
			return platform.Conflict("own_duel", "you cannot join your own duel")
		}
		var blocked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM blocks WHERE (blocker_id=$1 AND blocked_id=$2) OR (blocker_id=$2 AND blocked_id=$1))`, me.UserID, creator).Scan(&blocked); err != nil {
			return err
		}
		if blocked {
			return platform.NotFound("duel")
		}
		if err := s.reserve(ctx, tx, id, me.UserID, creator); err != nil {
			return err
		}
		d, err := load(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		if d.State != Waiting || len(d.Players) != 1 || !d.NextAt.After(s.Now()) {
			return platform.Conflict("duel_unavailable", "this duel is no longer available")
		}
		p := &player{UserID: me.UserID, Language: me.Language}
		if err := s.join(ctx, tx, id, 2, p); err != nil {
			return err
		}
		d.Players = append(d.Players, p)
		return s.prepare(ctx, tx, d)
	})
	if err != nil {
		return err
	}
	s.push(ctx, id)
	return s.reply(w, r, http.StatusOK, id)
}

// decline sert à l'invité qui refuse comme au créateur qui annule.
func (s *Service) decline(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		d, err := load(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		creator, invited := d.CreatedBy != nil && *d.CreatedBy == me.UserID, d.InvitedID != nil && *d.InvitedID == me.UserID
		if !creator && !invited {
			return platform.NotFound("duel")
		}
		if d.State != Waiting {
			return platform.Conflict("duel_unavailable", "this duel has already started or ended")
		}
		reason := "declined"
		if creator {
			reason = "cancelled_by_creator"
		}
		return s.end(ctx, tx, d, Cancelled, nil, reason)
	})
	if err != nil {
		return err
	}
	s.push(ctx, id)
	return platform.NoContent(w)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	d, err := load(r.Context(), s.DB, id, "")
	if err != nil {
		return err
	}
	me := platform.Who(r).UserID
	if p, _ := d.player(me); p == nil && (d.InvitedID == nil || *d.InvitedID != me) {
		return platform.NotFound("duel")
	}
	v, err := s.view(r.Context(), d, me)
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, v)
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	now := s.Now() // heure de réception, prise avant toute attente de verrou
	var in struct {
		Round  int    `json:"round"`
		Choice string `json:"choice"`
	}
	if err := platform.Decode(r, &in); err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	recorded := false
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		recorded = false
		d, err := load(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		p, _ := d.player(me.UserID)
		if p == nil {
			return platform.NotFound("duel")
		}
		got, err := answers(ctx, tx, id, in.Round)
		if err != nil {
			return err
		}
		if _, dup := got[me.UserID]; dup {
			return nil // renvoi : la première réponse fait foi
		}
		if d.State != InProgress || d.Round != in.Round {
			return platform.Conflict("round_closed", "this round is not open")
		}
		var qid string
		var pres catalog.Presentation
		var opened, closes time.Time
		if err := tx.QueryRow(ctx, `SELECT question_id::text, presentation, opened_at, closes_at FROM duel_rounds WHERE duel_id=$1 AND idx=$2`, id, d.Round).Scan(&qid, &pres, &opened, &closes); err != nil {
			return err
		}
		if now.After(closes.Add(submitGrace)) {
			return platform.Conflict("round_closed", "too late")
		}
		q, err := catalog.Load(ctx, tx, qid)
		if err != nil {
			return err
		}
		correct, err := q.Grade(pres, p.Language, catalog.Answer{Choice: in.Choice})
		if err != nil {
			return err
		}
		limit := closes.Sub(opened)
		elapsed := min(max(now.Sub(opened), 0), limit)
		points := 0
		if correct {
			points = answerScore(elapsed, limit)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO duel_answers (duel_id, idx, user_id, choice, correct, points, elapsed_ms, received_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			id, d.Round, me.UserID, in.Choice, correct, points, elapsed.Milliseconds(), now); err != nil {
			return err
		}
		recorded = true
		if len(got) == 1 { // les deux ont répondu : inutile d'attendre la fin du temps
			err = s.closeRound(ctx, tx, d)
		} else {
			d.Seq++
			_, err = tx.Exec(ctx, `UPDATE duels SET seq=$2 WHERE id=$1`, id, d.Seq)
		}
		if err != nil {
			return err
		}
		return catalog.RecordResult(ctx, tx, qid, correct)
	})
	if err != nil {
		return err
	}
	if recorded {
		s.push(ctx, id)
	}
	return s.reply(w, r, http.StatusOK, id)
}

func (s *Service) forfeit(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		d, err := load(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		p, other := d.player(me.UserID)
		if p == nil {
			return platform.NotFound("duel")
		}
		if d.State.Terminal() {
			return nil
		}
		if other == nil {
			return platform.Conflict("duel_unavailable", "cancel the invitation instead")
		}
		return s.end(ctx, tx, d, Abandoned, other, "forfeit")
	})
	if err != nil {
		return err
	}
	s.push(ctx, id)
	return s.reply(w, r, http.StatusOK, id)
}

func (s *Service) rematch(w http.ResponseWriter, r *http.Request) error {
	id, err := platform.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx, me := r.Context(), platform.Who(r)
	if err := s.Limit(ctx, "invite:"+me.UserID, 10, 5*time.Minute); err != nil {
		return err
	}
	prev, err := load(ctx, s.DB, id, "")
	if err != nil {
		return err
	}
	p, other := prev.player(me.UserID)
	if p == nil || other == nil {
		return platform.NotFound("duel")
	}
	if prev.State != Finished && prev.State != Abandoned {
		return platform.Conflict("duel_unavailable", "the duel is not over")
	}
	if prev.FinishedAt.Before(s.Now().Add(-10 * time.Minute)) {
		return platform.Conflict("rematch_expired", "too late for a rematch")
	}
	var existing string
	var waiting bool
	err = s.DB.QueryRow(ctx, `SELECT id::text, state='WAITING' FROM duels WHERE rematch_of=$1`, id).Scan(&existing, &waiting)
	if err == nil { // l'adversaire a déjà proposé : accepter revient au même
		if !waiting {
			return platform.Conflict("rematch_expired", "this rematch was already played or declined")
		}
		d, err := load(ctx, s.DB, existing, "")
		if err != nil {
			return err
		}
		if *d.CreatedBy == me.UserID {
			return s.reply(w, r, http.StatusOK, existing)
		}
		return s.enter(w, r, existing, false)
	}
	if !store.NoRows(err) {
		return err
	}
	var blocked bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM blocks WHERE (blocker_id=$1 AND blocked_id=$2) OR (blocker_id=$2 AND blocked_id=$1))`, me.UserID, other.UserID).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return platform.Conflict("duel_unavailable", "this player is not available")
	}
	d := s.newInvite(me, prev.Category, &other.UserID, &prev.ID)
	err = store.Tx(ctx, s.DB, func(tx pgx.Tx) error { return s.createInvite(ctx, tx, me, d) })
	if store.Violates(err, "duels_rematch_of_key") {
		return platform.Conflict("rematch_pending", "your opponent just asked for a rematch, try again")
	}
	if err != nil {
		return err
	}
	return s.reply(w, r, http.StatusCreated, d.ID)
}

type HistoryItem struct {
	ID            string    `json:"id"`
	Kind          string    `json:"kind"`
	State         string    `json:"state"`
	Opponent      string    `json:"opponent"`
	Avatar        string    `json:"opponent_avatar"`
	Outcome       string    `json:"outcome"`
	Score         int       `json:"score"`
	OpponentScore int       `json:"opponent_score"`
	RatingDelta   *int      `json:"rating_delta"`
	FinishedAt    time.Time `json:"finished_at"`
}

func (s *Service) history(w http.ResponseWriter, r *http.Request) error {
	pg, me := platform.ReadPage(r), platform.Who(r)
	if pg.Cursor != "" && !platform.ValidID(pg.Cursor) {
		pg.Cursor = ""
	}
	rows, err := s.DB.Query(r.Context(), `SELECT d.id::text, d.kind, d.state, CASE WHEN u.status='deleted' THEN '' ELSE op.username END, op.avatar_key,
		CASE WHEN d.winner_id IS NULL THEN 'draw' WHEN d.winner_id=$1 THEN 'win' ELSE 'loss' END, a.score, b.score, a.rating_delta, d.finished_at
		FROM duel_participants a JOIN duels d ON d.id=a.duel_id JOIN duel_participants b ON b.duel_id=d.id AND b.user_id<>a.user_id
		JOIN profiles op ON op.user_id=b.user_id JOIN users u ON u.id=b.user_id
		WHERE a.user_id=$1 AND d.state IN ('FINISHED','ABANDONED') AND ($2='' OR d.id < nullif($2,'')::uuid) ORDER BY d.id DESC LIMIT $3`, me.UserID, pg.Cursor, pg.Limit+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (h HistoryItem, err error) {
		return h, r.Scan(&h.ID, &h.Kind, &h.State, &h.Opponent, &h.Avatar, &h.Outcome, &h.Score, &h.OpponentScore, &h.RatingDelta, &h.FinishedAt)
	})
	if err != nil {
		return err
	}
	return platform.JSON(w, http.StatusOK, platform.ListOf(items, pg.Limit, func(h HistoryItem) string { return h.ID }))
}
