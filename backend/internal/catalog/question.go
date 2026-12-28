// Package catalog gère les questions : formats, validation, cycle de vie et sélection.
package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"kizuna/backend/internal/platform"
	"kizuna/backend/internal/store"
)

type Media struct {
	Type    string       `json:"type"`
	URL     string       `json:"url"`
	Alt     platform.Loc `json:"alt"`
	License string       `json:"license"`
	Credit  string       `json:"credit"`
}

type Solution struct {
	Correct string            `json:"correct,omitempty"`
	Order   []string          `json:"order,omitempty"`
	Pairs   map[string]string `json:"pairs,omitempty"`
}

type Translation struct {
	Prompt      string            `json:"prompt"`
	Explanation string            `json:"explanation"`
	Labels      map[string]string `json:"labels"`
	Hints       []string          `json:"hints"`
	Accepted    []string          `json:"accepted"`
}

// Question est la forme complète, solution comprise. Elle ne quitte jamais le serveur côté joueur.
type Question struct {
	ID           string                 `json:"id"`
	Format       string                 `json:"format"`
	Interaction  string                 `json:"interaction"`
	Difficulty   int                    `json:"difficulty"`
	Category     string                 `json:"category"`
	Work         *string                `json:"work"`
	Status       string                 `json:"status"`
	Solution     Solution               `json:"solution"`
	Media        []Media                `json:"media"`
	Tags         []string               `json:"tags"`
	Translations map[string]Translation `json:"translations"`
	AuthorID     *string                `json:"author_id"`
	Served       int64                  `json:"served_count"`
	Correct      int64                  `json:"correct_count"`
	Version      int                    `json:"version"`
	UpdatedAt    time.Time              `json:"updated_at"`
}

// Presentation mémorise l'ordre mélangé montré au joueur. Le client ne voit que
// des jetons de position (o1, l1, r1), jamais les clés internes ni l'identifiant.
type Presentation struct {
	Options []string `json:"o,omitempty"`
	Left    []string `json:"l,omitempty"`
	Right   []string `json:"r,omitempty"`
}

type Answer struct {
	Choice string            `json:"choice,omitempty"`
	Order  []string          `json:"order,omitempty"`
	Pairs  map[string]string `json:"pairs,omitempty"`
	Text   string            `json:"text,omitempty"`
}

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type MediaView struct {
	Type   string `json:"type"`
	URL    string `json:"url"`
	Alt    string `json:"alt"`
	Credit string `json:"credit"`
}

// View est ce que reçoit le client pour afficher une question.
type View struct {
	Format      string      `json:"format"`
	Interaction string      `json:"interaction"`
	Prompt      string      `json:"prompt"`
	Difficulty  int         `json:"difficulty"`
	Category    string      `json:"category"`
	Media       []MediaView `json:"media"`
	Options     []Option    `json:"options"`
	Left        []Option    `json:"left"`
	Right       []Option    `json:"right"`
	Hints       []string    `json:"hints"`
	HintsTotal  int         `json:"hints_total"`
}

// Format relie un format produit à une interaction. Ajouter un format qui réutilise
// une interaction existante tient en une ligne, sans toucher aux applications.
type Format struct {
	Interaction string
	NeedsMedia  bool
	MinHints    int
	FreeHints   int
}

var Formats = map[string]Format{
	"multiple_choice":           {Interaction: "choice"},
	"true_false":                {Interaction: "boolean"},
	"image_identification":      {Interaction: "choice", NeedsMedia: true},
	"character_identification":  {Interaction: "choice"},
	"guess_manga":               {Interaction: "choice"},
	"guess_character":           {Interaction: "choice"},
	"guess_author":              {Interaction: "choice"},
	"complete_title":            {Interaction: "text"},
	"chronological_order":       {Interaction: "ordering"},
	"match_character_series":    {Interaction: "matching"},
	"match_ability_character":   {Interaction: "matching"},
	"identify_from_description": {Interaction: "choice"},
	"guess_from_panel":          {Interaction: "choice", NeedsMedia: true},
	"silhouette":                {Interaction: "choice", NeedsMedia: true},
	"progressive_hints":         {Interaction: "text", MinHints: 2, FreeHints: 1},
}

