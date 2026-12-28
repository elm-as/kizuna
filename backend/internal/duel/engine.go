package duel

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"kizuna/backend/internal/catalog"
	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/progression"
	"kizuna/backend/internal/realtime"
	"kizuna/backend/internal/store"
)

type Service struct {
	*platform.Core
	Progress *progression.Service
}

type duel struct {
	ID         string
	Kind       string
	Category   *string
	State      State
	Round      int
	Total      int
	RoundMS    int
	Seq        int64
	NextAt     *time.Time
	InviteCode *string
	InvitedID  *string
	CreatedBy  *string
	RematchOf  *string
	WinnerID   *string
	EndReason  *string
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
	Players    []*player // ordre des places
}

type player struct {
	UserID, Language    string
	Score, Correct      int
	TotalMS, Missed     int
	RatingBefore, Delta *int
	XP                  int
}

const duelColumns = `id, kind, category_id, state, round, total_rounds, round_ms, seq, next_at, invite_code, invited_id::text, created_by::text, rematch_of::text, winner_id::text, end_reason, created_at, started_at, finished_at`

func load(ctx context.Context, q store.Querier, id, lock string) (*duel, error) {
	var d duel
	err := q.QueryRow(ctx, `SELECT `+duelColumns+` FROM duels WHERE id=$1 `+lock, id).Scan(&d.ID, &d.Kind, &d.Category, &d.State, &d.Round, &d.Total, &d.RoundMS, &d.Seq,
		&d.NextAt, &d.InviteCode, &d.InvitedID, &d.CreatedBy, &d.RematchOf, &d.WinnerID, &d.EndReason, &d.CreatedAt, &d.StartedAt, &d.FinishedAt)
	if store.NoRows(err) {
		return nil, platform.NotFound("duel")
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT user_id, language, score, correct, total_ms, missed_in_row, rating_before, rating_delta, xp FROM duel_participants WHERE duel_id=$1 ORDER BY slot`, id)
	if err != nil {
		return nil, err
	}
	d.Players, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (*player, error) {
		var p player
		return &p, r.Scan(&p.UserID, &p.Language, &p.Score, &p.Correct, &p.TotalMS, &p.Missed, &p.RatingBefore, &p.Delta, &p.XP)
	})
	return &d, err
}

func (d *duel) player(userID string) (me, other *player) {
	for _, p := range d.Players {
		if p.UserID == userID {
			me = p
		} else {
			other = p
		}
	}
	return
}

// move est l'unique façon de changer d'état : elle refuse toute transition absente de la table et avance le numéro de séquence.
func (s *Service) move(ctx context.Context, q store.Querier, d *duel, to State, next *time.Time) error {
	if !CanMove(d.State, to) {
		return platform.Conflict("invalid_duel_state", "cannot go from "+string(d.State)+" to "+string(to))
	}
	d.State, d.NextAt = to, next
	d.Seq++
	if to.Terminal() && d.FinishedAt == nil {
		now := s.Now()
		d.FinishedAt = &now
	}
	_, err := q.Exec(ctx, `UPDATE duels SET state=$2, round=$3, seq=$4, next_at=$5, winner_id=$6, end_reason=$7, started_at=$8, finished_at=$9 WHERE id=$1`,
		d.ID, d.State, d.Round, d.Seq, d.NextAt, d.WinnerID, d.EndReason, d.StartedAt, d.FinishedAt)
	return err
}

// reserve verrouille les joueurs (toujours dans le même ordre) et vérifie qu'aucun n'est déjà en duel.
func (s *Service) reserve(ctx context.Context, tx pgx.Tx, except string, users ...string) error {
	users = slices.Clone(users)
	slices.Sort(users)
	if _, err := tx.Exec(ctx, `SELECT 1 FROM player_ratings WHERE user_id = ANY($1::uuid[]) ORDER BY user_id FOR UPDATE`, users); err != nil {
		return err
	}
	var busy string
	err := tx.QueryRow(ctx, `SELECT d.id::text FROM duels d JOIN duel_participants p ON p.duel_id=d.id
		WHERE p.user_id = ANY($1::uuid[]) AND d.state IN ('READY','IN_PROGRESS','ROUND_COMPLETED') AND d.id::text <> $2 LIMIT 1`, users, except).Scan(&busy)
	if err == nil {
		return platform.Conflict("already_in_duel", "a duel is already in progress")
	}
	if !store.NoRows(err) {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM matchmaking_tickets WHERE user_id = ANY($1::uuid[])`, users)
	return err
}

