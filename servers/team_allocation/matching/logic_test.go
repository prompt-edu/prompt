package matching

import (
	"errors"
	"math"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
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

func TestApplyRunRequestNeedsARunID(t *testing.T) {
	assert.Error(t, binding.Validator.ValidateStruct(matchingDTO.ApplyRunRequest{Force: true}))
	assert.NoError(t, binding.Validator.ValidateStruct(matchingDTO.ApplyRunRequest{RunID: uuid.New()}))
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

func draftRow(id uuid.UUID, team *uuid.UUID, waitlist int32, changedVersion int64) db.MatchingDraft {
	row := db.MatchingDraft{CourseParticipationID: id, ChangedVersion: changedVersion}
	if team != nil {
		row.TeamID = pgtype.UUID{Bytes: *team, Valid: true}
	}
	if waitlist > 0 {
		row.WaitlistPosition = pgtype.Int4{Int32: waitlist, Valid: true}
	}
	return row
}

func TestApplyProposalKeepsLaterChangesAndTheirWaitlistIndex(t *testing.T) {
	teamA, teamB := uuid.New(), uuid.New()
	s := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	state := newDraftState(uuid.New(), []db.MatchingDraft{
		draftRow(s[0], &teamA, 0, 1),
		draftRow(s[1], nil, 1, 3), // waitlisted first by hand after the run started
		draftRow(s[2], &teamA, 0, 4),
	})
	state.entries[s[0]].locked = true

	kept := applyProposal(state, []matchingDTO.Placement{
		{CourseParticipationID: s[0], TeamID: &teamB},
		{CourseParticipationID: s[1], TeamID: &teamA},
		{CourseParticipationID: s[2], TeamID: &teamB},
		{CourseParticipationID: s[3], WaitlistPosition: new(2)},
		{CourseParticipationID: s[4], WaitlistPosition: new(1)},
	}, 2)

	assert.ElementsMatch(t, []uuid.UUID{s[1], s[2]}, kept)
	assert.Equal(t, teamB, state.entries[s[0]].team)
	assert.False(t, state.entries[s[0]].locked, "a lock in another team than the proposal is dropped")
	assert.Equal(t, changeSourceRun, state.entries[s[0]].changeSource.String)
	assert.Equal(t, teamA, state.entries[s[2]].team)
	assert.Equal(t, []uuid.UUID{s[1], s[4], s[3]}, state.waitlist)
}

func TestMailRecipients(t *testing.T) {
	team, other := uuid.New(), uuid.New()
	a, b, c, d, e := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ids := []uuid.UUID{a, b, c, d, e}
	published := map[uuid.UUID]place{a: {team: team}, b: {waitlist: 2}, c: {team: other}, e: {team: team}}

	first := mailRecipients(ids, published, nil)
	assert.Len(t, first, 4, "nobody unplaced gets a mail on the first publish")
	for _, mail := range first {
		assert.Equal(t, "publish", mail.template)
	}

	// e's earlier mail failed and was released, so e has no claim and is mailed again.
	told := map[uuid.UUID]string{a: team.String(), b: placementWaitlist, c: team.String(), d: team.String()}
	later := mailRecipients(ids, published, told)
	got := make(map[uuid.UUID]string, len(later))
	for _, mail := range later {
		got[mail.id] = mail.template
	}
	assert.Equal(t, map[uuid.UUID]string{c: "change", d: "change", e: "publish"}, got,
		"a moved waitlist position is no change; a removal and a failed mail are")
}

func TestMailPlaceholders(t *testing.T) {
	team := uuid.New()
	teams := map[uuid.UUID]db.Team{team: {ID: team, Name: "Apollo"}}

	inTeam := mailPlaceholders(place{team: team}, teams, true, 3)
	assert.Equal(t, "Apollo", inTeam["teamName"])
	assert.Equal(t, "You are in team Apollo.", inTeam["placement"])

	shown := mailPlaceholders(place{waitlist: 2}, teams, true, 3)
	assert.Equal(t, "You are on the waitlist, position 2 of 3.", shown["placement"])
	assert.Equal(t, "2", shown["waitlistPosition"])
	assert.Equal(t, "3", shown["waitlistTotal"])

	hidden := mailPlaceholders(place{waitlist: 2}, teams, false, 3)
	assert.Equal(t, "You are on the waitlist.", hidden["placement"])
	assert.Empty(t, hidden["waitlistPosition"])

	removed := mailPlaceholders(place{}, teams, true, 3)
	assert.Equal(t, "You are no longer placed in a team.", removed["placement"])
	assert.Empty(t, removed["teamName"])
}

func TestAddApplicationAnswersUsesTheAccessKeyWithoutQuestionIDs(t *testing.T) {
	// This is the shape core exports today: no question ids, only the access key.
	participation := promptTypes.CoursePhaseParticipationWithStudent{
		CourseParticipationID: uuid.New(),
		PrevData: promptTypes.MetaData{"applicationAnswers": []interface{}{
			map[string]interface{}{"key": "motivation", "order_num": 1, "type": "text", "answer": "Projects"},
			map[string]interface{}{"key": "experience", "order_num": 2, "type": "multiselect", "answer": []interface{}{"Kotlin", "Swift"}},
		}},
	}
	collector := newAttributeCollector()
	student := &matchingDTO.MatchingStudent{Attributes: map[string][]string{}}

	addApplicationAnswers(collector, student, participation)

	assert.ElementsMatch(t, []string{"Kotlin", "Swift"}, student.Attributes["answer:experience"])
	require.Contains(t, collector.defs, "answer:experience")
	assert.Equal(t, "experience", collector.defs["answer:experience"].Label)
	assert.NotContains(t, student.Attributes, "answer:motivation", "text answers are not matching attributes")
}

func TestCatalogOffersEveryLevelBeforeAnyAnswer(t *testing.T) {
	swift := db.Skill{ID: uuid.New(), Name: "Swift"}
	config := db.MatchingConfig{SurveyEnabled: true, SkillsEnabled: true, LevelSource: levelSourceNone}
	_, catalog := buildStudents(nil, config, []db.Skill{swift}, nil, nil)

	keys := make([]string, 0, len(catalog))
	for _, def := range catalog {
		keys = append(keys, def.Key)
	}
	skillKey := SkillKeyPrefix + swift.ID.String()
	assert.ElementsMatch(t, []string{skillKey, keyTeamSize}, keys, "no level without a level source, the skill without answers")
	for _, def := range catalog {
		if def.Key == skillKey {
			assert.Len(t, def.Values, 5)
			assert.Equal(t, "Good", def.Values[3].Label)
		}
	}

	assert.Equal(t, "Swift at least Good", ruleLabel(catalog, skillKey, "gte", "4"))
	assert.Equal(t, "device is not MacBook", ruleLabel(catalog, "device", "neq", "MacBook"), "unknown attributes keep their key")
}
