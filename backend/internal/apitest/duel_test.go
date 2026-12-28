package apitest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"kizuna/backend/internal/catalog"
)

func (e *env) solveDuel(id string, round int) string {
	e.t.Helper()
	var qid string
	var p catalog.Presentation
	if err := e.db.QueryRow(e.ctx, `SELECT question_id::text, presentation FROM duel_rounds WHERE duel_id=$1 AND idx=$2`, id, round).Scan(&qid, &p); err != nil {
		e.t.Fatal(err)
	}
	q, err := catalog.Load(e.ctx, e.db, qid)
	if err != nil {
		e.t.Fatal(err)
	}
	return q.Reveal(p, "fr").Choice
}

func wrong(right string) string {
	if right == "o1" {
		return "o2"
	}
	return "o1"
}

func (e *env) tick(d time.Duration) {
	e.t.Helper()
	e.advance(d)
	if err := e.app.Duels.Tick(e.ctx); err != nil {
		e.t.Fatal(err)
	}
}

// ranked apparie deux joueurs et renvoie l'identifiant du duel.
func (e *env) ranked(a, b *user) string {
	e.t.Helper()
	for _, u := range []*user{a, b} {
		u.do("POST", "/matchmaking", J{"kind": "ranked"}, 202)
	}
	e.advance(25 * time.Second) // dépasse le délai qui évite de retomber sur le même adversaire
	if err := e.app.Duels.Match(e.ctx); err != nil {
		e.t.Fatal(err)
	}
	st := a.do("GET", "/matchmaking", nil, 200)
	if st["status"] != "matched" {
		e.t.Fatalf("pas d'appariement : %v", st)
	}
	return st["duel_id"].(string)
}

// playDuel joue toutes les manches ; a répond toujours juste, b toujours faux.
func (e *env) playDuel(id string, a, b *user) {
	e.t.Helper()
	e.tick(3100 * time.Millisecond)
	for r := 1; ; r++ {
		sol := e.solveDuel(id, r)
		a.do("POST", "/duels/"+id+"/answers", J{"round": r, "choice": sol}, 200)
		v := b.do("POST", "/duels/"+id+"/answers", J{"round": r, "choice": wrong(sol)}, 200)
		if v["state"] != "ROUND_COMPLETED" {
			e.t.Fatalf("manche %d : la manche doit se fermer dès que les deux ont répondu : %v", r, v["state"])
		}
		e.tick(3600 * time.Millisecond)
		if v := a.do("GET", "/duels/"+id, nil, 200); v["state"] == "FINISHED" {
			return
		}
	}
}

func TestRankedDuel(t *testing.T) {
	e := newEnv(t)
	a, b := e.register("Ichigo"), e.register("Byakuya")
	e.wantErr(a.access, "POST", "/matchmaking", J{"kind": "ranked"}, 403, "email_not_verified")
	a.verify()
	b.verify()
	id := e.ranked(a, b)
	e.wantErr(a.access, "POST", "/matchmaking", J{"kind": "casual"}, 409, "already_in_duel")
	e.wantErr(a.access, "POST", "/duels/"+id+"/answers", J{"round": 1, "choice": "o1"}, 409, "round_closed") // compte à rebours
	e.tick(3100 * time.Millisecond)
	sol := e.solveDuel(id, 1)
	va := a.do("POST", "/duels/"+id+"/answers", J{"round": 1, "choice": sol}, 200)
	cur := va["current"].(J)
	if cur["solution"] != nil || cur["explanation"] != "" || num(va["me"].(J)["score"]) != 0 || va["me"].(J)["answered"] != true {
		t.Fatalf("le verdict ne doit pas filtrer avant la fin de la manche : %v", va)
	}
	vb := b.do("GET", "/duels/"+id, nil, 200)
	if op := vb["opponent"].(J); op["answered"] != true || num(op["score"]) != 0 || vb["current"].(J)["opponent_choice"] != nil {
		t.Fatalf("la réponse adverse a fuité : %v", vb)
	}
	a.do("POST", "/duels/"+id+"/answers", J{"round": 1, "choice": wrong(sol)}, 200) // changer d'avis est sans effet
	b.do("POST", "/duels/"+id+"/answers", J{"round": 1, "choice": wrong(sol)}, 200)
	e.tick(3600 * time.Millisecond)
	for r := 2; r <= 7; r++ {
		sol := e.solveDuel(id, r)
		a.do("POST", "/duels/"+id+"/answers", J{"round": r, "choice": sol}, 200)
		b.do("POST", "/duels/"+id+"/answers", J{"round": r, "choice": wrong(sol)}, 200)
		e.tick(3600 * time.Millisecond)
	}
	va, vb = a.do("GET", "/duels/"+id, nil, 200), b.do("GET", "/duels/"+id, nil, 200)
	ra, rb := va["result"].(J), vb["result"].(J)
	if va["state"] != "FINISHED" || ra["outcome"] != "win" || rb["outcome"] != "loss" || num(ra["rating_delta"]) != 20 || num(rb["rating_delta"]) != -20 {
		t.Fatalf("résultat inattendu : %v / %v", ra, rb)
	}
	if num(va["me"].(J)["correct"]) != 7 || num(ra["xp"]) <= num(rb["xp"]) {
		t.Fatalf("score ou XP incohérents : %v", va)
	}
	if h := b.do("GET", "/duels", nil, 200)["items"].([]any); len(h) != 1 || h[0].(J)["outcome"] != "loss" {
		t.Fatalf("historique : %v", h)
	}
	if lb := a.do("GET", "/leaderboards?board=duel", nil, 200)["items"].([]any); lb[0].(J)["username"] != "Ichigo" || num(lb[0].(J)["score"]) != 1220 {
		t.Fatalf("classement des duels : %v", lb)
	}
	third := e.register("Aizen")
	e.wantErr(third.access, "GET", "/duels/"+id, nil, 404, "not_found")
	e.wantErr(third.access, "POST", "/duels/"+id+"/answers", J{"round": 1, "choice": "o1"}, 404, "not_found")
}