// prepare choisit les questions et lance le compte à rebours. Les deux joueurs reçoivent
// les mêmes questions dans le même ordre d'options, chacun dans sa langue.
func (s *Service) prepare(ctx context.Context, tx pgx.Tx, d *duel) error {
	var ids []string
	for _, p := range d.Players {
		ids = append(ids, p.UserID)
	}
	var avg int
	if err := tx.QueryRow(ctx, `SELECT avg(rating)::int FROM player_ratings WHERE user_id = ANY($1::uuid[])`, ids).Scan(&avg); err != nil {
		return err
	}
	pick := catalog.Pick{N: d.Total, Category: d.Category, Interactions: []string{"choice", "boolean"}, UserIDs: ids}
	switch { // des questions à la portée des deux joueurs
	case avg < 1250:
		pick.Max = 3
	case avg < 1550:
		pick.Max = 4
	}
	qs, err := catalog.Select(ctx, tx, pick)
	if err != nil {
		return err
	}
	if len(qs) < defaultMinPicks {
		return platform.Conflict("not_enough_questions", "not enough questions in this category")
	}
	d.Total = len(qs)
	for i, id := range qs {
		q, err := catalog.Load(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO duel_rounds (duel_id, idx, question_id, presentation) VALUES ($1,$2,$3,$4)`, d.ID, i+1, id, q.Present()); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE duels SET total_rounds=$2 WHERE id=$1`, d.ID, d.Total); err != nil {
		return err
	}
	if d.Kind == "ranked" {
		if _, err := tx.Exec(ctx, `UPDATE duel_participants p SET rating_before=r.rating FROM player_ratings r WHERE r.user_id=p.user_id AND p.duel_id=$1`, d.ID); err != nil {
			return err
		}
	}
	now := s.Now()
	next := now.Add(countdown)
	d.StartedAt = &now
	return s.move(ctx, tx, d, Ready, &next)
}

func (s *Service) insert(ctx context.Context, tx pgx.Tx, d *duel) error {
	_, err := tx.Exec(ctx, `INSERT INTO duels (id, kind, category_id, state, total_rounds, round_ms, next_at, invite_code, invited_id, created_by, rematch_of, created_at)
		VALUES ($1,$2,$3,'WAITING',$4,$5,$6,$7,$8,$9,$10,$11)`, d.ID, d.Kind, d.Category, d.Total, d.RoundMS, d.NextAt, d.InviteCode, d.InvitedID, d.CreatedBy, d.RematchOf, d.CreatedAt)
	for i, p := range d.Players {
		if err != nil {
			return err
		}
		err = s.join(ctx, tx, d.ID, i+1, p)
	}
	return err
}

func (s *Service) join(ctx context.Context, tx pgx.Tx, id string, slot int, p *player) error {
	_, err := tx.Exec(ctx, `INSERT INTO duel_participants (duel_id, user_id, slot, language) VALUES ($1,$2,$3,$4)`, id, p.UserID, slot, p.Language)
	return err
}

func (s *Service) openRound(ctx context.Context, tx pgx.Tx, d *duel) error {
	d.Round++
	now := s.Now()
	closes := now.Add(time.Duration(d.RoundMS) * time.Millisecond)
	if _, err := tx.Exec(ctx, `UPDATE duel_rounds SET opened_at=$3, closes_at=$4 WHERE duel_id=$1 AND idx=$2`, d.ID, d.Round, now, closes); err != nil {
		return err
	}
	next := closes.Add(submitGrace)
	return s.move(ctx, tx, d, InProgress, &next)
}

type answerRow struct {
	UserID, Choice string
	Correct        bool
	Points, MS     int
}

func answers(ctx context.Context, q store.Querier, id string, idx int) (map[string]answerRow, error) {
	rows, err := q.Query(ctx, `SELECT user_id, choice, correct, points, elapsed_ms FROM duel_answers WHERE duel_id=$1 AND idx=$2`, id, idx)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (a answerRow, err error) {
		return a, r.Scan(&a.UserID, &a.Choice, &a.Correct, &a.Points, &a.MS)
	})
	out := map[string]answerRow{}
	for _, a := range list {
		out[a.UserID] = a
	}
	return out, err
}

