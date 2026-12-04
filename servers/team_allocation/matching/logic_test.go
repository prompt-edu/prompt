package matching

import (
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

func TestApplyRunRequestNeedsARunID(t *testing.T) {
	assert.Error(t, binding.Validator.ValidateStruct(matchingDTO.ApplyRunRequest{Force: true}))
	assert.NoError(t, binding.Validator.ValidateStruct(matchingDTO.ApplyRunRequest{RunID: uuid.New()}))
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

func TestFillPlaceholdersEscapesOnlyTheContent(t *testing.T) {
	values := map[string]string{"teamName": `R&D <img src=x>`}

	assert.Equal(t, "<p>Hi {{firstName}}, team R&amp;D &lt;img src=x&gt;</p>",
		fillPlaceholders("<p>Hi {{firstName}}, team {{ teamName }}</p>", values, true))
	assert.Equal(t, "Team R&D <img src=x>", fillPlaceholders("Team {{teamName}}", values, false))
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
