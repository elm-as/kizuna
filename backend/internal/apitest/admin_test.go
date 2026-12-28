package apitest

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"kizuna/backend/api"
)

func sample(prompt string) J {
	tr := func(p string) J {
		return J{"prompt": p, "explanation": "Parce que.", "labels": J{"a": "Un", "b": "Deux"}}
	}
	return J{"format": "multiple_choice", "difficulty": 2, "category": "shonen", "solution": J{"correct": "a"}, "translations": J{"fr": tr(prompt + " (fr)"), "en": tr(prompt)}}
}

func TestQuestionLifecycleAndPermissions(t *testing.T) {
	e := newEnv(t)
	writer, reviewer, player := e.register("Writer"), e.register("Reviewer"), e.register("Player")
	e.grant(writer, "content_manager")
	e.grant(reviewer, "content_reviewer")
	e.wantErr(player.access, "GET", "/admin/questions", nil, 403, "forbidden")
	e.wantErr(player.access, "GET", "/admin/stats", nil, 403, "forbidden")
	id := writer.do("POST", "/admin/questions", sample("How many tails?"), 201)["id"].(string)
	e.wantErr(writer.access, "POST", "/admin/questions", sample("How many  TAILS"), 409, "duplicate_question")
	move := "/admin/questions/" + id + "/transition"
	e.wantErr(writer.access, "POST", move, J{"to": "published"}, 409, "invalid_transition")
	e.wantErr(player.access, "POST", move, J{"to": "review"}, 403, "forbidden")
	writer.do("POST", move, J{"to": "review"}, 204)
	e.wantErr(writer.access, "POST", move, J{"to": "approved"}, 403, "forbidden")
	e.wantErr(writer.access, "PUT", "/admin/questions/"+id, sample("Changed"), 409, "not_editable")
	reviewer.do("POST", move, J{"to": "approved", "note": "ok"}, 204)
	e.wantErr(reviewer.access, "POST", move, J{"to": "published"}, 403, "forbidden")
	writer.do("POST", move, J{"to": "published"}, 204)
	if n := e.scalar(`SELECT count(*) FROM audit_logs WHERE target_id=$1`, id); n != 4 {
		t.Fatalf("%d entrées d'audit", n)
	}
	// Ambiguë : deux options identiques une fois normalisées.
	bad := sample("Ambiguous one?")
	bad["translations"].(J)["fr"].(J)["labels"] = J{"a": "Un", "b": "un !"}
	e.wantErr(writer.access, "POST", "/admin/questions", bad, 422, "validation_failed")
	r := writer.do("POST", "/admin/questions/import", J{"questions": []any{sample("Batch one?"), bad, sample("Batch one?"), J{"nope": 1}}}, 200)
	if len(r["created"].([]any)) != 1 || len(r["errors"].([]any)) != 3 {
		t.Fatalf("import : %v", r)
	}
}

func TestModeration(t *testing.T) {
	e := newEnv(t)
	mod, admin, super, bad := e.register("Modo"), e.register("Patron"), e.register("Fondateur"), e.register("Toxique")
	e.grant(mod, "moderator")
	e.grant(admin, "administrator")
	e.grant(super, "super_admin")
	mod.do("POST", "/reports", J{"target_type": "user", "username": bad.name, "reason": "harassment", "note": "insultes"}, 204)
	rep := mod.do("GET", "/admin/reports", nil, 200)["items"].([]any)[0].(J)
	if rep["target"] != bad.name {
		t.Fatalf("signalement : %v", rep)
	}
	mod.do("POST", "/admin/users/"+bad.id+"/suspend", J{"days": 3, "reason": "harcèlement"}, 204)
	e.wantErr(bad.access, "GET", "/users/me", nil, 403, "account_suspended") // effet immédiat
	e.wantErr("", "POST", "/auth/login", J{"email": bad.email, "password": password}, 403, "account_suspended")
	mod.do("POST", "/admin/reports/"+rep["id"].(string)+"/resolve", J{"status": "resolved", "resolution": "suspendu"}, 204)
	mod.do("POST", "/admin/users/"+bad.id+"/unsuspend", nil, 204)
	bad.do("GET", "/users/me", nil, 200)
	e.wantErr(mod.access, "POST", "/admin/users/"+admin.id+"/suspend", J{"days": 1, "reason": "x"}, 403, "forbidden")
	e.wantErr(admin.access, "PUT", "/admin/users/"+admin.id+"/roles", J{"roles": []string{"super_admin"}}, 403, "forbidden")
	e.wantErr(super.access, "PUT", "/admin/users/"+super.id+"/roles", J{"roles": []string{}}, 409, "self_target")
	super.do("PUT", "/admin/users/"+mod.id+"/roles", J{"roles": []string{"support_agent"}}, 204)
	e.wantErr(mod.access, "GET", "/admin/reports", nil, 403, "forbidden")
	admin.do("GET", "/admin/stats", nil, 200)
	admin.do("GET", "/admin/users?q=toxique", nil, 200)
	admin.do("GET", "/admin/questions/quality", nil, 200)
	admin.do("GET", "/admin/signals", nil, 200)
	if len(admin.do("GET", "/admin/audit", nil, 200)["items"].([]any)) < 4 {
		t.Fatal("journal d'audit incomplet")
	}
	admin.do("PUT", "/admin/settings/home.sections", J{"value": []string{"modes", "daily"}}, 204)
	if s := admin.do("GET", "/home", nil, 200)["sections"].([]any); len(s) != 2 || s[0].(J)["type"] != "modes" {
		t.Fatalf("ordre de l'accueil : %v", s)
	}
	e.wantErr(admin.access, "PUT", "/admin/settings/economy", J{"value": J{"level_base": -1}}, 422, "validation_failed")
}

// Le contrat publié et les routes réelles doivent rester identiques.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	e := newEnv(t)
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(api.Spec, &spec); err != nil {
		t.Fatal(err)
	}
	var doc, code []string
	for p, ops := range spec.Paths {
		for m := range ops {
			if m != "parameters" {
				doc = append(doc, strings.ToUpper(m)+" /api/v1"+p)
			}
		}
	}
	for _, r := range e.app.Router.Routes {
		code = append(code, r.Method+" "+r.Path)
	}
	for _, c := range code {
		if !slices.Contains(doc, c) {
			t.Errorf("route non documentée : %s", c)
		}
	}
	for _, d := range doc {
		if !slices.Contains(code, d) {
			t.Errorf("documentée mais absente : %s", d)
		}
	}
	for _, ref := range regexp.MustCompile(`#/components/schemas/(\w+)`).FindAllStringSubmatch(string(api.Spec), -1) {
		if !strings.Contains(string(api.Spec), "\n    "+ref[1]+":") {
			t.Errorf("schéma manquant : %s", ref[1])
		}
	}
}