// interaction est le point d'extension du moteur : une manière de répondre.
type interaction interface {
	validate(q *Question, lang string, t Translation) string
	present(q *Question) Presentation
	grade(q *Question, p Presentation, lang string, a Answer) (bool, error)
	reveal(q *Question, p Presentation, lang string) Answer
}

var interactions = map[string]interaction{
	"choice": choice{}, "boolean": boolean{}, "ordering": ordering{}, "matching": matching{}, "text": text{},
}

var errAnswer = platform.Err(422, "invalid_answer", "the answer does not match this question")

func shuffled(keys []string) []string {
	out := slices.Clone(keys)
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func token(prefix string, keys []string, key string) string {
	return fmt.Sprintf("%s%d", prefix, slices.Index(keys, key)+1)
}

func untoken(prefix string, keys []string, tok string) (string, bool) {
	for i, k := range keys {
		if tok == fmt.Sprintf("%s%d", prefix, i+1) {
			return k, true
		}
	}
	return "", false
}

func hasLabels(t Translation, keys []string) string {
	seen := map[string]bool{}
	for _, k := range keys {
		l := Normalize(t.Labels[k])
		if l == "" {
			return "missing label " + k
		}
		if seen[l] {
			return "two answers read the same: " + t.Labels[k]
		}
		seen[l] = true
	}
	return ""
}

type choice struct{}

func (choice) validate(q *Question, _ string, t Translation) string {
	if n := len(t.Labels); n < 2 || n > 6 {
		return "2 to 6 options expected"
	}
	if _, ok := t.Labels[q.Solution.Correct]; !ok {
		return "the correct answer is not among the options"
	}
	return hasLabels(t, sortedKeys(t.Labels))
}
func (choice) present(q *Question) Presentation {
	return Presentation{Options: shuffled(sortedKeys(q.anyTranslation().Labels))}
}
func (choice) grade(q *Question, p Presentation, _ string, a Answer) (bool, error) {
	k, ok := untoken("o", p.Options, a.Choice)
	if !ok {
		return false, errAnswer
	}
	return k == q.Solution.Correct, nil
}
func (choice) reveal(q *Question, p Presentation, _ string) Answer {
	return Answer{Choice: token("o", p.Options, q.Solution.Correct)}
}

type boolean struct{ choice }

func (boolean) validate(q *Question, _ string, t Translation) string {
	if q.Solution.Correct != "true" && q.Solution.Correct != "false" {
		return "solution must be true or false"
	}
	if len(t.Labels) != 0 {
		return "labels are provided automatically"
	}
	return ""
}
func (boolean) present(*Question) Presentation {
	return Presentation{Options: []string{"true", "false"}}
}

type ordering struct{}

func (ordering) validate(q *Question, _ string, t Translation) string {
	if n := len(q.Solution.Order); n < 3 || n > 6 {
		return "3 to 6 items expected"
	}
	if len(t.Labels) != len(q.Solution.Order) {
		return "labels and order must list the same items"
	}
	return hasLabels(t, q.Solution.Order)
}
func (ordering) present(q *Question) Presentation {
	p := Presentation{Options: shuffled(q.Solution.Order)}
	if slices.Equal(p.Options, q.Solution.Order) { // ne jamais afficher la solution telle quelle
		p.Options[0], p.Options[1] = p.Options[1], p.Options[0]
	}
	return p
}
func (ordering) grade(q *Question, p Presentation, _ string, a Answer) (bool, error) {
	if len(a.Order) != len(p.Options) {
		return false, errAnswer
	}
	ok, seen := true, map[string]bool{}
	for i, tok := range a.Order {
		k, found := untoken("o", p.Options, tok)
		if !found || seen[k] {
			return false, errAnswer
		}
		seen[k] = true
		ok = ok && k == q.Solution.Order[i]
	}
	return ok, nil
}
func (ordering) reveal(q *Question, p Presentation, _ string) Answer {
	var a Answer
	for _, k := range q.Solution.Order {
		a.Order = append(a.Order, token("o", p.Options, k))
	}
	return a
}

type matching struct{}

func (matching) sides(q *Question) (l, r []string) {
	l = sortedKeys(q.Solution.Pairs)
	for _, k := range l {
		r = append(r, q.Solution.Pairs[k])
	}
	return
}
func (m matching) validate(q *Question, _ string, t Translation) string {
	if n := len(q.Solution.Pairs); n < 2 || n > 5 {
		return "2 to 5 pairs expected"
	}
	l, r := m.sides(q)
	if s := slices.Sorted(slices.Values(r)); len(slices.Compact(s)) != len(l) {
		return "each item can be paired only once"
	}
	return hasLabels(t, append(l, r...))
}
func (m matching) present(q *Question) Presentation {
	l, r := m.sides(q)
	return Presentation{Left: shuffled(l), Right: shuffled(r)}
}
func (matching) grade(q *Question, p Presentation, _ string, a Answer) (bool, error) {
	if len(a.Pairs) != len(p.Left) {
		return false, errAnswer
	}
	ok := true
	for lt, rt := range a.Pairs {
		l, ok1 := untoken("l", p.Left, lt)
		r, ok2 := untoken("r", p.Right, rt)
		if !ok1 || !ok2 {
			return false, errAnswer
		}
		ok = ok && q.Solution.Pairs[l] == r
	}
	return ok, nil
}
func (matching) reveal(q *Question, p Presentation, _ string) Answer {
	a := Answer{Pairs: map[string]string{}}
	for l, r := range q.Solution.Pairs {
		a.Pairs[token("l", p.Left, l)] = token("r", p.Right, r)
	}
	return a
}

type text struct{}

func (text) validate(_ *Question, _ string, t Translation) string {
	if len(t.Accepted) == 0 {
		return "at least one accepted answer expected"
	}
	for _, a := range t.Accepted {
		if Normalize(a) == "" {
			return "an accepted answer is empty"
		}
	}
	return ""
}
func (text) present(*Question) Presentation { return Presentation{} }
func (text) grade(q *Question, _ Presentation, _ string, a Answer) (bool, error) {
	if len(a.Text) > 200 {
		return false, errAnswer
	}
	got := []rune(Normalize(a.Text))
	if len(got) == 0 {
		return false, nil
	}
	for _, t := range q.Translations { // un titre est accepté dans toutes les langues
		for _, acc := range t.Accepted {
			want := []rune(Normalize(acc))
			tolerance := 0
			if len(want) >= 12 {
				tolerance = 2
			} else if len(want) >= 6 {
				tolerance = 1
			}
			if distance(got, want) <= tolerance {
				return true, nil
			}
		}
	}
	return false, nil
}
func (text) reveal(q *Question, _ Presentation, lang string) Answer {
	return Answer{Text: q.Translations[lang].Accepted[0]}
}

// Normalize retire accents, casse, ponctuation et espaces.
func Normalize(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func distance(a, b []rune) int {
	if d := len(a) - len(b); d > 2 || d < -2 {
		return 3
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := range a {
		cur := make([]int, len(b)+1)
		cur[0] = i + 1
		for j := range b {
			c := 1
			if a[i] == b[j] {
				c = 0
			}
			cur[j+1] = min(prev[j+1]+1, cur[j]+1, prev[j]+c)
		}
		prev = cur
	}
	return prev[len(b)]
}

func (q *Question) anyTranslation() Translation { return q.Translations["en"] }

// Validate vérifie qu'une question est jouable. strict ajoute les exigences de publication.
func (q *Question) Validate(strict bool) map[string]string {
	f := map[string]string{}
	def, ok := Formats[q.Format]
	if !ok {
		f["format"] = "unknown format"
		return f
	}
	q.Interaction = def.Interaction
	if q.Difficulty < 1 || q.Difficulty > 5 {
		f["difficulty"] = "1 to 5"
	}
	if q.Category == "" {
		f["category"] = "required"
	}
	for _, lang := range platform.Languages {
		t, ok := q.Translations[lang]
		if !ok {
			f["translations."+lang] = "every supported language is required"
			continue
		}
		if n := len([]rune(strings.TrimSpace(t.Prompt))); n < 5 || n > 400 {
			f["translations."+lang+".prompt"] = "5 to 400 characters"
		}
		if len(t.Hints) < def.MinHints {
			f["translations."+lang+".hints"] = fmt.Sprintf("at least %d hints", def.MinHints)
		}
		if len(t.Hints) != len(q.anyTranslation().Hints) {
			f["translations."+lang+".hints"] = "same number of hints in every language"
		}
		if m := interactions[def.Interaction].validate(q, lang, t); m != "" {
			f["translations."+lang] = m
		}
		if !slices.Equal(sortedKeys(t.Labels), sortedKeys(q.anyTranslation().Labels)) {
			f["translations."+lang+".labels"] = "same options in every language"
		}
		if strict && strings.TrimSpace(t.Explanation) == "" {
			f["translations."+lang+".explanation"] = "required to publish"
		}
	}
	if def.NeedsMedia && len(q.Media) == 0 {
		f["media"] = "this format needs an image"
	}
	for i, m := range q.Media {
		u, err := url.Parse(m.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			f[fmt.Sprintf("media.%d.url", i)] = "https URL expected"
		}
		if m.Type != "image" {
			f[fmt.Sprintf("media.%d.type", i)] = "image expected"
		}
		if strict && (m.License == "" || m.Alt["fr"] == "" || m.Alt["en"] == "") {
			f[fmt.Sprintf("media.%d", i)] = "license and alternative texts are required to publish"
		}
	}
	return f
}

func (q *Question) Fingerprint() string {
	parts := []string{Normalize(q.anyTranslation().Prompt)}
	parts = append(parts, q.anyTranslation().Hints...)
	for _, m := range q.Media {
		parts = append(parts, m.URL)
	}
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:])
}

func (q *Question) Present() Presentation { return interactions[q.Interaction].present(q) }
func (q *Question) Grade(p Presentation, lang string, a Answer) (bool, error) {
	return interactions[q.Interaction].grade(q, p, lang, a)
}
func (q *Question) Reveal(p Presentation, lang string) Answer {
	return interactions[q.Interaction].reveal(q, p, lang)
}
func (q *Question) FreeHints() int { return Formats[q.Format].FreeHints }

var booleanLabels = map[string]map[string]string{"fr": {"true": "Vrai", "false": "Faux"}, "en": {"true": "True", "false": "False"}}

func (q *Question) View(p Presentation, lang string, hints int) View {
	t := q.Translations[lang]
	labels := t.Labels
	if q.Interaction == "boolean" {
		labels = booleanLabels[lang]
	}
	list := func(prefix string, keys []string) []Option {
		out := []Option{}
		for i, k := range keys {
			out = append(out, Option{fmt.Sprintf("%s%d", prefix, i+1), labels[k]})
		}
		return out
	}
	v := View{Format: q.Format, Interaction: q.Interaction, Prompt: t.Prompt, Difficulty: q.Difficulty, Category: q.Category,
		Options: list("o", p.Options), Left: list("l", p.Left), Right: list("r", p.Right),
		Hints: append([]string{}, t.Hints[:min(hints, len(t.Hints))]...), HintsTotal: len(t.Hints), Media: []MediaView{}}
	for _, m := range q.Media {
		v.Media = append(v.Media, MediaView{m.Type, m.URL, m.Alt.In(lang), m.Credit})
	}
	return v
}

const questionColumns = `q.id, q.format, q.interaction, q.difficulty, q.category_id, (SELECT slug FROM works w WHERE w.id=q.work_id), q.status, q.solution, q.media, q.tags, q.author_id::text,
	q.served_count, q.correct_count, q.version, q.updated_at,
	(SELECT json_object_agg(lang, json_build_object('prompt',prompt,'explanation',explanation,'labels',labels,'hints',hints,'accepted',accepted)) FROM question_translations t WHERE t.question_id=q.id)`

func scanQuestion(row interface{ Scan(...any) error }) (*Question, error) {
	var q Question
	var tr json.RawMessage
	if err := row.Scan(&q.ID, &q.Format, &q.Interaction, &q.Difficulty, &q.Category, &q.Work, &q.Status, &q.Solution, &q.Media, &q.Tags, &q.AuthorID,
		&q.Served, &q.Correct, &q.Version, &q.UpdatedAt, &tr); err != nil {
		return nil, err
	}
	return &q, json.Unmarshal(tr, &q.Translations)
}

func Load(ctx context.Context, db store.Querier, id string) (*Question, error) {
	q, err := scanQuestion(db.QueryRow(ctx, `SELECT `+questionColumns+` FROM questions q WHERE q.id=$1`, id))
	if store.NoRows(err) {
		return nil, platform.NotFound("question")
	}
	return q, err
}

// Pick décrit une sélection de questions publiées.
type Pick struct {
	N              int
	Category       *string
	Min, Max       int      // difficulté
	Target         int      // difficulté visée, 0 = indifférente
	Interactions   []string // vide = toutes
	UserIDs        []string // évite ce que ces joueurs ont déjà vu
	ExcludeSession string
}

// Select privilégie la difficulté visée, puis ce que les joueurs n'ont jamais vu, puis ce qu'ils ont vu il y a longtemps.
func Select(ctx context.Context, db store.Querier, p Pick) ([]string, error) {
	if p.Min == 0 {
		p.Min = 1
	}
	if p.Max == 0 {
		p.Max = 5
	}
	rows, err := db.Query(ctx, `
		WITH seen AS (
			SELECT sq.question_id, max(sq.opened_at) AS at FROM quiz_sessions s JOIN quiz_session_questions sq ON sq.session_id=s.id
			WHERE s.user_id = ANY($6::uuid[]) AND sq.opened_at IS NOT NULL GROUP BY 1
			UNION ALL
			SELECT r.question_id, max(r.opened_at) FROM duel_participants dp JOIN duel_rounds r ON r.duel_id=dp.duel_id
			WHERE dp.user_id = ANY($6::uuid[]) AND r.opened_at IS NOT NULL GROUP BY 1
		), last AS (SELECT question_id, max(at) AS at FROM seen GROUP BY 1)
		SELECT q.id::text FROM questions q LEFT JOIN last ON last.question_id=q.id
		WHERE q.status='published' AND ($1::text IS NULL OR q.category_id=$1) AND q.difficulty BETWEEN $2 AND $3
		  AND (cardinality($4::text[])=0 OR q.interaction = ANY($4))
		  AND ($7='' OR NOT EXISTS (SELECT 1 FROM quiz_session_questions x WHERE x.session_id=nullif($7,'')::uuid AND x.question_id=q.id))
		ORDER BY CASE WHEN $5::int=0 THEN 0 ELSE abs(q.difficulty-$5::int) END, last.at NULLS FIRST, random()
		LIMIT $8`, p.Category, p.Min, p.Max, append([]string{}, p.Interactions...), p.Target, append([]string{}, p.UserIDs...), p.ExcludeSession, p.N)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// RecordResult alimente les statistiques qui servent à recalibrer la difficulté.
func RecordResult(ctx context.Context, db store.Querier, id string, correct bool) error {
	_, err := db.Exec(ctx, `UPDATE questions SET served_count=served_count+1, correct_count=correct_count+$2 WHERE id=$1`, id, map[bool]int{true: 1}[correct])
	return err
}
