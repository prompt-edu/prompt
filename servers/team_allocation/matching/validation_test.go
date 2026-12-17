package matching

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validConfigInput() matchingDTO.MatchingConfigInput {
	return matchingDTO.MatchingConfigInput{
		SurveyEnabled: true, PreferenceMode: PreferenceAll, TopK: 3, SkillsEnabled: true,
		PreferenceWeight: 50, ConstraintWeight: 10, SeatPriority: "level", LevelSource: levelSourceAssessment,
		CardAttributes: []string{"gender"}, TimeLimitSeconds: 20,
		PublishMail: matchingDTO.MailTemplate{Subject: "s", Content: "c"},
		ChangeMail:  matchingDTO.MailTemplate{Subject: "s", Content: "c"},
	}
}

func TestValidateConfig(t *testing.T) {
	tests := map[string]func(*matchingDTO.MatchingConfigInput){
		"unknown preference mode":  func(c *matchingDTO.MatchingConfigInput) { c.PreferenceMode = "some" },
		"top k below one":          func(c *matchingDTO.MatchingConfigInput) { c.TopK = 0 },
		"top k above int32":        func(c *matchingDTO.MatchingConfigInput) { c.TopK = math.MaxInt32 + 1 },
		"preference weight > 100":  func(c *matchingDTO.MatchingConfigInput) { c.PreferenceWeight = 101 },
		"negative constraint wt":   func(c *matchingDTO.MatchingConfigInput) { c.ConstraintWeight = -1 },
		"unknown seat priority":    func(c *matchingDTO.MatchingConfigInput) { c.SeatPriority = "random" },
		"unknown level source":     func(c *matchingDTO.MatchingConfigInput) { c.LevelSource = "grades" },
		"three card attributes":    func(c *matchingDTO.MatchingConfigInput) { c.CardAttributes = []string{"a", "b", "c"} },
		"blank card attribute":     func(c *matchingDTO.MatchingConfigInput) { c.CardAttributes = []string{" "} },
		"time limit zero":          func(c *matchingDTO.MatchingConfigInput) { c.TimeLimitSeconds = 0 },
		"time limit over 5 min":    func(c *matchingDTO.MatchingConfigInput) { c.TimeLimitSeconds = 301 },
		"publish mail without sub": func(c *matchingDTO.MatchingConfigInput) { c.PublishMail.Subject = " " },
		"change mail without body": func(c *matchingDTO.MatchingConfigInput) { c.ChangeMail.Content = "" },
	}
	require.NoError(t, validateConfig(validConfigInput()))
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			input := validConfigInput()
			mutate(&input)
			assert.ErrorIs(t, validateConfig(input), ErrInvalidInput)
		})
	}
}

