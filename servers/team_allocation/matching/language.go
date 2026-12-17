package matching

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

// languageForm is one way an application asks for a language level. Both forms share the 7 steps
// A1=1 to C2=6 and Native=7, so gte and lte compare levels as numbers.
type languageForm struct {
	steps  map[string]int // option without spaces, lower case -> step
	labels map[int]string // the steps the form offers
}

var (
	// PROMPT's application asks in pairs, and a pair stands for its upper step.
	languagePairs = languageForm{
		steps:  map[string]int{"a1/a2": 2, "b1/b2": 4, "c1/c2": 6, "native": 7, "mothertongue": 7, "muttersprache": 7},
		labels: map[int]string{2: "A1/A2", 4: "B1/B2", 6: "C1/C2", 7: "Native"},
	}
	languageLevels = languageForm{
		steps:  map[string]int{"a1": 1, "a2": 2, "b1": 3, "b2": 4, "c1": 5, "c2": 6, "native": 7, "mothertongue": 7, "muttersprache": 7},
		labels: map[int]string{1: "A1", 2: "A2", 3: "B1", 4: "B2", 5: "C1", 6: "C2", 7: "Native"},
	}
)

func languageOption(option string) string {
	return strings.ToLower(strings.Join(strings.Fields(option), ""))
}

// languageFormOf returns the form all options lie on, or nil. Options that fit both, like only
// "Native", count as pairs, the way PROMPT asks.
func languageFormOf(options []string) *languageForm {
	if len(options) == 0 {
		return nil
	}
	for _, form := range []*languageForm{&languagePairs, &languageLevels} {
		fits := true
		for _, option := range options {
			if _, ok := form.steps[languageOption(option)]; !ok {
				fits = false
				break
			}
		}
		if fits {
			return form
		}
	}
	return nil
}

// detectLanguageQuestions turns multi-select application questions whose chosen options all lie on
// the language scale into language attributes. A student gets the highest step they chose, and the
// catalog lists every step of the question's form, like it does for levels.
func (a *attributeCollector) detectLanguageQuestions(students []matchingDTO.MatchingStudent) {
	for key, def := range a.defs {
		if def.Source != "application" || def.Type != "multi" {
			continue
		}
		form := languageFormOf(slices.Collect(maps.Keys(a.counts[key])))
		if form == nil {
			continue
		}
		def.Type = "language"
		a.counts[key], a.labels[key] = make(map[string]int), make(map[string]string)
		for i := range students {
			best, label := 0, ""
			for _, option := range students[i].Attributes[key] {
				if step := form.steps[languageOption(option)]; step > best {
					best, label = step, option
				}
			}
			students[i].Attributes[key] = nil
			if best > 0 {
				a.add(&students[i], key, strconv.Itoa(best), label)
			}
		}
		for step, label := range form.labels {
			value := strconv.Itoa(step)
			if _, ok := a.labels[key][value]; !ok {
				a.counts[key][value], a.labels[key][value] = 0, label
			}
		}
	}
}

// LanguageThreshold maps a level like "B2", "b1/b2" or "Native" to the step a gte or lte constraint
// on a language attribute compares with: the lowest step of the question that covers the level. For
// a question asked in pairs that is the upper step of the pair, so "B1" and "B2" both give 4.
func LanguageThreshold(attribute matchingDTO.AttributeDef, level string) (int, bool) {
	if attribute.Type != "language" {
		return 0, false
	}
	step, ok := languageLevels.steps[languageOption(level)]
	if !ok {
		step, ok = languagePairs.steps[languageOption(level)]
	}
	if !ok {
		return 0, false
	}
	threshold := 0
	for _, value := range attribute.Values {
		if s, err := strconv.Atoi(value.Value); err == nil && s >= step && (threshold == 0 || s < threshold) {
			threshold = s
		}
	}
	return threshold, threshold > 0
}