// closeRound ajoute les points de la manche. Ils ne sont pas visibles avant, pour ne pas révéler si l'adversaire a eu juste.
func (s *Service) closeRound(ctx context.Context, tx pgx.Tx, d *duel) error {
	got, err := answers(ctx, tx, d.ID, d.Round)
	if err != nil {
		return err
	}
	for _, p := range d.Players {
		if a, ok := got[p.UserID]; ok {
			p.Missed = 0
			p.Score += a.Points
			p.TotalMS += a.MS
			if a.Correct {
				p.Correct++
			}
		} else {
			p.Missed++
			p.TotalMS += d.RoundMS
		}
		if _, err := tx.Exec(ctx, `UPDATE duel_participants SET score=$3, correct=$4, total_ms=$5, missed_in_row=$6 WHERE duel_id=$1 AND user_id=$2`,
			d.ID, p.UserID, p.Score, p.Correct, p.TotalMS, p.Missed); err != nil {
			return err
		}
	}
	a, b := d.Players[0], d.Players[1]
	switch {
	case a.Missed >= idleMisses && b.Missed >= idleMisses:
		return s.end(ctx, tx, d, Cancelled, nil, "both_inactive")
	case a.Missed >= abandonMisses:
		return s.end(ctx, tx, d, Abandoned, b, "opponent_left")
	case b.Missed >= abandonMisses:
		return s.end(ctx, tx, d, Abandoned, a, "opponent_left")
	}
	next := s.Now().Add(revealTime)
	return s.move(ctx, tx, d, RoundCompleted, &next)
}

func (s *Service) complete(ctx context.Context, tx pgx.Tx, d *duel) error {
	a, b := d.Players[0], d.Players[1]
	switch {
	case a.Score > b.Score:
		return s.end(ctx, tx, d, Finished, a, "score")
	case b.Score > a.Score:
		return s.end(ctx, tx, d, Finished, b, "score")
	}
	return s.end(ctx, tx, d, Finished, nil, "draw")
}

// end clôt le duel : cotes, XP et statistiques, dans la même transaction que le changement d'état.
func (s *Service) end(ctx context.Context, tx pgx.Tx, d *duel, to State, winner *player, reason string) error {
	d.EndReason = &reason
	if winner != nil {
		d.WinnerID = &winner.UserID
	}
	if to == Finished || to == Abandoned {
		if err := s.reward(ctx, tx, d, winner); err != nil {
			return err
		}
	}
	return s.move(ctx, tx, d, to, nil)
}