func TestValidateConstraintInput(t *testing.T) {
	team, other := uuid.New(), uuid.New()
	phaseTeams := map[uuid.UUID]bool{team: true}
	acceptAll := func(string) error { return nil }
	valid := func() matchingDTO.ConstraintInput {
		return matchingDTO.ConstraintInput{
			TeamIDs: []uuid.UUID{team, team}, AttributeKey: " gender ", Operator: "eq", Value: "female",
			Min: new(1), Max: new(2), Hard: true, Weight: 10, Active: true,
		}
	}

	result, err := ValidateConstraintInput(valid(), phaseTeams, acceptAll)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{team}, result.TeamIDs)
	assert.Equal(t, "gender", result.AttributeKey)

	teamSize := valid()
	teamSize.AttributeKey, teamSize.Value = keyTeamSize, ""
	_, err = ValidateConstraintInput(teamSize, phaseTeams, acceptAll)
	assert.NoError(t, err, "teamSize needs no value")

	tests := map[string]func(*matchingDTO.ConstraintInput){
		"missing key":          func(c *matchingDTO.ConstraintInput) { c.AttributeKey = " " },
		"missing value":        func(c *matchingDTO.ConstraintInput) { c.Value = "" },
		"non-numeric gte":      func(c *matchingDTO.ConstraintInput) { c.Operator, c.Value = "gte", "many" },
		"unknown operator":     func(c *matchingDTO.ConstraintInput) { c.Operator = "like" },
		"no bounds":            func(c *matchingDTO.ConstraintInput) { c.Min, c.Max = nil, nil },
		"negative bound":       func(c *matchingDTO.ConstraintInput) { c.Min = new(-1) },
		"min above max":        func(c *matchingDTO.ConstraintInput) { c.Min, c.Max = new(3), new(2) },
		"bound above int32":    func(c *matchingDTO.ConstraintInput) { c.Max = new(math.MaxInt32 + 1) },
		"weight zero":          func(c *matchingDTO.ConstraintInput) { c.Weight = 0 },
		"weight above hundred": func(c *matchingDTO.ConstraintInput) { c.Weight = 101 },
		"team of another phase": func(c *matchingDTO.ConstraintInput) {
			c.TeamIDs = []uuid.UUID{other}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			input := valid()
			mutate(&input)
			_, err := ValidateConstraintInput(input, phaseTeams, acceptAll)
			assert.ErrorIs(t, err, ErrInvalidInput)
		})
	}

	keyError := errors.New("unknown key")
	_, err = ValidateConstraintInput(valid(), phaseTeams, func(string) error { return keyError })
	assert.ErrorIs(t, err, keyError)
}

func TestValidateConstraintInputListsAndEvery(t *testing.T) {
	acceptAll := func(string) error { return nil }
	listID := uuid.New()
	oneOf := func(values ...string) matchingDTO.ConstraintInput {
		return matchingDTO.ConstraintInput{AttributeKey: "studyProgram", Operator: "in", Values: values, Min: new(1), Weight: 10}
	}

	result, err := ValidateConstraintInput(oneOf(" CS", "IS ", "CS"), nil, acceptAll)
	require.NoError(t, err)
	assert.Equal(t, []string{"CS", "IS"}, result.Values, "trimmed and deduplicated")

	result, err = ValidateConstraintInput(matchingDTO.ConstraintInput{
		AttributeKey: "nationality", Operator: "inList", Value: strings.ToUpper(listID.String()), Max: new(0), Weight: 10,
	}, nil, acceptAll)
	require.NoError(t, err)
	assert.Equal(t, listID.String(), result.Value, "the list id is stored in its canonical form")
	assert.Equal(t, []string{}, result.Values)

	every := matchingDTO.ConstraintInput{AttributeKey: "answer:german", Operator: "gte", Value: "4", Every: true, Weight: 10}
	_, err = ValidateConstraintInput(every, nil, acceptAll)
	assert.NoError(t, err, "every needs no bounds")

	tests := map[string]matchingDTO.ConstraintInput{
		"in without values":       oneOf(),
		"in with a blank value":   oneOf("CS", " "),
		"in with a value":         func() matchingDTO.ConstraintInput { c := oneOf("CS"); c.Value = "CS"; return c }(),
		"in with too many":        oneOf(manyValues(201)...),
		"in with a long value":    oneOf(strings.Repeat("x", 201)),
		"inList without a uuid":   {AttributeKey: "nationality", Operator: "inList", Value: "Embargo", Max: new(0), Weight: 10},
		"values for eq":           {AttributeKey: "gender", Operator: "eq", Value: "female", Values: []string{"male"}, Min: new(1), Weight: 10},
		"every with a min":        func() matchingDTO.ConstraintInput { c := every; c.Min = new(1); return c }(),
		"every with a max":        func() matchingDTO.ConstraintInput { c := every; c.Max = new(3); return c }(),
		"no bounds without every": func() matchingDTO.ConstraintInput { c := every; c.Every = false; return c }(),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := ValidateConstraintInput(input, nil, acceptAll)
			assert.ErrorIs(t, err, ErrInvalidInput)
		})
	}
	_, err = ValidateConstraintInput(oneOf(manyValues(200)...), nil, acceptAll)
	assert.NoError(t, err, "200 values are fine")
}

