package catalog

import "testing"

func TestTextGrading(t *testing.T) {
	q := &Question{Interaction: "text", Translations: map[string]Translation{"fr": {Accepted: []string{"L'Attaque des Titans"}}, "en": {Accepted: []string{"Attack on Titan", "One"}}}}
	for in, want := range map[string]bool{
		"attaque des titans": true, "L’ATTAQUE DES TITANS !": true, "Atack on Titan": true, "l'ataque des titan": true,
		"One": true, "Onee": false, "": false, "Titan": false, "attack on titan junior high": false,
	} {
		if got, err := q.Grade(Presentation{}, "fr", Answer{Text: in}); err != nil || got != want {
			t.Errorf("%q : %v (%v)", in, got, err)
		}
	}
}

func TestMalformedAnswersAreRejected(t *testing.T) {
	q := &Question{Interaction: "ordering", Solution: Solution{Order: []string{"a", "b", "c"}}}
	p := Presentation{Options: []string{"b", "a", "c"}}
	for _, o := range [][]string{nil, {"o1"}, {"o1", "o1", "o2"}, {"o1", "o2", "o9"}, {"a", "b", "c"}} {
		if _, err := q.Grade(p, "en", Answer{Order: o}); err == nil {
			t.Errorf("%v accepté", o)
		}
	}
	if ok, err := q.Grade(p, "en", Answer{Order: []string{"o2", "o1", "o3"}}); !ok || err != nil {
		t.Error("bon ordre refusé")
	}
	for i := 0; i < 200; i++ {
		if ok, _ := q.Grade(q.Present(), "en", Answer{Order: []string{"o1", "o2", "o3"}}); ok {
			t.Fatal("les éléments sont affichés déjà triés")
		}
	}
}
