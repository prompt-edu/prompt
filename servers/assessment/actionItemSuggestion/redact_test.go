package actionItemSuggestion

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

var (
	subjectID  = uuid.MustParse("5b000000-0000-0000-0000-000000000001")
	teammateID = uuid.MustParse("5b000000-0000-0000-0000-000000000002")
	tutorID    = uuid.MustParse("5b000000-0000-0000-0000-000000000003")
)

func testPeople() []Person {
	return []Person{
		{ID: subjectID, FirstName: "Ada", LastName: "Lovelace", Email: "ada@tum.de", UniversityLogin: "ge12ada", MatriculationNumber: "03712345"},
		{ID: teammateID, FirstName: "Grace", LastName: "Hopper", Email: "grace@tum.de", UniversityLogin: "ge34gra", MatriculationNumber: "03754321"},
		{ID: tutorID, FirstName: "Ömer", LastName: "Şahin"},
	}
}

func TestRedactReplacesTheStudentAndEveryoneElse(t *testing.T) {
	redactor := NewRedactor(subjectID, testPeople())

	tests := map[string]string{
		"Ada Lovelace led the sprint":           "[the student] led the sprint",
		"ADA LOVELACE and ada lovelace":         "[the student] and [the student]",
		"Ada was late, Lovelace apologized":     "[the student] was late, [the student] apologized",
		"ada and LOVELACE are lone names":       "ada and LOVELACE are lone names",
		"GE12ADA and Ada@TUM.de":                "[the student] and [the student]",
		"Grace Hopper helped Ada":               "[another person] helped [the student]",
		"Mail ada@tum.de or grace@tum.de":       "Mail [the student] or [another person]",
		"Logins ge12ada/ge34gra, 03712345":      "Logins [the student]/[another person], [the student]",
		"Ömer Şahin reviewed it":                "[another person] reviewed it",
		"Thanks to Ömer.":                       "Thanks to [another person].",
		"Ada,Grace and Ada":                     "[the student],[another person] and [the student]",
		"Adapting the Gracefully named Hoppers": "Adapting the Gracefully named Hoppers",
	}
	for input, expected := range tests {
		assert.Equal(t, expected, redactor.Redact(input), input)
	}
}

func TestRedactReplacesEachPartOfAMultiPartName(t *testing.T) {
	redactor := NewRedactor(subjectID, []Person{
		{ID: subjectID, FirstName: "Anna-Lena Marie", LastName: "von der Heide"},
		{ID: teammateID, FirstName: "Jean Luc", LastName: "De Luca-Meyer"},
	})

	tests := map[string]string{
		"Anna is very motivated":                 "[the student] is very motivated",
		"Lena's energy and Marie's ideas":        "[the student]'s energy and [the student]'s ideas",
		"Anna-Lena Marie von der Heide was late": "[the student] was late",
		"Feedback von Heide, not von der team":   "Feedback von [the student], not von der team",
		"Luc and Meyer reviewed it with De":      "[another person] and [another person] reviewed it with [another person]",
		"anna and LUC are not names here":        "anna and LUC are not names here",
	}
	for input, expected := range tests {
		assert.Equal(t, expected, redactor.Redact(input), input)
	}
}

// A name the student shares with someone else is read as the student, whatever the order.
func TestRedactPrefersTheStudentForASharedName(t *testing.T) {
	people := []Person{
		{ID: teammateID, FirstName: "Ada", LastName: "Byron"},
		{ID: subjectID, FirstName: "Ada", LastName: "Lovelace"},
	}

	assert.Equal(t, "[the student] and [another person]", NewRedactor(subjectID, people).Redact("Ada and Byron"))
}

func TestRedactSkipsEmptyFields(t *testing.T) {
	redactor := NewRedactor(subjectID, []Person{{ID: subjectID, FirstName: "Ada"}})

	assert.Equal(t, "[the student] wrote this", redactor.Redact("Ada wrote this"))
}

// Lone first and last names match only in their exact case, so a short name leaves ordinary words
// alone. Full names and every other identifier still ignore case.
func TestRedactMatchesLoneNamesInTheirExactCase(t *testing.T) {
	people := []Person{
		{ID: subjectID, FirstName: "Ada", LastName: "Lovelace"},
		{ID: teammateID, FirstName: "Wei", LastName: "He", UniversityLogin: "ge56wei"},
	}
	redactor := NewRedactor(subjectID, people)

	tests := map[string]string{
		"he said Ada helped":           "he said [the student] helped",
		"He covered for Ada":           "[another person] covered for [the student]",
		"wei he and WEI HE reviewed":   "[another person] and [another person] reviewed",
		"Wei reviewed, wei did not":    "[another person] reviewed, wei did not",
		"GE56WEI asked whether he can": "[another person] asked whether he can",
	}
	for input, expected := range tests {
		assert.Equal(t, expected, redactor.Redact(input), input)
	}
}

// A person's id is an identifier too, in any case.
func TestRedactReplacesIDs(t *testing.T) {
	redactor := NewRedactor(subjectID, testPeople())

	assert.Equal(t, "See [the student] and [another person].",
		redactor.Redact("See "+subjectID.String()+" and "+strings.ToUpper(teammateID.String())+"."))
	assert.Equal(t, "No id in ordinary text", redactor.Redact("No id in ordinary text"))
}

func TestRedactSkipsANilID(t *testing.T) {
	redactor := NewRedactor(subjectID, []Person{{FirstName: "Ada"}})

	assert.Equal(t, uuid.Nil.String()+" by [another person]", redactor.Redact(uuid.Nil.String()+" by Ada"))
}
