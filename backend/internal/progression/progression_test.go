package progression

import (
	"testing"
	"time"
)

func TestLevels(t *testing.T) {
	e := Economy{LevelBase: 100, LevelExponent: 1.5}
	if e.Level(0) != 1 || e.Level(99) != 1 || e.Level(100) != 2 {
		t.Error("premiers seuils")
	}
	for n := 2; n < 200; n++ {
		if e.Level(e.Threshold(n)) != n || e.Level(e.Threshold(n)-1) != n-1 {
			t.Fatalf("seuil du niveau %d", n)
		}
	}
}

func TestLocalDay(t *testing.T) {
	at := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	if LocalDay(at, "Africa/Abidjan").Day() != 31 || LocalDay(at, "Asia/Tokyo").Day() != 1 || LocalDay(at, "Inconnu/Nulle").Day() != 31 {
		t.Error("jour local")
	}
	if p := Periods(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); p[1] != "2026-W53" || p[2] != "2027-01" {
		t.Errorf("périodes : %v", p)
	}
}
