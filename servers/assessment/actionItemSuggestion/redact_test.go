package actionItemSuggestion

import (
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
		"ada was late, LOVELACE apologized":     "[the student] was late, [the student] apologized",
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
