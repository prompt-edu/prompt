package matching

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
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
	assert.Equal(t, []string{"projects"}, student.Attributes["answer:motivation"], "text answers compare in lower case")
	assert.Equal(t, "category", collector.defs["answer:motivation"].Type)
	assert.Empty(t, collector.renames, "without question ids nothing moves")
}

func applicant(answers ...map[string]interface{}) promptTypes.CoursePhaseParticipationWithStudent {
	items := make([]interface{}, 0, len(answers))
	for i, answer := range answers {
		answer["order_num"] = i
		items = append(items, answer)
	}
	return promptTypes.CoursePhaseParticipationWithStudent{
		CourseParticipationID: uuid.New(),
		PrevData:              promptTypes.MetaData{"applicationAnswers": items},
	}
}

func textAnswer(key, answer string) map[string]interface{} {
	return map[string]interface{}{"key": key, "type": "text", "answer": answer}
}

func choices(key string, options ...string) map[string]interface{} {
	answer := make([]interface{}, 0, len(options))
	for _, option := range options {
		answer = append(answer, option)
	}
	return map[string]interface{}{"key": key, "type": "multiselect", "answer": answer}
}

func attributeOf(t *testing.T, catalog []matchingDTO.AttributeDef, key string) matchingDTO.AttributeDef {
	t.Helper()
	for _, def := range catalog {
		if def.Key == key {
			return def
		}
	}
	t.Fatalf("no attribute %s in the catalog", key)
	return matchingDTO.AttributeDef{}
}

func TestTextAnswersAreCategoriesWithoutLongValues(t *testing.T) {
	long := strings.Repeat("I want to build apps. ", 10)
	students, catalog, _ := buildStudents([]promptTypes.CoursePhaseParticipationWithStudent{
		applicant(textAnswer("city", " Munich "), textAnswer("motivation", long)),
		applicant(textAnswer("city", "MUNICH"), textAnswer("motivation", "Fun")),
		applicant(textAnswer("city", "Berlin"), textAnswer("motivation", "  ")),
	}, db.MatchingConfig{LevelSource: levelSourceNone}, nil, nil, nil, nil, nil)

	city := attributeOf(t, catalog, "answer:city")
	assert.Equal(t, "category", city.Type)
	assert.Equal(t, "application", city.Source)
	assert.Equal(t, []matchingDTO.AttributeValue{{Value: "berlin", Label: "Berlin", Count: 1}, {Value: "munich", Label: "Munich", Count: 2}}, city.Values,
		"trimmed, grouped without case, labeled by the first spelling")
	assert.Equal(t, []string{"munich"}, students[1].Attributes["answer:city"])

	motivation := attributeOf(t, catalog, "answer:motivation")
	assert.Equal(t, []matchingDTO.AttributeValue{{Value: "fun", Label: "Fun", Count: 1}}, motivation.Values, "long answers are not offered")
	assert.Equal(t, []string{strings.ToLower(strings.TrimSpace(long))}, students[0].Attributes["answer:motivation"], "but stay on the student")
	assert.Equal(t, []string{}, students[2].Attributes["answer:motivation"], "a blank answer is no value")
}

