package matching

import (
	"errors"
	"math"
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

func TestValidateOps(t *testing.T) {
	assert.NoError(t, validateOps(make([]matchingDTO.Op, maxOpsPerRequest)))
	assert.ErrorIs(t, validateOps(nil), ErrInvalidInput)
	assert.ErrorIs(t, validateOps(make([]matchingDTO.Op, maxOpsPerRequest+1)), ErrInvalidInput)
}
