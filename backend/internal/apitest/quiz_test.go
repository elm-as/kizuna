package apitest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"kizuna/backend/internal/catalog"
)

// solve lit la solution en base : l'API ne la donne jamais avant la réponse.
func (e *env) solve(session string, idx int, lang string) any {
	e.t.Helper()
	var qid string
	var p catalog.Presentation
	if err := e.db.QueryRow(e.ctx, `SELECT question_id::text, presentation FROM quiz_session_questions WHERE session_id=$1 AND idx=$2`, session, idx).Scan(&qid, &p); err != nil {
		e.t.Fatal(err)
	}
	q, err := catalog.Load(context.Background(), e.db, qid)
	if err != nil {
		e.t.Fatal(err)
	}
	return q.Reveal(p, lang)
}

func (u *user) playPerfect(mode string) J { return u.play(mode, func(int) bool { return true }) }

// play joue une partie complète ; right décide si la question i est réussie.
func (u *user) play(mode string, right func(i int) bool) J {
	u.e.t.Helper()
	s := u.do("POST", "/sessions", J{"mode": mode}, 201)
	id := s["id"].(string)
	for i := 0; ; i++ {
		q, ok := s["question"].(J)
		if !ok {
			u.e.t.Fatalf("pas de question : %v", s)
		}
		var ans any
		if right(i) {
			ans = u.e.solve(id, num(q["index"]), "fr")
		}
		r := u.do("POST", "/sessions/"+id+"/answers", J{"index": q["index"], "answer": ans}, 200)
		if r["correct"] != right(i) {
			u.e.t.Fatalf("question %d : correct=%v (%v)", i, r["correct"], q)
		}
		if st := r["session"].(J); st["status"] != "active" {
			return st
		}
		s = u.do("POST", "/sessions/"+id+"/next", nil, 200)
	}
}

func TestQuizCompleteFlow(t *testing.T) {
	e := newEnv(t)
	u := e.register("Conan")
	s := u.playPerfect("classic")
	res := s["result"].(J)
	pr := res["progression"].(J)
	if s["status"] != "completed" || res["perfect"] != true || num(res["correct"]) != 10 || num(res["score"]) <= 0 || num(pr["xp_gained"]) <= 0 {
		t.Fatalf("résultat inattendu : %v", res)
	}
	codes := map[string]bool{}
	for _, a := range pr["achievements"].([]any) {
		codes[a.(J)["code"].(string)] = true
	}
	if !codes["first_quiz"] || !codes["perfect_1"] {
		t.Fatalf("succès attendus absents : %v", codes)
	}
	p := u.do("GET", "/progress", nil, 200)
	if num(p["xp"]) != num(pr["xp_gained"]) || p["streak"].(J)["current"] != 1.0 || num(p["level"]) != num(pr["level"].(J)["level"]) {
		t.Fatalf("progression incohérente : %v / %v", p, pr)
	}
	if n := e.scalar(`SELECT sum(amount) FROM xp_events`); n != num(p["xp"]) {
		t.Fatalf("le journal d'XP (%d) ne correspond pas au total (%v)", n, p["xp"])
	}
	rv := u.do("GET", "/sessions/"+s["id"].(string)+"/review", nil, 200)["items"].([]any)
	if len(rv) != 10 || rv[0].(J)["explanation"] == "" {
		t.Fatal("relecture incomplète")
	}
	lb := u.do("GET", "/leaderboards?board=xp&period=week&scope=country", nil, 200)
	if num(lb["me"].(J)["rank"]) != 1 || num(lb["me"].(J)["score"]) != num(p["xp"]) {
		t.Fatalf("classement inattendu : %v", lb)
	}
	if len(u.do("GET", "/notifications", nil, 200)["items"].([]any)) != 2 || num(u.do("GET", "/home", nil, 200)["unread_notifications"]) != 2 {
		t.Fatal("notifications de succès absentes")
	}
}

