// Package duel exécute les affrontements en temps réel, l'appariement et le classement Elo.
package duel

import (
	"math"
	"time"
)

type State string

const (
	Waiting        State = "WAITING"
	Ready          State = "READY"
	InProgress     State = "IN_PROGRESS"
	RoundCompleted State = "ROUND_COMPLETED"
	Finished       State = "FINISHED"
	Cancelled      State = "CANCELLED"
	Expired        State = "EXPIRED"
	Abandoned      State = "ABANDONED"
	Disputed       State = "DISPUTED"
)

// La file d'attente (MATCHMAKING) vit dans matchmaking_tickets : un duel n'existe qu'une fois deux joueurs réunis ou une invitation émise.
var transitions = map[State][]State{
	Waiting:        {Ready, Cancelled, Expired},
	Ready:          {InProgress, Abandoned, Cancelled},
	InProgress:     {RoundCompleted, Abandoned, Cancelled},
	RoundCompleted: {InProgress, Finished, Abandoned, Cancelled},
	Finished:       {Disputed},
	Abandoned:      {Disputed},
}

func CanMove(from, to State) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

func (s State) Terminal() bool {
	return s == Finished || s == Cancelled || s == Expired || s == Abandoned || s == Disputed
}

const (
	rounds        = 7
	roundTime     = 12 * time.Second
	countdown     = 3 * time.Second
	revealTime    = 3500 * time.Millisecond
	submitGrace   = 400 * time.Millisecond
	inviteTTL     = 10 * time.Minute
	ticketTTL     = 2 * time.Minute
	abandonMisses = 3 // manches de suite sans réponse
	idleMisses    = 2 // idem, mais pour les deux joueurs à la fois
	// Au-delà, le serveur a manqué l'échéance (panne) : on annule sans toucher aux cotes.
	outageLimit     = 45 * time.Second
	pairDailyRated  = 3 // duels classés par paire et par 24 h qui comptent
	freeAnswerTime  = time.Second
	answerPoints    = 100
	answerSpeedMax  = 50
	minimumRating   = 100
	defaultMinPicks = 3
)

// answerScore : 100 points, plus 50 au maximum selon la vitesse. La première seconde est gratuite pour gommer l'écart de latence.
func answerScore(elapsed, limit time.Duration) int {
	left := 1 - float64(max(0, elapsed-freeAnswerTime))/float64(limit-freeAnswerTime)
	return answerPoints + int(math.Round(answerSpeedMax*min(max(left, 0), 1)))
}

func kFactor(games, rating int) float64 {
	switch {
	case games < 20:
		return 40
	case rating >= 1950:
		return 16
	default:
		return 24
	}
}

// eloDelta : result vaut 1, 0,5 ou 0.
func eloDelta(rating, games, opponent int, result float64) int {
	expected := 1 / (1 + math.Pow(10, float64(opponent-rating)/400))
	d := int(math.Round(kFactor(games, rating) * (result - expected)))
	return max(d, minimumRating-rating)
}

type ticket struct {
	UserID   string
	Kind     string
	Category *string
	Language string
	Rating   int
	Since    time.Time
}

// window élargit l'écart de cote accepté avec l'attente : 100 points au départ, 600 au bout de 20 s.
func window(wait time.Duration) int { return min(600, 100+int(wait.Seconds()*25)) }

type pairInfo struct{ blocked, overplayed, lastOpponent bool }

type match struct {
	a, b     ticket
	category *string
}

// pair apparie les tickets, du plus ancien au plus récent, avec l'adversaire de cote la plus proche.
func pair(ts []ticket, now time.Time, info func(a, b string) pairInfo) []match {
	used := make([]bool, len(ts))
	var out []match
	for i := range ts {
		if used[i] {
			continue
		}
		best, bestGap := -1, math.MaxInt
		for j := i + 1; j < len(ts); j++ {
			if used[j] || ts[i].Kind != ts[j].Kind {
				continue
			}
			if ts[i].Category != nil && ts[j].Category != nil && *ts[i].Category != *ts[j].Category {
				continue
			}
			gap := ts[i].Rating - ts[j].Rating
			if gap < 0 {
				gap = -gap
			}
			wait := now.Sub(ts[i].Since)
			if gap > window(wait) || gap >= bestGap {
				continue
			}
			p := info(ts[i].UserID, ts[j].UserID)
			if p.blocked || (ts[i].Kind == "ranked" && p.overplayed) || (p.lastOpponent && wait < 20*time.Second) {
				continue
			}
			best, bestGap = j, gap
		}
		if best < 0 {
			continue
		}
		used[i], used[best] = true, true
		c := ts[i].Category
		if c == nil {
			c = ts[best].Category
		}
		out = append(out, match{ts[i], ts[best], c})
	}
	return out
}
