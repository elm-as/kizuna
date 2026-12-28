package apitest

import (
	"strings"
	"testing"
	"time"
)

func TestRegistrationRules(t *testing.T) {
	e := newEnv(t)
	e.register("Nakama")
	reg := func(email, name, pw string) J { return J{"email": email, "username": name, "password": pw} }
	e.wantErr("", "POST", "/auth/register", reg("NAKAMA@example.test", "Autre", password), 409, "email_taken")
	e.wantErr("", "POST", "/auth/register", reg("b@example.test", "N4k_ama", password), 409, "username_taken") // sosie
	e.wantErr("", "POST", "/auth/register", reg("b@example.test", "Adm1n", password), 422, "validation_failed")
	e.wantErr("", "POST", "/auth/register", reg("b@example.test", "Valide", "court"), 422, "validation_failed")
	e.wantErr("", "POST", "/auth/register", reg("pas-une-adresse", "Valide", password), 422, "validation_failed")
	e.wantErr("", "POST", "/auth/register", J{"email": "b@example.test", "xp": 99999}, 400, "malformed_body")
}

func TestLoginAndLogout(t *testing.T) {
	e := newEnv(t)
	u := e.register("Luffy")
	e.wantErr("", "POST", "/auth/login", J{"email": u.email, "password": "mauvais mot de passe"}, 401, "invalid_credentials")
	e.wantErr("", "POST", "/auth/login", J{"email": "inconnu@example.test", "password": password}, 401, "invalid_credentials")
	tk := e.call("", "POST", "/auth/login", J{"email": strings.ToUpper(u.email), "password": password, "platform": "ios"}, 200)["tokens"].(J)
	e.call(tk["access_token"].(string), "POST", "/auth/logout", nil, 204)
	e.wantErr(tk["access_token"].(string), "GET", "/users/me", nil, 401, "unauthorized")
	u.do("GET", "/users/me", nil, 200) // l'autre appareil reste connecté
	e.advance(16 * time.Minute)
	e.wantErr(u.access, "GET", "/users/me", nil, 401, "unauthorized")
}

func TestRefreshRotationAndTheft(t *testing.T) {
	e := newEnv(t)
	u := e.register("Robin")
	first := u.refresh
	second := e.call("", "POST", "/auth/refresh", J{"refresh_token": first}, 200)
	e.call("", "POST", "/auth/refresh", J{"refresh_token": first}, 200) // réponse perdue, renvoi immédiat
	e.advance(time.Minute)
	e.wantErr("", "POST", "/auth/refresh", J{"refresh_token": first}, 401, "invalid_refresh_token")
	// La réutilisation tardive coupe toute la session, jeton récent compris.
	e.wantErr("", "POST", "/auth/refresh", J{"refresh_token": second["refresh_token"]}, 401, "invalid_refresh_token")
	e.wantErr(second["access_token"].(string), "GET", "/users/me", nil, 401, "unauthorized")
}

func TestEmailVerificationAndReset(t *testing.T) {
	e := newEnv(t)
	u := e.register("Nami")
	e.wantErr(u.access, "POST", "/auth/verify-email", J{"code": "AAAA-AAAA"}, 400, "invalid_code")
	code := e.code(u.email)
	u.do("POST", "/auth/verify-email", J{"code": strings.ToLower(code)}, 204)
	e.wantErr(u.access, "POST", "/auth/verify-email", J{"code": code}, 400, "invalid_code")
	if u.do("GET", "/users/me", nil, 200)["email_verified"] != true {
		t.Fatal("adresse non vérifiée")
	}
	e.call("", "POST", "/auth/password/forgot", J{"email": "personne@example.test"}, 204) // ne révèle rien
	e.call("", "POST", "/auth/password/forgot", J{"email": u.email}, 204)
	var reset string
	for i := 0; i < 100 && (reset == "" || reset == code); i++ {
		time.Sleep(10 * time.Millisecond)
		reset = e.code(u.email)
	}
	e.call("", "POST", "/auth/password/reset", J{"email": u.email, "code": reset, "new_password": "un nouveau secret"}, 204)
	e.wantErr(u.access, "GET", "/users/me", nil, 401, "unauthorized") // toutes les sessions tombent
	e.wantErr("", "POST", "/auth/login", J{"email": u.email, "password": password}, 401, "invalid_credentials")
	e.call("", "POST", "/auth/login", J{"email": u.email, "password": "un nouveau secret"}, 200)
}

func TestLoginRateLimit(t *testing.T) {
	e := newEnv(t)
	u := e.register("Usopp")
	for i := 0; i < 10; i++ {
		e.call("", "POST", "/auth/login", J{"email": u.email, "password": "essai numéro x"}, 401)
	}
	e.wantErr("", "POST", "/auth/login", J{"email": u.email, "password": password}, 429, "rate_limited")
}