func TestRepeatedPairStopsMovingRatings(t *testing.T) {
	e := newEnv(t)
	a, b := e.register("Alpha").verify(), e.register("Bravo").verify()
	var last J
	for i := 0; i < 4; i++ {
		if i < 3 {
			e.playDuel(e.ranked(a, b), a, b)
			continue
		}
		// Au-delà de trois, l'appariement refuse la paire.
		for _, u := range []*user{a, b} {
			u.do("POST", "/matchmaking", J{"kind": "ranked"}, 202)
		}
		e.advance(30 * time.Second)
		_ = e.app.Duels.Match(e.ctx)
		last = a.do("GET", "/matchmaking", nil, 200)
	}
	if last["status"] != "searching" {
		t.Fatalf("la même paire est encore appariée : %v", last)
	}
}

func TestAbandonmentAndInactivity(t *testing.T) {
	e := newEnv(t)
	a, b := e.register("Tanjiro").verify(), e.register("Muzan").verify()
	id := e.ranked(a, b)
	e.tick(3100 * time.Millisecond)
	for r := 1; r <= 3; r++ { // b a disparu
		a.do("POST", "/duels/"+id+"/answers", J{"round": r, "choice": e.solveDuel(id, r)}, 200)
		e.tick(12500 * time.Millisecond)
		if r < 3 {
			e.tick(3600 * time.Millisecond)
		}
	}
	v := a.do("GET", "/duels/"+id, nil, 200)
	if v["state"] != "ABANDONED" || v["result"].(J)["outcome"] != "win" || v["result"].(J)["reason"] != "opponent_left" {
		t.Fatalf("abandon non reconnu : %v", v)
	}
	// Les deux absents : annulation sans effet sur les cotes.
	c, d := e.register("Chrollo").verify(), e.register("Hisoka").verify()
	id = e.ranked(c, d)
	e.tick(3100 * time.Millisecond)
	e.tick(12500 * time.Millisecond)
	e.tick(3600 * time.Millisecond)
	e.tick(12500 * time.Millisecond)
	if v := c.do("GET", "/duels/"+id, nil, 200); v["state"] != "CANCELLED" || v["result"].(J)["rating_delta"] != nil {
		t.Fatalf("double absence : %v", v)
	}
}

func TestServerOutageCancelsWithoutPenalty(t *testing.T) {
	e := newEnv(t)
	a, b := e.register("Senku").verify(), e.register("Tsukasa").verify()
	id := e.ranked(a, b)
	e.tick(3100 * time.Millisecond)
	e.tick(5 * time.Minute) // aucune instance n'a tourné pendant cinq minutes
	if v := a.do("GET", "/duels/"+id, nil, 200); v["state"] != "CANCELLED" || v["result"].(J)["reason"] != "server_interruption" {
		t.Fatalf("reprise après panne : %v", v)
	}
	if n := e.scalar(`SELECT count(*) FROM player_ratings WHERE rating<>1200 OR games>0`); n != 0 {
		t.Fatal("une panne a modifié les cotes")
	}
}