func (s *Service) reward(ctx context.Context, tx pgx.Tx, d *duel, winner *player) error {
	eco, err := progression.LoadEconomy(ctx, tx)
	if err != nil {
		return err
	}
	now := s.Now()
	players := slices.Clone(d.Players)
	slices.SortFunc(players, func(a, b *player) int { return map[bool]int{true: -1, false: 1}[a.UserID < b.UserID] })

	type stat struct{ rating, games, streak, best int }
	stats := map[string]stat{}
	for _, p := range players {
		var st stat
		if err := tx.QueryRow(ctx, `SELECT rating, games, win_streak, best_win_streak FROM player_ratings WHERE user_id=$1 FOR UPDATE`, p.UserID).Scan(&st.rating, &st.games, &st.streak, &st.best); err != nil {
			return err
		}
		stats[p.UserID] = st
	}
	rated := d.Kind == "ranked"
	if rated {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM duels d JOIN duel_participants a ON a.duel_id=d.id AND a.user_id=$1 JOIN duel_participants b ON b.duel_id=d.id AND b.user_id=$2
			WHERE d.kind='ranked' AND d.state IN ('FINISHED','ABANDONED') AND d.finished_at > $3`, players[0].UserID, players[1].UserID, now.Add(-24*time.Hour)).Scan(&n); err != nil {
			return err
		}
		if n >= pairDailyRated { // la même paire en boucle ne fait plus bouger les cotes
			rated = false
			for _, p := range players {
				if _, err := tx.Exec(ctx, `INSERT INTO security_signals (user_id, kind, data, created_at) VALUES ($1,'repeated_pair',jsonb_build_object('duel',$2::text,'count',$3::int),$4)`, p.UserID, d.ID, n+1, now); err != nil {
					return err
				}
			}
		}
	}
	for i, p := range players {
		opp := players[1-i]
		result, xp := 0.5, eco.DuelDrawXP
		if winner != nil {
			result, xp = 0, eco.DuelLossXP
			if winner == p {
				result, xp = 1, eco.DuelWinXP
			}
		}
		st := stats[p.UserID]
		delta := 0
		if rated {
			delta = eloDelta(st.rating, st.games, stats[opp.UserID].rating, result)
			streak := 0
			if result == 1 {
				streak = st.streak + 1
			}
			st.best = max(st.best, streak)
			if _, err := tx.Exec(ctx, `UPDATE player_ratings SET rating=$2, peak=greatest(peak,$2), games=games+1, wins=wins+$3, losses=losses+$4, draws=draws+$5, win_streak=$6, best_win_streak=$7 WHERE user_id=$1`,
				p.UserID, st.rating+delta, b2i(result == 1), b2i(result == 0), b2i(result == 0.5), streak, st.best); err != nil {
				return err
			}
		}
		if d.Kind == "ranked" {
			p.Delta = &delta
		}
		if d.Kind == "friend" {
			xp /= 2
		}
		var today int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM xp_events WHERE user_id=$1 AND source='duel' AND amount>0 AND created_at >= $2`, p.UserID, now.UTC().Truncate(24*time.Hour)).Scan(&today); err != nil {
			return err
		}
		if p.Correct == 0 || today >= eco.DuelDailyXPGames {
			xp = 0
		}
		add := map[string]int64{"duels_played": 1}
		if result == 1 {
			add["duel_wins"] = 1
		}
		out, err := s.Progress.Apply(ctx, tx, p.UserID, progression.Grant{Source: "duel", SourceID: d.ID, XP: xp, Add: add, Max: map[string]int64{"duel_best_win_streak": int64(st.best)}})
		if err != nil {
			return err
		}
		p.XP = out.XPGained
		if _, err := tx.Exec(ctx, `UPDATE duel_participants SET rating_delta=$3, xp=$4 WHERE duel_id=$1 AND user_id=$2`, d.ID, p.UserID, p.Delta, p.XP); err != nil {
			return err
		}
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// advance fait passer un duel échu à l'étape suivante.
func (s *Service) advance(ctx context.Context, id string) error {
	changed := false
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		changed = false
		// SKIP LOCKED : une autre instance s'en occupe déjà, ou une réponse est en cours d'enregistrement.
		d, err := load(ctx, tx, id, `FOR UPDATE SKIP LOCKED`)
		if err != nil {
			var pe *platform.Error
			if asError(err, &pe) {
				return nil
			}
			return err
		}
		now := s.Now()
		if d.NextAt == nil || d.NextAt.After(now) {
			return nil
		}
		changed = true
		if d.State != Waiting && now.Sub(*d.NextAt) > outageLimit {
			return s.end(ctx, tx, d, Cancelled, nil, "server_interruption")
		}
		switch d.State {
		case Waiting:
			return s.end(ctx, tx, d, Expired, nil, "invitation_expired")
		case Ready:
			return s.openRound(ctx, tx, d)
		case InProgress:
			return s.closeRound(ctx, tx, d)
		case RoundCompleted:
			if d.Round >= d.Total {
				return s.complete(ctx, tx, d)
			}
			return s.openRound(ctx, tx, d)
		}
		return nil
	})
	if err == nil && changed {
		s.push(ctx, id)
	}
	return err
}