func TestLanguageQuestionsInPairs(t *testing.T) {
	students, catalog, _ := buildStudents([]promptTypes.CoursePhaseParticipationWithStudent{
		applicant(choices("german", "b1/b2")),
		applicant(choices("german", "Native")),
		applicant(choices("german", "A1/A2", "C1/C2")),
		applicant(choices("german")),
		applicant(choices("tools", "B1/B2", "Docker")),
	}, db.MatchingConfig{LevelSource: levelSourceNone}, nil, nil, nil, nil, nil)

	german := attributeOf(t, catalog, "answer:german")
	assert.Equal(t, "language", german.Type)
	assert.Equal(t, []matchingDTO.AttributeValue{
		{Value: "2", Label: "A1/A2"}, {Value: "4", Label: "b1/b2", Count: 1}, {Value: "6", Label: "C1/C2", Count: 1}, {Value: "7", Label: "Native", Count: 1},
	}, german.Values, "every pair, labeled as the question spells it")
	assert.Equal(t, []string{"4"}, students[0].Attributes["answer:german"])
	assert.Equal(t, []string{"6"}, students[2].Attributes["answer:german"], "the highest level counts")
	assert.Equal(t, []string{}, students[3].Attributes["answer:german"])
	assert.Equal(t, "multi", attributeOf(t, catalog, "answer:tools").Type, "one option off the scale keeps a question as it is")

	assert.True(t, engine.Matches(engine.Student{Attributes: students[1].Attributes}, engine.Constraint{AttributeKey: "answer:german", Operator: engine.OpGte, Value: "4"}))

	for level, want := range map[string]int{"B1": 4, "b2": 4, "A1": 2, "C2": 6, "Muttersprache": 7, "B1/B2": 4} {
		got, ok := LanguageThreshold(german, level)
		assert.True(t, ok, level)
		assert.Equal(t, want, got, level)
	}
	_, ok := LanguageThreshold(german, "D1")
	assert.False(t, ok)
	_, ok = LanguageThreshold(attributeOf(t, catalog, "answer:tools"), "B1")
	assert.False(t, ok, "only language attributes have a threshold")
}

func TestLanguageQuestionsInSingleLevels(t *testing.T) {
	students, catalog, _ := buildStudents([]promptTypes.CoursePhaseParticipationWithStudent{
		applicant(choices("english", "B2")),
		applicant(choices("english", "Mother tongue")),
		applicant(choices("english", "a1")),
	}, db.MatchingConfig{LevelSource: levelSourceNone}, nil, nil, nil, nil, nil)

	english := attributeOf(t, catalog, "answer:english")
	assert.Equal(t, "language", english.Type)
	require.Len(t, english.Values, 7)
	assert.Equal(t, matchingDTO.AttributeValue{Value: "7", Label: "Mother tongue", Count: 1}, english.Values[6])
	assert.Equal(t, "B1", english.Values[2].Label, "levels nobody chose are offered too")
	assert.Equal(t, []string{"7"}, students[1].Attributes["answer:english"])

	threshold, ok := LanguageThreshold(english, "B1")
	assert.True(t, ok)
	assert.Equal(t, 3, threshold, "single levels compare exactly")
}

func TestStudyProgramsMapToTheCentralList(t *testing.T) {
	names := map[string]string{"informatics": "Informatics", "in": "Informatics", "information systems": "Information Systems"}
	participation := func(program string) promptTypes.CoursePhaseParticipationWithStudent {
		return promptTypes.CoursePhaseParticipationWithStudent{CourseParticipationID: uuid.New(), Student: promptTypes.Student{StudyProgram: program}}
	}
	participations := []promptTypes.CoursePhaseParticipationWithStudent{participation(" IN "), participation("information SYSTEMS"), participation("Physics"), participation("")}

	students, catalog, _ := buildStudents(participations, db.MatchingConfig{LevelSource: levelSourceNone}, nil, nil, nil, names, nil)
	assert.Equal(t, []string{"Informatics"}, students[0].Attributes[keyStudyProgram])
	assert.Equal(t, "Informatics", *students[0].StudyProgram)
	assert.Equal(t, []string{"Information Systems"}, students[1].Attributes[keyStudyProgram])
	assert.Equal(t, []string{studyProgramOther}, students[2].Attributes[keyStudyProgram])
	assert.Nil(t, students[3].StudyProgram, "no study program stays empty")
	assert.Len(t, attributeOf(t, catalog, keyStudyProgram).Values, 3)

	raw, _, _ := buildStudents(participations, db.MatchingConfig{LevelSource: levelSourceNone}, nil, nil, nil, nil, nil)
	assert.Equal(t, []string{"Physics"}, raw[2].Attributes[keyStudyProgram], "without the list the students keep their values")
}

