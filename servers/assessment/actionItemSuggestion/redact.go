package actionItemSuggestion

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

const (
	subjectPlaceholder = "[the student]"
	otherPlaceholder   = "[another person]"
	// redactionPasses lets a term that directly follows another one match too: each pass consumes
	// the boundary character after its match.
	redactionPasses = 3
)

// Person is everything about a participant or tutor that could identify them in feedback text.
type Person struct {
	ID                  uuid.UUID
	FirstName           string
	LastName            string
	Email               string
	UniversityLogin     string
	MatriculationNumber string
	// Username is the Keycloak username of course staff, which need not be their university login.
	Username string
}

// term is one identifier to redact. Lone first and last names match only in their exact case, so a
// name like "He" or "Will" leaves the ordinary word alone. Everything else ignores case.
type term struct {
	text          string
	caseSensitive bool
}

func (t term) key() string {
	if t.caseSensitive {
		return "case:" + t.text
	}
	return "any:" + strings.ToLower(t.text)
}

func (p Person) terms() []term {
	terms := []term{
		{text: p.FirstName, caseSensitive: true},
		{text: p.LastName, caseSensitive: true},
		{text: p.Email},
		{text: p.UniversityLogin},
		{text: p.MatriculationNumber},
		{text: p.Username},
	}
	for _, name := range []string{p.FirstName, p.LastName} {
		for _, part := range nameParts(name) {
			terms = append(terms, term{text: part, caseSensitive: true})
		}
	}
	// Only a name with both parts is a full name: a lone part keeps its exact case.
	if strings.TrimSpace(p.FirstName) != "" && strings.TrimSpace(p.LastName) != "" {
		terms = append(terms, term{text: strings.TrimSpace(p.FirstName) + " " + strings.TrimSpace(p.LastName)})
	}
	if p.ID != uuid.Nil {
		terms = append(terms, term{text: p.ID.String()})
	}
	return terms
}

// Lowercase particles such as "von" are skipped: they are ordinary words in feedback text.
func nameParts(name string) []string {
	var parts []string
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '-' }) {
		if runes := []rune(part); len(runes) >= 2 && unicode.IsUpper(runes[0]) {
			parts = append(parts, part)
		}
	}
	return parts
}

type redaction struct {
	pattern     *regexp.Regexp
	replacement string
}

// Redactor replaces the direct identifiers of the course phase's people in feedback text, so they
// never reach the model: the student the call is about becomes "[the student]", everyone else
// "[another person]". It only takes whole words, and lone names only in their exact case.
type Redactor struct {
	redactions []redaction
}

func NewRedactor(subject uuid.UUID, people []Person) *Redactor {
	replacements := map[string]string{}
	terms := map[string]term{}
	for _, person := range people {
		replacement := otherPlaceholder
		if person.ID == subject {
			replacement = subjectPlaceholder
		}
		for _, term := range person.terms() {
			term.text = strings.TrimSpace(term.text)
			if term.text == "" {
				continue
			}
			key := term.key()
			// A name the student shares with someone else stays "[the student]": the suggestions
			// are about the student, so that reading loses the least.
			if replacements[key] == subjectPlaceholder {
				continue
			}
			replacements[key] = replacement
			terms[key] = term
		}
	}

	keys := make([]string, 0, len(replacements))
	for key := range replacements {
		keys = append(keys, key)
	}
	// Longer terms first, so a full name is replaced as a whole before its parts. Among terms of the
	// same length the student's go first, so a term that matches both reads as the student.
	sort.Slice(keys, func(i, j int) bool {
		if len(terms[keys[i]].text) != len(terms[keys[j]].text) {
			return len(terms[keys[i]].text) > len(terms[keys[j]].text)
		}
		if replacements[keys[i]] != replacements[keys[j]] {
			return replacements[keys[i]] == subjectPlaceholder
		}
		return keys[i] < keys[j]
	})

	redactor := &Redactor{}
	for _, key := range keys {
		flags := "(?i)"
		if terms[key].caseSensitive {
			flags = ""
		}
		redactor.redactions = append(redactor.redactions, redaction{
			pattern:     regexp.MustCompile(flags + `(^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(terms[key].text) + `([^\p{L}\p{N}_]|$)`),
			replacement: "${1}" + replacements[key] + "${2}",
		})
	}
	return redactor
}

func (r *Redactor) Redact(text string) string {
	for _, redaction := range r.redactions {
		for range redactionPasses {
			replaced := redaction.pattern.ReplaceAllString(text, redaction.replacement)
			if replaced == text {
				break
			}
			text = replaced
		}
	}
	return text
}