func TestProfilePrivacyAndSettings(t *testing.T) {
	e := newEnv(t)
	a, b := e.register("Zoro"), e.register("Sanji")
	a.do("PATCH", "/users/me", J{"bio": "Trois sabres", "avatar": "oni", "language": "en"}, 200)
	p := b.do("GET", "/profiles/zoro", nil, 200)
	if p["bio"] != "Trois sabres" || p["stats"] == nil || p["email"] != nil || p["timezone"] != nil {
		t.Fatalf("profil public inattendu : %v", p)
	}
	a.do("PATCH", "/users/me", J{"visibility": "friends"}, 200)
	if p := b.do("GET", "/profiles/zoro", nil, 200); p["restricted"] != true || p["stats"] != nil || p["bio"] != "" {
		t.Fatalf("profil réservé aux amis visible : %v", p)
	}
	b.do("POST", "/friends/requests", J{"username": "Zoro"}, 200)
	a.do("POST", "/friends/"+b.id+"/accept", nil, 204)
	if p := b.do("GET", "/profiles/zoro", nil, 200); p["restricted"] == true || p["relation"] != "friend" {
		t.Fatalf("un ami devrait voir le profil : %v", p)
	}
	e.wantErr(a.access, "PATCH", "/users/me", J{"avatar": "../../etc"}, 422, "validation_failed")
	a.do("PATCH", "/users/me", J{"timezone": "Asia/Tokyo"}, 200)
	e.wantErr(a.access, "PATCH", "/users/me", J{"timezone": "Europe/Paris"}, 409, "timezone_cooldown")
}

func TestExportAndDeletion(t *testing.T) {
	e := newEnv(t)
	u, v := e.register("Brook"), e.register("Franky")
	u.do("POST", "/friends/requests", J{"username": "Franky"}, 200)
	v.do("POST", "/friends/"+u.id+"/accept", nil, 204)
	u.playPerfect("quick")
	ex := u.do("GET", "/users/me/export", nil, 200)
	if len(ex["quiz_sessions"].([]any)) != 1 || len(ex["friends"].([]any)) != 1 {
		t.Fatalf("export incomplet : %v", ex)
	}
	e.wantErr(u.access, "DELETE", "/users/me", J{"password": "faux"}, 403, "wrong_password")
	u.do("DELETE", "/users/me", J{"password": password}, 204)
	e.wantErr(u.access, "GET", "/users/me", nil, 401, "unauthorized")
	e.wantErr(v.access, "GET", "/profiles/Brook", nil, 404, "not_found")
	if n := e.scalar(`SELECT count(*) FROM users WHERE email ILIKE '%brook%'`) + e.scalar(`SELECT count(*) FROM profiles WHERE username ILIKE '%brook%'`) + e.scalar(`SELECT count(*) FROM quiz_sessions`); n != 0 {
		t.Fatalf("%d traces personnelles restantes", n)
	}
	e.register("Brook") // le pseudo et l'adresse sont libérés
}

func TestSocialBlocking(t *testing.T) {
	e := newEnv(t)
	a, b := e.register("Vivi"), e.register("Crocodile")
	a.do("POST", "/friends/requests", J{"username": b.name}, 200)
	if r := b.do("POST", "/friends/requests", J{"username": a.name}, 200); r["relation"] != "friend" {
		t.Fatalf("deux demandes croisées devraient valoir amitié : %v", r)
	}
	b.do("POST", "/duels", J{"opponent": a.name}, 201)
	invite := a.do("GET", "/notifications", nil, 200)["items"].([]any)[0].(J)["data"].(J)["duel_id"].(string)
	a.do("POST", "/blocks", J{"username": b.name}, 204)
	// Toutes les voies de contact sont coupées, sans révéler le blocage.
	e.wantErr(b.access, "GET", "/profiles/Vivi", nil, 404, "not_found")
	e.wantErr(b.access, "POST", "/friends/requests", J{"username": a.name}, 404, "not_found")
	e.wantErr(b.access, "POST", "/duels", J{"opponent": a.name}, 403, "not_friends")
	e.wantErr(a.access, "POST", "/duels/"+invite+"/accept", nil, 404, "not_found")
	if n := len(b.do("GET", "/users/search?q=viv", nil, 200)["items"].([]any)); n != 0 {
		t.Fatal("la personne bloquée trouve encore le compte")
	}
	code := b.do("POST", "/duels", J{}, 201)["invite_code"]
	e.wantErr(a.access, "POST", "/duels/join", J{"code": code}, 404, "not_found")
	a.do("DELETE", "/blocks/"+b.id, nil, 204)
	b.do("GET", "/profiles/Vivi", nil, 200)
}