func TestQuestionIDsReplaceAccessKeys(t *testing.T) {
	german, motivation, other := uuid.New(), uuid.New(), uuid.New()
	withID := func(answer map[string]interface{}, id uuid.UUID) map[string]interface{} {
		answer["questionID"] = id.String()
		answer["title"] = "Title of " + answer["key"].(string)
		return answer
	}
	students, catalog, renames := buildStudents([]promptTypes.CoursePhaseParticipationWithStudent{
		applicant(withID(choices("german", "B1/B2"), german), withID(textAnswer("motivation", "Fun"), motivation), withID(textAnswer("dup", "x"), uuid.New())),
		applicant(withID(choices("german", "Native"), german), withID(textAnswer("dup", "y"), other)),
	}, db.MatchingConfig{LevelSource: levelSourceNone}, nil, nil, nil, nil, nil)

	assert.Equal(t, map[string]string{
		"answer:german":     "answer:" + german.String(),
		"answer:motivation": "answer:" + motivation.String(),
	}, renames, "an access key used by two questions stays where it is")
	assert.Equal(t, "Title of german", attributeOf(t, catalog, "answer:"+german.String()).Label)
	assert.Equal(t, []string{"7"}, students[1].Attributes["answer:"+german.String()])
}

func TestExportedQuestionsAreAttributesBeforeAnyAnswer(t *testing.T) {
	city, german, platform := uuid.New(), uuid.New(), uuid.New()
	questions := []exportedQuestion{
		{QuestionID: city, Title: "City", Type: "text", Options: []string{}},
		{QuestionID: german, Title: "German", Type: "multiselect", Options: []string{"A1/A2", "B1/B2", "C1/C2", "Native"}},
		{QuestionID: platform, Title: "Platform", Type: "multiselect", Options: []string{"iOS", "Android"}},
		{QuestionID: uuid.New(), Type: "text"},
	}
	config := db.MatchingConfig{LevelSource: levelSourceNone}
	_, catalog, _ := buildStudents(nil, config, nil, nil, nil, nil, questions)

	assert.Len(t, catalog, 4, "team size and the three questions with a title")
	assert.Equal(t, matchingDTO.AttributeDef{Key: "answer:" + city.String(), Label: "City", Type: "category", Source: "application", Values: []matchingDTO.AttributeValue{}},
		attributeOf(t, catalog, "answer:"+city.String()))
	language := attributeOf(t, catalog, "answer:"+german.String())
	assert.Equal(t, "language", language.Type, "the options tell a language question without any answer")
	assert.Equal(t, []matchingDTO.AttributeValue{{Value: "2", Label: "A1/A2"}, {Value: "4", Label: "B1/B2"}, {Value: "6", Label: "C1/C2"}, {Value: "7", Label: "Native"}}, language.Values)
	assert.Equal(t, []matchingDTO.AttributeValue{{Value: "Android", Label: "Android"}, {Value: "iOS", Label: "iOS"}},
		attributeOf(t, catalog, "answer:"+platform.String()).Values)

	answer := choices("platform", "iOS")
	answer["questionID"], answer["title"] = platform.String(), "Platform"
	students, catalog, _ := buildStudents([]promptTypes.CoursePhaseParticipationWithStudent{applicant(answer)}, config, nil, nil, nil, nil, questions)
	assert.Equal(t, []matchingDTO.AttributeValue{{Value: "Android", Label: "Android"}, {Value: "iOS", Label: "iOS", Count: 1}},
		attributeOf(t, catalog, "answer:"+platform.String()).Values, "an option nobody chose stays listed")
	assert.Equal(t, []string{}, students[0].Attributes["answer:"+city.String()])
}

func TestCatalogOffersEveryLevelBeforeAnyAnswer(t *testing.T) {
	swift := db.Skill{ID: uuid.New(), Name: "Swift"}
	config := db.MatchingConfig{SurveyEnabled: true, SkillsEnabled: true, LevelSource: levelSourceNone}
	_, catalog, _ := buildStudents(nil, config, []db.Skill{swift}, nil, nil, nil, nil)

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
	assert.Equal(t, "Swift one of Bad, Very good", ruleLabel(catalog, skillKey, "in", "2", "5"))
	assert.Equal(t, "nationality in Embargo", ruleLabel(catalog, "nationality", "inList", "Embargo"))
}
