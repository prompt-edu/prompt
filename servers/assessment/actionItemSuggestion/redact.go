package actionItemSuggestion

import (
	"regexp"
	"sort"
	"strings"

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
}

func (p Person) terms() []string {
	fullName := strings.TrimSpace(p.FirstName + " " + p.LastName)
	return []string{fullName, p.FirstName, p.LastName, p.Email, p.UniversityLogin, p.MatriculationNumber}
}

type redaction struct {
	pattern     *regexp.Regexp
	replacement string
}

// Redactor replaces the direct identifiers of the course phase's people in feedback text, so they
// never reach the model: the student the call is about becomes "[the student]", everyone else
// "[another person]". Matching ignores case and only takes whole words.
type Redactor struct {
	redactions []redaction
}

func NewRedactor(subject uuid.UUID, people []Person) *Redactor {
	replacements := map[string]string{}
	original := map[string]string{}
	for _, person := range people {
		replacement := otherPlaceholder
		if person.ID == subject {
			replacement = subjectPlaceholder
		}
		for _, term := range person.terms() {
			term = strings.TrimSpace(term)
			if term == "" {
				continue
			}
			key := strings.ToLower(term)
			// A name the student shares with someone else stays "[the student]": the suggestions
			// are about the student, so that reading loses the least.
			if replacements[key] == subjectPlaceholder {
				continue
			}
			replacements[key] = replacement
			original[key] = term
		}
	}

	keys := make([]string, 0, len(replacements))
	for key := range replacements {
		keys = append(keys, key)
	}
	// Longer terms first, so a full name is replaced as a whole before its parts.
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})

	redactor := &Redactor{}
	for _, key := range keys {
		redactor.redactions = append(redactor.redactions, redaction{
			pattern:     regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(original[key]) + `([^\p{L}\p{N}_]|$)`),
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
