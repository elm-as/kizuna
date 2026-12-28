package duel

import (
	"testing"
	"time"
)

func TestTransitions(t *testing.T) {
	all := []State{Waiting, Ready, InProgress, RoundCompleted, Finished, Cancelled, Expired, Abandoned, Disputed}
	for _, from := range []State{Cancelled, Expired, Disputed} {
		for _, to := range all {
			if CanMove(from, to) {
				t.Errorf("%s est final mais mène à %s", from, to)
			}
		}
	}
	if CanMove(Waiting, InProgress) || CanMove(InProgress, Finished) || CanMove(Finished, InProgress) {
		t.Error("transition interdite acceptée")
	}
}

func TestElo(t *testing.T) {
	if d := eloDelta(1200, 0, 1200, 1); d != 20 {
		t.Errorf("victoire à égalité : %d", d)
	}
	if up, fav := eloDelta(1200, 50, 1600, 1), eloDelta(1600, 50, 1200, 1); up <= fav {
		t.Errorf("battre plus fort doit rapporter plus : %d, %d", up, fav)
	}
	if d := eloDelta(105, 0, 105, 0); 105+d != minimumRating {
		t.Errorf("le plancher n'est pas respecté : %d", 105+d)
	}
	for r := 800; r < 2400; r += 100 { // hors période provisoire et à K égal, les points se conservent
		if a, b := eloDelta(r, 50, 1200, 1), eloDelta(1200, 50, r, 0); r < 1950 && a+b != 0 {
			t.Errorf("cote %d : %d gagnés, %d perdus", r, a, b)
		}
	}
}

func TestAnswerScore(t *testing.T) {
	l := 12 * time.Second
	if answerScore(0, l) != 150 || answerScore(900*time.Millisecond, l) != 150 || answerScore(l, l) != 100 {
		t.Error("bornes du barème")
	}
	if answerScore(3*time.Second, l) <= answerScore(6*time.Second, l) {
		t.Error("répondre plus vite doit rapporter plus")
	}
}

func TestPairing(t *testing.T) {
	now := time.Now()
	mk := func(id string, rating int, wait time.Duration, cat ...string) ticket {
		tk := ticket{UserID: id, Kind: "ranked", Rating: rating, Since: now.Add(-wait)}
		if len(cat) > 0 {
			tk.Category = &cat[0]
		}
		return tk
	}
	free := func(a, b string) pairInfo { return pairInfo{} }
	if m := pair([]ticket{mk("a", 1000, 0), mk("z", 2000, 0)}, now, free); len(m) != 0 {
		t.Error("débutant apparié à un expert")
	}
	if m := pair([]ticket{mk("a", 1200, 5*time.Second), mk("b", 1290, 0), mk("c", 1210, 0)}, now, free); len(m) != 1 || m[0].b.UserID != "c" {
		t.Errorf("la cote la plus proche doit être préférée : %+v", m)
	}
	if m := pair([]ticket{mk("a", 1200, 0, "shonen"), mk("b", 1200, 0, "seinen")}, now, free); len(m) != 0 {
		t.Error("catégories incompatibles appariées")
	}
	if m := pair([]ticket{mk("a", 1200, 0), mk("b", 1200, 0, "seinen")}, now, free); len(m) != 1 || *m[0].category != "seinen" {
		t.Error("la catégorie demandée par un seul joueur doit être retenue")
	}
	blocked := func(a, b string) pairInfo { return pairInfo{blocked: true} }
	if m := pair([]ticket{mk("a", 1200, time.Hour), mk("b", 1200, time.Hour)}, now, blocked); len(m) != 0 {
		t.Error("deux joueurs qui se bloquent ont été appariés")
	}
	recent := func(a, b string) pairInfo { return pairInfo{lastOpponent: true} }
	if len(pair([]ticket{mk("a", 1200, 5*time.Second), mk("b", 1200, 0)}, now, recent)) != 0 || len(pair([]ticket{mk("a", 1200, 30*time.Second), mk("b", 1200, 0)}, now, recent)) != 1 {
		t.Error("le dernier adversaire doit être évité, puis accepté après 20 s")
	}
}
