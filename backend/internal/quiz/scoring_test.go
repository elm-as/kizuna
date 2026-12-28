package quiz

import (
	"testing"
	"time"
)

func TestPoints(t *testing.T) {
	l := 20 * time.Second
	if Points(1, 0, l, 0, 0) != 150 || Points(1, l, l, 0, 0) != 100 || Points(5, 0, l, 0, 0) != 750 {
		t.Error("bornes du barème")
	}
	if Points(1, l, l, 10, 0) != 150 || Points(1, l, l, 99, 0) != 150 {
		t.Error("l'enchaînement est plafonné à +50 %")
	}
	if Points(1, l, l, 0, 1) != 75 || Points(1, l, l, 0, 9) != 25 {
		t.Error("indices")
	}
	if Points(1, time.Hour, l, 0, 0) != 100 || Points(1, -time.Hour, l, 0, 0) != 150 {
		t.Error("une durée aberrante doit rester bornée")
	}
}