func TestQuizNeverLeaksSolution(t *testing.T) {
	e := newEnv(t)
	u, spy := e.register("Kira"), e.register("Near")
	s := u.do("POST", "/sessions", J{"mode": "quick"}, 201)
	id := s["id"].(string)
	q := s["question"].(J)
	for _, k := range []string{"solution", "explanation", "id", "question_id", "accepted"} {
		if _, ok := q[k]; ok {
			t.Fatalf("champ interdit exposé : %s", k)
		}
	}
	e.wantErr(u.access, "GET", "/sessions/"+id+"/review", nil, 409, "session_active")
	e.wantErr(u.access, "POST", "/sessions/"+id+"/answers", J{"index": 3, "answer": J{"choice": "o1"}}, 409, "question_not_open")
	for _, r := range [][2]string{{"GET", ""}, {"POST", "/next"}, {"GET", "/review"}, {"POST", "/abandon"}} {
		e.wantErr(spy.access, r[0], "/sessions/"+id+r[1], nil, 404, "not_found")
	}
}

func TestAnswerIsIdempotentUnderConcurrency(t *testing.T) {
	e := newEnv(t)
	u := e.register("Ayanokoji")
	s := u.do("POST", "/sessions", J{"mode": "quick"}, 201)
	id := s["id"].(string)
	ans := e.solve(id, 0, "fr")
	var wg sync.WaitGroup
	var mu sync.Mutex
	points := map[string]int{}
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, r := e.try(u.access, "POST", "/sessions/"+id+"/answers", J{"index": 0, "answer": ans})
			mu.Lock()
			points[fmt.Sprintf("%d/%v/%v", st, r["correct"], r["points"])]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(points) != 1 {
		t.Fatalf("verdicts divergents : %v", points)
	}
	// Changer d'avis après coup ne change rien.
	r := u.do("POST", "/sessions/"+id+"/answers", J{"index": 0, "answer": nil}, 200)
	if r["correct"] != true || num(r["session"].(J)["answered"]) != 1 {
		t.Fatalf("la réponse a été comptée plusieurs fois : %v", r)
	}
}

func TestServerClockRules(t *testing.T) {
	e := newEnv(t)
	u := e.register("Dio")
	s := u.do("POST", "/sessions", J{"mode": "quick"}, 201)
	id := s["id"].(string)
	e.advance(5 * time.Second)
	again := u.do("POST", "/sessions/"+id+"/next", nil, 200)["question"].(J)
	if num(again["index"]) != 0 || num(again["remaining_ms"]) > 15100 {
		t.Fatalf("redemander la question a relancé le chronomètre : %v", again)
	}
	e.advance(30 * time.Second)
	r := u.do("POST", "/sessions/"+id+"/answers", J{"index": 0, "answer": e.solve(id, 0, "fr")}, 200)
	if r["correct"] != false || r["timed_out"] != true || num(r["points"]) != 0 {
		t.Fatalf("réponse hors délai acceptée : %v", r)
	}
	u.do("POST", "/sessions/"+id+"/next", nil, 200)
	e.advance(time.Minute)
	if s := u.do("POST", "/sessions/"+id+"/next", nil, 200); num(s["answered"]) != 2 || num(s["question"].(J)["index"]) != 2 {
		t.Fatalf("une question ignorée doit compter comme fausse : %v", s)
	}
}

func TestSurvivalAndTimeAttack(t *testing.T) {
	e := newEnv(t)
	u := e.register("Eren")
	if s := u.play("survival", func(i int) bool { return i < 3 }); num(s["answered"]) != 4 || num(s["correct"]) != 3 || num(s["lives"]) != 0 {
		t.Fatalf("survie : %v", s)
	}
	s := u.do("POST", "/sessions", J{"mode": "time_attack"}, 201)
	id := s["id"].(string)
	u.do("POST", "/sessions/"+id+"/answers", J{"index": 0, "answer": e.solve(id, 0, "fr")}, 200)
	e.advance(91 * time.Second)
	if s := u.do("POST", "/sessions/"+id+"/next", nil, 200); s["status"] != "completed" || num(s["correct"]) != 1 {
		t.Fatalf("contre la montre : %v", s)
	}
}

func TestDailyChallengeOnceAndIdentical(t *testing.T) {
	e := newEnv(t)
	a, b := e.register("Gon"), e.register("Killua")
	s := a.do("POST", "/sessions", J{"mode": "daily"}, 201)
	if r := a.do("POST", "/sessions", J{"mode": "daily"}, 200); r["id"] != s["id"] {
		t.Fatal("relancer le défi doit reprendre la même partie")
	}
	b.playPerfect("daily")
	if n := e.scalar(`SELECT count(DISTINCT q) FROM (SELECT array_agg(question_id ORDER BY idx) q FROM quiz_session_questions GROUP BY session_id) t`); n != 1 {
		t.Fatal("les deux joueurs n'ont pas les mêmes questions")
	}
	e.wantErr(b.access, "POST", "/sessions", J{"mode": "daily"}, 409, "challenge_already_played")
}