// Tick traite les échéances. Chaque instance l'exécute ; aucune n'est propriétaire d'un duel, donc aucune n'est indispensable.
func (s *Service) Tick(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT id::text FROM duels WHERE next_at <= $1 ORDER BY next_at LIMIT 100`, s.Now())
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, id := range ids {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			if err := s.advance(ctx, id); err != nil && ctx.Err() == nil {
				s.Log.Error("duel bloqué", "duel", id, "err", err)
			}
		}()
	}
	wg.Wait()
	return nil
}

// push envoie à chaque joueur un instantané complet. Perdre, doubler ou inverser un message est sans effet : le client garde le seq le plus grand.
func (s *Service) push(ctx context.Context, id string) {
	d, err := load(ctx, s.DB, id, "")
	if err != nil {
		s.Log.Error("instantané impossible", "duel", id, "err", err)
		return
	}
	for _, p := range d.Players {
		v, err := s.view(ctx, d, p.UserID)
		if err != nil {
			s.Log.Error("instantané impossible", "duel", id, "err", err)
			return
		}
		realtime.Send(ctx, s.Bus, p.UserID, realtime.Message{Type: "duel.state", Data: v})
	}
}

// Match apparie la file. Un verrou consultatif garantit qu'une seule instance le fait à la fois.
func (s *Service) Match(ctx context.Context) error {
	now := s.Now()
	var created []string
	var expired []string
	err := store.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		created, expired = nil, nil
		var mine bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(727002)`).Scan(&mine); err != nil || !mine {
			return err
		}
		rows, err := tx.Query(ctx, `DELETE FROM matchmaking_tickets WHERE expires_at < $1 RETURNING user_id::text`, now)
		if err != nil {
			return err
		}
		if expired, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT user_id::text, kind, category_id, language, rating, enqueued_at FROM matchmaking_tickets ORDER BY enqueued_at LIMIT 500`)
		if err != nil {
			return err
		}
		ts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (t ticket, err error) {
			return t, r.Scan(&t.UserID, &t.Kind, &t.Category, &t.Language, &t.Rating, &t.Since)
		})
		if err != nil || len(ts) < 2 {
			return err
		}
		info, err := s.pairInfo(ctx, tx, ts, now)
		if err != nil {
			return err
		}
		for _, m := range pair(ts, now, info) {
			d := &duel{ID: platform.NewID(), Kind: m.a.Kind, Category: m.category, State: Waiting, Total: rounds, RoundMS: int(roundTime.Milliseconds()), Seq: 1, CreatedAt: now,
				Players: []*player{{UserID: m.a.UserID, Language: m.a.Language}, {UserID: m.b.UserID, Language: m.b.Language}}}
			// Sous-transaction : une paire impossible ne doit pas annuler les autres.
			err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
				if err := s.reserve(ctx, tx, "", m.a.UserID, m.b.UserID); err != nil {
					return err
				}
				if err := s.insert(ctx, tx, d); err != nil {
					return err
				}
				return s.prepare(ctx, tx, d)
			})
			var pe *platform.Error
			if asError(err, &pe) {
				if _, err := tx.Exec(ctx, `DELETE FROM matchmaking_tickets WHERE user_id = ANY($1::uuid[])`, []string{m.a.UserID, m.b.UserID}); err != nil {
					return err
				}
				expired = append(expired, m.a.UserID, m.b.UserID)
				continue
			}
			if err != nil {
				return err
			}
			created = append(created, d.ID)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, u := range expired {
		realtime.Send(ctx, s.Bus, u, realtime.Message{Type: "matchmaking.ended", Data: map[string]any{"reason": "no_opponent"}})
	}
	for _, id := range created {
		s.push(ctx, id)
	}
	return nil
}

func (s *Service) pairInfo(ctx context.Context, tx pgx.Tx, ts []ticket, now time.Time) (func(a, b string) pairInfo, error) {
	ids := make([]string, len(ts))
	for i, t := range ts {
		ids[i] = t.UserID
	}
	key := func(a, b string) string {
		if a > b {
			a, b = b, a
		}
		return a + b
	}
	m := map[string]pairInfo{}
	rows, err := tx.Query(ctx, `SELECT blocker_id::text, blocked_id::text, true, 0, false FROM blocks WHERE blocker_id = ANY($1::uuid[]) AND blocked_id = ANY($1::uuid[])
		UNION ALL
		SELECT a.user_id::text, b.user_id::text, false, count(*) FILTER (WHERE d.kind='ranked')::int, max(d.finished_at) > $3
		FROM duels d JOIN duel_participants a ON a.duel_id=d.id JOIN duel_participants b ON b.duel_id=d.id AND a.user_id < b.user_id
		WHERE d.finished_at > $2 AND a.user_id = ANY($1::uuid[]) AND b.user_id = ANY($1::uuid[]) AND d.state IN ('FINISHED','ABANDONED') GROUP BY 1,2`,
		ids, now.Add(-24*time.Hour), now.Add(-10*time.Minute))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b string
		var blocked, recent bool
		var n int
		if err := rows.Scan(&a, &b, &blocked, &n, &recent); err != nil {
			return nil, err
		}
		p := m[key(a, b)]
		m[key(a, b)] = pairInfo{p.blocked || blocked, p.overplayed || n >= pairDailyRated, p.lastOpponent || recent}
	}
	return func(a, b string) pairInfo { return m[key(a, b)] }, rows.Err()
}