func TestInviteCodeForfeitRematch(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.register("Kaiji"), e.register("Tonegawa"), e.register("Hyodo")
	d := a.do("POST", "/duels", J{"category": "shonen"}, 201)
	code := d["invite_code"].(string)
	e.wantErr(a.access, "POST", "/duels/join", J{"code": code}, 409, "own_duel")
	if v := b.do("POST", "/duels/join", J{"code": strings.ToLower(code)}, 200); v["state"] != "READY" || v["invite_code"] != nil {
		t.Fatalf("rejoindre par code : %v", v)
	}
	e.wantErr(c.access, "POST", "/duels/join", J{"code": code}, 404, "invite_not_found")
	id := d["id"].(string)
	e.tick(3100 * time.Millisecond)
	if v := b.do("POST", "/duels/"+id+"/forfeit", nil, 200); v["state"] != "ABANDONED" || v["result"].(J)["outcome"] != "loss" || v["result"].(J)["rating_delta"] != nil {
		t.Fatalf("forfait : %v", v)
	}
	r := b.do("POST", "/duels/"+id+"/rematch", nil, 201)
	if v := a.do("POST", "/duels/"+id+"/rematch", nil, 200); v["id"] != r["id"] || v["state"] != "READY" {
		t.Fatalf("une revanche demandée des deux côtés doit démarrer : %v", v)
	}
	x := c.do("POST", "/duels", J{}, 201)
	e.tick(11 * time.Minute)
	if v := c.do("GET", "/duels/"+x["id"].(string), nil, 200); v["state"] != "EXPIRED" {
		t.Fatalf("invitation périmée : %v", v["state"])
	}
}

func TestConcurrentMatchmakingCreatesEachDuelOnce(t *testing.T) {
	e := newEnv(t)
	names := []string{"Aaa", "Bbb", "Ccc", "Ddd", "Eee", "Fff", "Ggg", "Hhh"}
	for _, n := range names {
		e.register(n+"player").do("POST", "/matchmaking", J{"kind": "casual"}, 202)
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ { // comme six instances
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := e.app.Duels.Match(e.ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := e.scalar(`SELECT count(*) FROM duels`); n != 4 {
		t.Fatalf("%d duels pour 8 joueurs", n)
	}
	if n := e.scalar(`SELECT count(DISTINCT user_id) FROM duel_participants`); n != 8 {
		t.Fatalf("%d joueurs distincts", n)
	}
}

func (u *user) socket(ctx context.Context) *websocket.Conn {
	u.e.t.Helper()
	c, _, err := websocket.Dial(ctx, strings.Replace(u.e.srv.URL, "http", "ws", 1)+"/api/v1/realtime", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + u.access}}})
	if err != nil {
		u.e.t.Fatal(err)
	}
	c.SetReadLimit(1 << 20)
	return c
}

// Duel joué en temps réel, boucles de fond actives, avec une coupure réseau au milieu.
func TestLiveDuelOverWebSocketWithReconnection(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithTimeout(e.ctx, 75*time.Second)
	defer cancel()
	if _, _, err := websocket.Dial(ctx, strings.Replace(e.srv.URL, "http", "ws", 1)+"/api/v1/realtime", nil); err == nil {
		t.Fatal("connexion acceptée sans jeton")
	}
	a, b := e.register("Saitama"), e.register("Genos")
	e.app.Run(ctx)
	for _, u := range []*user{a, b} {
		u.do("POST", "/matchmaking", J{"kind": "casual"}, 202)
	}
	var wg sync.WaitGroup
	results := make([]J, 2)
	for i, u := range []*user{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := u.socket(ctx)
			defer func() { c.CloseNow() }()
			seq, dropped, answered := 0, false, map[int]bool{}
			for {
				_, raw, err := c.Read(ctx)
				if err != nil {
					t.Errorf("%s : %v", u.name, err)
					return
				}
				var m struct {
					Type string
					Data J
				}
				_ = json.Unmarshal(raw, &m)
				if m.Type != "duel.state" || num(m.Data["seq"]) < seq {
					continue
				}
				seq = num(m.Data["seq"])
				round := num(m.Data["round"])
				switch m.Data["state"] {
				case "IN_PROGRESS":
					if i == 1 && round == 2 && !dropped { // coupure brutale : l'état revient à la reconnexion
						dropped = true
						c.CloseNow()
						c = u.socket(ctx)
						continue
					}
					if !answered[round] {
						answered[round] = true
						id := m.Data["id"].(string)
						ch := e.solveDuel(id, round)
						if i == 1 && round%2 == 0 {
							ch = wrong(ch)
						}
						if st, r := e.try(u.access, "POST", "/duels/"+id+"/answers", J{"round": round, "choice": ch}); st != 200 {
							t.Errorf("%s manche %d : %d %v", u.name, round, st, r)
						}
					}
				case "FINISHED", "ABANDONED", "CANCELLED":
					results[i] = m.Data
					return
				}
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	if results[0]["state"] != "FINISHED" || results[0]["result"].(J)["outcome"] != "win" || results[1]["result"].(J)["outcome"] != "loss" {
		t.Fatalf("issue : %v / %v", results[0]["result"], results[1]["result"])
	}
	if num(results[1]["me"].(J)["correct"]) != 4 {
		t.Fatalf("la reconnexion a fait perdre une manche : %v", results[1]["me"])
	}
}