func manyValues(n int) []string {
	values := make([]string, n)
	for i := range values {
		values[i] = strconv.Itoa(i)
	}
	return values
}

func TestValidateValueListRef(t *testing.T) {
	list := matchingDTO.ValueList{ID: uuid.New(), ValueListInput: matchingDTO.ValueListInput{Name: "Embargo", AttributeKey: "nationality"}}
	lists := []matchingDTO.ValueList{list}
	ref := matchingDTO.ConstraintInput{AttributeKey: "nationality", Operator: "inList", Value: list.ID.String()}

	assert.NoError(t, ValidateValueListRef(ref, lists))
	assert.NoError(t, ValidateValueListRef(matchingDTO.ConstraintInput{Operator: "eq"}, nil), "other operators need no list")
	other := ref
	other.Value = uuid.NewString()
	assert.ErrorIs(t, ValidateValueListRef(other, lists), ErrInvalidInput, "a list of another phase")
	otherKey := ref
	otherKey.AttributeKey = "studyProgram"
	assert.ErrorIs(t, ValidateValueListRef(otherKey, lists), ErrInvalidInput, "a list for another attribute")
}

func TestValidateValueList(t *testing.T) {
	result, err := validateValueList(matchingDTO.ValueListInput{Name: " Embargo ", AttributeKey: "nationality", Values: []string{" ir", "KP", "IR"}})
	require.NoError(t, err)
	assert.Equal(t, "Embargo", result.Name)
	assert.Equal(t, []string{"IR", "KP"}, result.Values, "trimmed, upper case, deduplicated")

	result, err = validateValueList(matchingDTO.ValueListInput{Name: "Empty", AttributeKey: "nationality"})
	require.NoError(t, err)
	assert.Equal(t, []string{}, result.Values, "a list can start empty")

	countries := make([]string, 0, 26*26)
	for _, a := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		for _, b := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
			countries = append(countries, string(a)+string(b))
		}
	}
	tests := map[string]matchingDTO.ValueListInput{
		"blank name":      {Name: " ", AttributeKey: "nationality"},
		"long name":       {Name: strings.Repeat("x", 101), AttributeKey: "nationality"},
		"other attribute": {Name: "Programs", AttributeKey: "studyProgram"},
		"no attribute":    {Name: "Countries"},
		"three letters":   {Name: "Countries", AttributeKey: "nationality", Values: []string{"DEU"}},
		"a country name":  {Name: "Countries", AttributeKey: "nationality", Values: []string{"Germany"}},
		"digits":          {Name: "Countries", AttributeKey: "nationality", Values: []string{"D1"}},
		"too many values": {Name: "Countries", AttributeKey: "nationality", Values: countries[:301]},
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := validateValueList(input)
			assert.ErrorIs(t, err, ErrInvalidInput)
		})
	}
	_, err = validateValueList(matchingDTO.ValueListInput{Name: strings.Repeat("ü", 100), AttributeKey: "nationality", Values: countries[:300]})
	assert.NoError(t, err, "100 characters and 300 countries are fine")
}

func TestValidateOps(t *testing.T) {
	assert.NoError(t, validateOps(make([]matchingDTO.Op, maxOpsPerRequest)))
	assert.ErrorIs(t, validateOps(nil), ErrInvalidInput)
	assert.ErrorIs(t, validateOps(make([]matchingDTO.Op, maxOpsPerRequest+1)), ErrInvalidInput)

	id := uuid.New()
	assert.NoError(t, validateOps([]matchingDTO.Op{{Type: "move", CourseParticipationIDs: []uuid.UUID{id, uuid.New()}}, {Type: "lock", CourseParticipationIDs: []uuid.UUID{id}}}))
	assert.ErrorIs(t, validateOps([]matchingDTO.Op{{Type: "move", CourseParticipationIDs: []uuid.UUID{id, uuid.New(), id}}}), ErrInvalidInput)
}
