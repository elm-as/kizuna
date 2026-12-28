// Package quiz exécute les parties solo. Le serveur choisit, minute, corrige et note.
package quiz

import "time"

var basePoints = [5]int{100, 150, 200, 300, 500}

// La première seconde ne coûte rien : elle absorbe la latence du réseau, pour
// qu'une mauvaise connexion ne vaille pas moins de points.
const freeTime = time.Second

func Base(difficulty int) int { return basePoints[min(max(difficulty, 1), 5)-1] }

// Points d'une bonne réponse : base, jusqu'à +50 % de vitesse, jusqu'à +50 %
// d'enchaînement, moins 25 % par indice demandé.
func Points(difficulty int, elapsed, limit time.Duration, combo, hints int) int {
	base := float64(Base(difficulty))
	speed := 0.0
	if limit > freeTime {
		speed = 1 - float64(max(0, elapsed-freeTime))/float64(limit-freeTime)
		speed = min(max(speed, 0), 1)
	}
	p := base * (1 + 0.5*speed) * (1 + 0.05*float64(min(combo, 10)))
	return int(p * max(0.25, 1-0.25*float64(hints)))
}