func TestStreakAcrossDays(t *testing.T) {
	e := newEnv(t)
	u := e.register("Asta")
	streak := func() int { return num(u.do("GET", "/progress", nil, 200)["streak"].(J)["current"]) }
	relog := func() {
		u.access = e.call("", "POST", "/auth/login", J{"email": u.email, "password": password}, 200)["tokens"].(J)["access_token"].(string)
	}
	u.playPerfect("quick")
	u.playPerfect("quick")
	if streak() != 1 {
		t.Fatal("deux parties le même jour ne comptent qu'une fois")
	}
	e.advance(24 * time.Hour)
	relog()
	u.playPerfect("quick")
	if streak() != 2 {
		t.Fatal("jour suivant non compté")
	}
	e.advance(48 * time.Hour)
	relog()
	if streak() != 0 {
		t.Fatal("un jour manqué doit rompre la série")
	}
}

func TestDailyXPCap(t *testing.T) {
	e := newEnv(t)
	u := e.register("Farmer")
	if _, err := e.db.Exec(e.ctx, `UPDATE settings SET value=jsonb_set(value,'{daily_quiz_xp_cap}','100')`+` WHERE key='economy'`); err != nil {
		t.Fatal(err)
	}
	u.playPerfect("classic")
	if r := u.playPerfect("classic")["result"].(J); r["xp_capped"] != true {
		t.Fatalf("plafond ignoré : %v", r)
	}
	if n := e.scalar(`SELECT sum(amount) FROM xp_events WHERE source='quiz'`); n != 100 {
		t.Fatalf("%d XP de quiz accordés pour un plafond de 100", n)
	}
}

// Chaque format du catalogue doit être jouable de bout en bout, juste et faux.
func TestEveryPublishedQuestionIsGradable(t *testing.T) {
	e := newEnv(t)
	rows, err := e.db.Query(e.ctx, `SELECT id::text FROM questions WHERE status='published'`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	kinds := map[string]int{}
	for _, id := range ids {
		q, err := catalog.Load(e.ctx, e.db, id)
		if err != nil {
			t.Fatal(err)
		}
		if f := q.Validate(true); len(f) > 0 {
			t.Errorf("%s : %v", q.Translations["en"].Prompt, f)
		}
		for _, lang := range []string{"fr", "en"} {
			p := q.Present()
			if ok, err := q.Grade(p, lang, q.Reveal(p, lang)); err != nil || !ok {
				t.Errorf("%s [%s] : la solution n'est pas acceptée (%v)", q.Translations["en"].Prompt, lang, err)
			}
			for _, o := range q.View(p, lang, 0).Options {
				if o.Label == "" {
					t.Errorf("%s [%s] : option sans texte", q.Translations["en"].Prompt, lang)
				}
			}
		}
		kinds[q.Interaction]++
	}
	if len(kinds) != 5 {
		t.Fatalf("interactions couvertes : %v", kinds)
	}
}

func TestHints(t *testing.T) {
	e := newEnv(t)
	u := e.register("Shikamaru")
	// Restreint le catalogue aux questions à indices pour en tirer une à coup sûr.
	if _, err := e.db.Exec(e.ctx, `UPDATE questions SET status='archived' WHERE format<>'progressive_hints'`); err != nil {
		t.Fatal(err)
	}
	s := u.do("POST", "/sessions", J{"mode": "quick"}, 201)
	path := "/sessions/" + s["id"].(string) + "/hints"
	q := s["question"].(J)
	if len(q["hints"].([]any)) != 1 || num(q["hints_total"]) != 3 {
		t.Fatalf("le premier indice est offert : %v", q)
	}
	for i := 0; i < 2; i++ { // le renvoi ne consomme pas un second indice
		if h := u.do("POST", path, J{"index": 0, "known": 1}, 200)["question"].(J); len(h["hints"].([]any)) != 2 || num(h["max_points"]) >= num(q["max_points"]) {
			t.Fatalf("indice : %v", h)
		}
	}
	u.do("POST", path, J{"index": 0, "known": 2}, 200)
	e.wantErr(u.access, "POST", path, J{"index": 0, "known": 3}, 409, "no_more_hints")
}
