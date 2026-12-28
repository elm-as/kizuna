// Package identity couvre les comptes, l'authentification, les profils et les rôles.
package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/mail"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Paramètres Argon2id recommandés par l'OWASP (19 Mio, 2 passes).
const (
	argonTime   = 2
	argonMemory = 19 * 1024
)

// Le hachage est coûteux en mémoire : on borne le nombre de calculs simultanés.
var hashSlots = make(chan struct{}, max(2, runtime.NumCPU()))

func derive(password string, salt []byte) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, 1, 32)
}

func HashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	e := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=1$%s$%s", argonMemory, argonTime, e.EncodeToString(salt), e.EncodeToString(derive(password, salt)))
}

func CheckPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	return subtle.ConstantTimeCompare(derive(password, salt), want) == 1
}

var usernameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{2,19}$`)

var reserved = map[string]bool{}

func init() {
	for _, n := range []string{"admin", "administrator", "administrateur", "moderator", "moderateur", "mod", "support", "kizuna", "official", "officiel", "staff", "team", "system", "root", "null", "deleted", "anonymous", "help", "security"} {
		reserved[Canonical(n)] = true
	}
}

var folder = strings.NewReplacer("_", "", "0", "o", "1", "l", "i", "l", "3", "e", "4", "a", "5", "s", "7", "t", "8", "b")

// Canonical replie les pseudos visuellement proches vers la même valeur :
// « Adm1n », « ADMIN » et « a_d_min » entrent en conflit entre eux.
func Canonical(username string) string { return folder.Replace(strings.ToLower(username)) }

func validateUsername(u string) string {
	if !usernameRe.MatchString(u) {
		return "3 to 20 characters, letters, digits or underscore, starting with a letter"
	}
	c := Canonical(u)
	if reserved[c] || strings.Contains(c, Canonical("kizuna")) {
		return "this username is reserved"
	}
	return ""
}

func normalizeEmail(e string) (string, bool) {
	e = strings.TrimSpace(e)
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 || !strings.Contains(e[strings.LastIndex(e, "@"):], ".") {
		return "", false
	}
	return strings.ToLower(e), true
}

func validatePassword(p, username, email string) string {
	n := utf8.RuneCountInString(p)
	switch {
	case n < 10:
		return "at least 10 characters"
	case n > 128:
		return "at most 128 characters"
	}
	l := strings.ToLower(p)
	if (username != "" && strings.Contains(l, strings.ToLower(username))) || l == email {
		return "must not contain your username or email"
	}
	seen := map[rune]bool{}
	for _, r := range l {
		seen[r] = true
	}
	if len(seen) < 5 {
		return "too repetitive"
	}
	return ""
}

// Permissions d'administration. Les rôles sont des ensembles de permissions :
// le code vérifie toujours une permission, jamais un nom de rôle.
const (
	PermContentWrite   = "content.write"
	PermContentReview  = "content.review"
	PermContentPublish = "content.publish"
	PermUsersRead      = "users.read"
	PermUsersSuspend   = "users.suspend"
	PermRolesGrant     = "roles.grant"
	PermReportsHandle  = "reports.handle"
	PermStatsRead      = "stats.read"
	PermSettingsWrite  = "settings.write"
	PermAuditRead      = "audit.read"
	PermSelfReview     = "content.self_review"
)

var Roles = map[string][]string{
	"super_admin": {PermContentWrite, PermContentReview, PermContentPublish, PermUsersRead, PermUsersSuspend, PermRolesGrant,
		PermReportsHandle, PermStatsRead, PermSettingsWrite, PermAuditRead, PermSelfReview},
	"administrator": {PermContentWrite, PermContentReview, PermContentPublish, PermUsersRead, PermUsersSuspend,
		PermReportsHandle, PermStatsRead, PermSettingsWrite, PermAuditRead},
	"content_manager":  {PermContentWrite, PermContentPublish, PermStatsRead},
	"content_reviewer": {PermContentReview},
	"moderator":        {PermUsersRead, PermUsersSuspend, PermReportsHandle},
	"support_agent":    {PermUsersRead},
	"analytics_viewer": {PermStatsRead},
}

func Permissions(roles []string) map[string]bool {
	out := map[string]bool{}
	for _, r := range roles {
		for _, p := range Roles[r] {
			out[p] = true
		}
	}
	return out
}
