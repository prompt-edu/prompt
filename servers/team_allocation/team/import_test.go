package teams

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	"github.com/prompt-edu/prompt/servers/team_allocation/team/teamDTO"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCore answers the core routes the import reads: the participants with their application
// answers, the exported application questions and the study program list.
type fakeCore struct {
	mu            sync.Mutex
	answers       map[uuid.UUID][][]map[string]any // per phase, the answers of each student
	studyPrograms []map[string]string              // nil answers 404
	questions     map[uuid.UUID][]map[string]any   // a phase without an entry answers 404
	server        *httptest.Server
}

func newFakeCore() *fakeCore {
	core := &fakeCore{answers: make(map[uuid.UUID][][]map[string]any), questions: make(map[uuid.UUID][]map[string]any)}
	core.server = httptest.NewServer(http.HandlerFunc(core.handle))
	return core
}

func (f *fakeCore) setAnswers(coursePhaseID uuid.UUID, students ...[]map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[coursePhaseID] = students
}

func (f *fakeCore) setQuestions(coursePhaseID uuid.UUID, questions ...map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.questions[coursePhaseID] = questions
}

func (f *fakeCore) setStudyPrograms(programs ...map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.studyPrograms = programs
}

func (f *fakeCore) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case len(parts) == 4 && parts[1] == "course_phases" && parts[3] == "participations":
		phaseID := uuid.MustParse(parts[2])
		participations := make([]map[string]any, 0)
		for _, answers := range f.answers[phaseID] {
			items := make([]any, 0, len(answers))
			for i, answer := range answers {
				answer["order_num"] = i
				items = append(items, answer)
			}
			participations = append(participations, map[string]any{
				"coursePhaseID": phaseID, "courseParticipationID": uuid.New(), "passStatus": "not_assessed",
				"student": map[string]any{
					"id": uuid.New(), "firstName": "Ada", "lastName": "Lovelace", "email": "ada@example.com",
					"gender": "female", "nationality": "DE", "studyProgram": "Informatics", "studyDegree": "bachelor",
				},
				"prevData": map[string]any{"applicationAnswers": items},
			})
		}
		writeJSON(w, map[string]any{"participations": participations, "resolutions": []any{}})
	case len(parts) == 4 && parts[1] == "course_phases" && parts[3] == "exported_application_questions" && f.questions[uuid.MustParse(parts[2])] != nil:
		writeJSON(w, map[string]any{"applicationCoursePhaseID": uuid.New(), "questions": f.questions[uuid.MustParse(parts[2])]})
	case len(parts) == 2 && parts[1] == "study-programs" && f.studyPrograms != nil:
		writeJSON(w, f.studyPrograms)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func multiAnswer(key string, values ...string) map[string]any {
	answer := make([]any, 0, len(values))
	for _, value := range values {
		answer = append(answer, value)
	}
	return map[string]any{"key": key, "type": "multiselect", "answer": answer}
}

func question(title, questionType string, options ...string) map[string]any {
	return map[string]any{"questionID": uuid.New(), "title": title, "type": questionType, "options": options}
}

func textAnswer(key, answer string) map[string]any {
	return map[string]any{"key": key, "type": "text", "answer": answer}
}

func TestParseCount(t *testing.T) {
	tests := map[string]importCount{
		"":                   {min: new(1)},
		"2":                  {min: new(2), max: new(2)},
		"1-3":                {min: new(1), max: new(3)},
		"1 - 3":              {min: new(1), max: new(3)},
		"2+":                 {min: new(2)},
		"At least 2":         {min: new(2)},
		"-3":                 {max: new(3)},
		"at most 3":          {max: new(3)},
		"0":                  {max: new(0)},
		"None":               {max: new(0)},
		"all":                {every: true},
		"All of the members": {every: true},
		"every member":       {every: true},
		"no preference":      {skip: true},
	}
	for cell, expected := range tests {
		count, err := parseCount(cell)
		require.NoError(t, err, cell)
		assert.Equal(t, expected, count, cell)
	}
	for _, cell := range []string{"3-1", "a", "+", "at least", "-", "1.5", "99999999999"} {
		_, err := parseCount(cell)
		assert.Error(t, err, cell)
	}
}

func TestSplitList(t *testing.T) {
	assert.Equal(t, []string{"Python (Good, really)", "Data Analysis"}, splitList(" Python (Good, really), ,Data Analysis,"))
	assert.Empty(t, splitList(" , "))
}

func TestCountryCode(t *testing.T) {
	for value, expected := range map[string]string{"DE": "DE", "de": "DE", "Germany": "DE", " united states ": "US", "France": "FR", "UK": "GB"} {
		code, ok := countryCode(value)
		assert.True(t, ok, value)
		assert.Equal(t, expected, code, value)
	}
	for _, value := range []string{"XX", "Atlantis", "EU", ""} {
		_, ok := countryCode(value)
		assert.False(t, ok, value)
	}
}

func TestReadCSV(t *testing.T) {
	records, lines, err := readCSV("\uFEFFname;description\nApollo;\"two\nlines; with a semicolon\"\n\nHermes;\"say \"\"hi\"\"\"\n")
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"name", "description"}, {"Apollo", "two\nlines; with a semicolon"}, {"Hermes", `say "hi"`}}, records)
	assert.Equal(t, []int{1, 2, 5}, lines, "a quoted line break does not shift the lines")

	records, _, err = readCSV("name,description\nApollo, a,b\n")
	require.NoError(t, err)
	assert.Equal(t, []string{"Apollo", "a", "b"}, records[1], "a comma file stays a comma file")

	_, _, err = readCSV("name\nApollo\n\"Hermes\n")
	var problem lineError
	require.ErrorAs(t, err, &problem)
	assert.Equal(t, 3, problem.line)
}

func (suite *TeamServiceTestSuite) importCSV(coursePhaseID uuid.UUID, content string, dryRun bool) teamDTO.TeamImportResult {
	result, err := suite.teamService.ImportTeams(suite.suiteCtx, "Bearer test", coursePhaseID, content, dryRun)
	suite.Require().NoError(err)
	return result
}

func (suite *TeamServiceTestSuite) teamsByName(coursePhaseID uuid.UUID) map[string]teamDTO.Team {
	teams, err := suite.teamService.GetAllTeams(suite.suiteCtx, coursePhaseID, false)
	suite.Require().NoError(err)
	result := make(map[string]teamDTO.Team, len(teams))
	for _, team := range teams {
		result[team.Name] = team
	}
	return result
}

func (suite *TeamServiceTestSuite) constraints(coursePhaseID uuid.UUID) []db.MatchingConstraint {
	rows, err := suite.queries.ListMatchingConstraints(suite.suiteCtx, coursePhaseID)
	suite.Require().NoError(err)
	return rows
}

func (suite *TeamServiceTestSuite) createSkill(coursePhaseID uuid.UUID, name string) uuid.UUID {
	id := uuid.New()
	suite.Require().NoError(suite.queries.CreateSkill(suite.suiteCtx, db.CreateSkillParams{ID: id, Name: name, CoursePhaseID: coursePhaseID}))
	return id
}

func (suite *TeamServiceTestSuite) createCountryList(coursePhaseID uuid.UUID, name string, countries ...string) matchingDTO.ValueList {
	list, err := suite.matching.CreateValueList(suite.suiteCtx, coursePhaseID,
		matchingDTO.ValueListInput{Name: name, AttributeKey: "nationality", Values: countries})
	suite.Require().NoError(err)
	return list
}

func messages(problems []teamDTO.TeamImportError) []string {
	result := make([]string, 0, len(problems))
	for _, problem := range problems {
		result = append(result, problem.Message)
	}
	return result
}

func (suite *TeamServiceTestSuite) TestImportWithOnlyNames() {
	coursePhaseID := uuid.New()
	csv := "Name\nApollo\n\nHermes\n"

	preview := suite.importCSV(coursePhaseID, csv, true)
	suite.Empty(preview.Errors)
	suite.Equal(2, preview.Created)
	suite.Equal([]teamDTO.TeamImportProject{
		{Line: 2, Name: "Apollo", Constraints: []matchingDTO.ConstraintInput{}},
		{Line: 4, Name: "Hermes", Constraints: []matchingDTO.ConstraintInput{}},
	}, preview.Projects)
	suite.Empty(suite.teamsByName(coursePhaseID), "a dry run writes nothing")

	suite.Equal(preview, suite.importCSV(coursePhaseID, csv, false))
	teams := suite.teamsByName(coursePhaseID)
	suite.Require().Len(teams, 2)
	suite.Nil(teams["Apollo"].MinSize)
	suite.Empty(suite.constraints(coursePhaseID))
}

func (suite *TeamServiceTestSuite) TestImportWithNamesAndDescriptions() {
	coursePhaseID := uuid.New()
	result := suite.importCSV(coursePhaseID, "\uFEFFname;description;min_size;Max Size\nApollo;\"Build a rocket.\nSecond line; still the description\";2;4\nHermes;;;\n", false)
	suite.Empty(result.Errors)

	teams := suite.teamsByName(coursePhaseID)
	suite.Equal("Build a rocket.\nSecond line; still the description", teams["Apollo"].Description)
	suite.Equal(2, *teams["Apollo"].MinSize)
	suite.Equal(4, *teams["Apollo"].MaxSize)
	suite.Equal("", teams["Hermes"].Description)
}

func (suite *TeamServiceTestSuite) TestImportConstraintColumns() {
	coursePhaseID := uuid.New()
	pythonID := suite.createSkill(coursePhaseID, "Python")
	suite.core.setStudyPrograms(map[string]string{"name": "Informatics", "shortName": "IN"}, map[string]string{"name": "Information Systems"})
	suite.core.setAnswers(coursePhaseID,
		[]map[string]any{multiAnswer("german", "B1/B2"), multiAnswer("experience", "Data Analysis", "Kotlin"), textAnswer("city", "Munich")},
		[]map[string]any{multiAnswer("german", "Native")},
	)
	csv := "name,gender,gender count,nationality,~study_program,~study_program,~study_program count,study_degree,semester,level,skill:python,question:german,question:german count,question:city,device,skills\n" +
		"Apollo,female,2+,\"Germany, FR\",IN,Information Systems,1-3,master,3,good,<= 2,B2,all,munich,MacBook,Data Analysis\n" +
		"Hermes,diverse,none,,,,,,,,,,,,,\n" +
		"Zeus,male,no preference,,,,,,,,,= Native,-2,,,\n"

	result := suite.importCSV(coursePhaseID, csv, false)
	suite.Require().Empty(result.Errors)
	suite.Equal(3, result.Created)
	suite.Equal(13, result.Constraints)
	suite.ElementsMatch([]string{
		"column question:german: B2 counts as B1/B2 or better, the question asks for B1/B2",
		"column device: no student has \"MacBook\" yet",
	}, messages(result.Warnings))

	teams := suite.teamsByName(coursePhaseID)
	byTeam := make(map[uuid.UUID]map[string]db.MatchingConstraint)
	for _, constraint := range suite.constraints(coursePhaseID) {
		suite.Equal(matchingDTO.OriginProject, constraint.Origin)
		suite.Equal(matchingDTO.SourceImport, constraint.Source)
		suite.True(constraint.Active)
		if byTeam[constraint.TeamIds[0]] == nil {
			byTeam[constraint.TeamIds[0]] = make(map[string]db.MatchingConstraint)
		}
		byTeam[constraint.TeamIds[0]][constraint.AttributeKey] = constraint
	}

	apollo := byTeam[teams["Apollo"].ID]
	suite.Len(apollo, 11)
	suite.Equal("female", apollo["gender"].AttributeValue)
	suite.EqualValues(2, apollo["gender"].MinCount.Int32)
	suite.False(apollo["gender"].MaxCount.Valid)
	suite.Equal("in", apollo["nationality"].Operator)
	suite.Equal([]string{"DE", "FR"}, apollo["nationality"].AttributeValues)
	suite.Equal([]string{"Informatics", "Information Systems"}, apollo["studyProgram"].AttributeValues, "repeated columns merge into one list")
	suite.False(apollo["studyProgram"].Hard)
	suite.EqualValues(10, apollo["studyProgram"].Weight)
	suite.EqualValues(3, apollo["studyProgram"].MaxCount.Int32)
	suite.Equal("master", apollo["studyDegree"].AttributeValue)
	suite.Equal("gte", apollo["semester"].Operator)
	suite.Equal("3", apollo["semester"].AttributeValue)
	suite.Equal("4", apollo["level"].AttributeValue)
	suite.Equal("lte", apollo[matching.SkillKeyPrefix+pythonID.String()].Operator)
	suite.Equal("2", apollo[matching.SkillKeyPrefix+pythonID.String()].AttributeValue)
	suite.Equal("4", apollo["answer:german"].AttributeValue)
	suite.True(apollo["answer:german"].Every)
	suite.Equal("munich", apollo["answer:city"].AttributeValue)
	suite.Equal("MacBook", apollo["device"].AttributeValue)
	suite.Equal("eq", apollo["answer:experience"].Operator, "an application answer in the skills column")
	suite.Equal("Data Analysis", apollo["answer:experience"].AttributeValue)

	hermes := byTeam[teams["Hermes"].ID]
	suite.Len(hermes, 1)
	suite.EqualValues(0, hermes["gender"].MaxCount.Int32)
	suite.False(hermes["gender"].MinCount.Valid)

	zeus := byTeam[teams["Zeus"].ID]
	suite.Len(zeus, 1, "no preference adds no constraint")
	suite.Equal("eq", zeus["answer:german"].Operator)
	suite.Equal("7", zeus["answer:german"].AttributeValue)
	suite.EqualValues(2, zeus["answer:german"].MaxCount.Int32)
}

func (suite *TeamServiceTestSuite) TestImportSkillsColumn() {
	coursePhaseID := uuid.New()
	pythonID := suite.createSkill(coursePhaseID, "Python")
	suite.core.setAnswers(coursePhaseID, []map[string]any{multiAnswer("experience", "Data Analysis")})

	result := suite.importCSV(coursePhaseID, "name,~skills,~skills count\nApollo,\"Python, Data Analysis (Good)\",2+\n", false)
	suite.Require().Empty(result.Errors)
	suite.Equal([]string{"column ~skills: Data Analysis is an answer of \"experience\", which has no level, so (Good) is ignored"}, messages(result.Warnings))
	suite.Require().Len(result.Projects, 1)
	constraints := result.Projects[0].Constraints
	suite.Require().Len(constraints, 2)
	suite.Equal(matching.SkillKeyPrefix+pythonID.String(), constraints[0].AttributeKey)
	suite.Equal("4", constraints[0].Value, "a skill without a level means at least Good")
	suite.Equal(2, *constraints[0].Min)
	suite.False(constraints[0].Hard)
	suite.Equal("answer:experience", constraints[1].AttributeKey)

	result = suite.importCSV(coursePhaseID, "name,skills\nApollo,Rust\nHermes,Python (great)\n", false)
	suite.Equal([]teamDTO.TeamImportError{
		{Line: 2, Message: "column skills: \"Rust\" is neither a survey skill nor an answer of the application. Valid skills are Python"},
		{Line: 3, Message: "column skills: \"great\" is not a level. Use Very bad, Bad, OK, Good, Very good or 1 to 5"},
	}, result.Errors)
}

func (suite *TeamServiceTestSuite) TestImportCountryLists() {
	coursePhaseID := uuid.New()
	result := suite.importCSV(coursePhaseID, "name,country_list\nApollo,yes\n", false)
	suite.Equal([]string{"column country_list: yes needs exactly one country list in Settings, the phase has 0. Name the list instead"}, messages(result.Errors))

	embargo := suite.createCountryList(coursePhaseID, "Embargo", "RU")
	result = suite.importCSV(coursePhaseID, "name,country_list\nApollo,yes\nHermes,no\nZeus,\n", false)
	suite.Require().Empty(result.Errors)
	suite.Equal(1, result.Constraints)
	rows := suite.constraints(coursePhaseID)
	suite.Require().Len(rows, 1)
	suite.Equal("nationality", rows[0].AttributeKey)
	suite.Equal("inList", rows[0].Operator)
	suite.Equal(embargo.ID.String(), rows[0].AttributeValue)
	suite.EqualValues(0, rows[0].MaxCount.Int32)
	suite.True(rows[0].Hard)

	other := suite.createCountryList(coursePhaseID, "Export control", "KP")
	result = suite.importCSV(coursePhaseID, "name,country_list\nApollo,export control\nHermes,yes\nZeus,Nowhere\n", false)
	suite.Equal([]teamDTO.TeamImportError{
		{Line: 3, Message: "column country_list: yes needs exactly one country list in Settings, the phase has 2. Name the list instead"},
		{Line: 4, Message: "column country_list: there is no country list \"Nowhere\". Valid lists are Embargo, Export control"},
	}, result.Errors)

	result = suite.importCSV(coursePhaseID, "name,country_list\nApollo,export control\n", false)
	suite.Require().Empty(result.Errors)
	rows = suite.constraints(coursePhaseID)
	suite.Require().Len(rows, 1, "the new import replaces the list of the old one")
	suite.Equal(other.ID.String(), rows[0].AttributeValue)
}

func (suite *TeamServiceTestSuite) TestImportReportsEveryProblemAndWritesNothing() {
	coursePhaseID := uuid.New()
	suite.core.setStudyPrograms(map[string]string{"name": "Informatics"})
	result := suite.importCSV(coursePhaseID,
		"name,min_size,max_size,gender,gender count,study_program,semester,notes\n"+
			"Apollo,1,3,female,1,,,\n"+
			"Hermes,x,3,,,,,\n"+
			"apollo,,,,,,,\n"+
			"Zeus,4,2,,,,,\n"+
			"Ares,,,female,5-1,,,\n"+
			"Hera,,,robot,,Physics,,\n"+
			",,,,,,third,\n", false)

	suite.Equal([]teamDTO.TeamImportError{
		{Line: 3, Message: "min_size: \"x\" is not a whole number"},
		{Line: 4, Message: "project \"apollo\" is listed more than once"},
		{Line: 5, Message: "min_size must be 0 or more, max_size 1 or more and not below min_size"},
		{Line: 6, Message: "column gender count: \"5-1\" counts from more to fewer"},
		{Line: 7, Message: "column gender: \"robot\" is not a gender. Use male, female, diverse or prefer_not_to_say"},
		{Line: 7, Message: "column study_program: \"Physics\" is not on the study program list. Valid names are Informatics, or Other"},
		{Line: 8, Message: "the project name is missing"},
		{Line: 8, Message: "column semester: \"third\" is not a whole number"},
	}, result.Errors)
	suite.Equal([]string{"column notes is not part of the format and is ignored"}, messages(result.Warnings))
	suite.Empty(result.Projects)
	suite.Empty(suite.teamsByName(coursePhaseID))
	suite.Empty(suite.constraints(coursePhaseID))
}

func (suite *TeamServiceTestSuite) TestImportQuestionColumnsBeforeAnyStudent() {
	coursePhaseID := uuid.New()
	suite.core.setQuestions(coursePhaseID,
		question("German proficiency", "multiselect", "A1/A2", "B1/B2", "C1/C2", "Native"),
		question("Platform", "multiselect", "iOS", "Android"),
		question("City", "text"),
	)
	csv := "name,question:German proficiency,question:German proficiency count,question:platform,question:city\n" +
		"Apollo,B2,all,android,Munich\n"

	result := suite.importCSV(coursePhaseID, csv, false)
	suite.Require().Empty(result.Errors)
	suite.Equal(3, result.Constraints)
	suite.ElementsMatch([]string{
		"column question:German proficiency: B2 counts as B1/B2 or better, the question asks for B1/B2",
		"column question:city: no student has \"Munich\" yet",
	}, messages(result.Warnings), "an option of the question needs no student who chose it")

	var rules []string
	for _, constraint := range suite.constraints(coursePhaseID) {
		rules = append(rules, constraint.Operator+" "+constraint.AttributeValue)
	}
	suite.ElementsMatch([]string{"gte 4", "eq Android", "eq munich"}, rules)

	result = suite.importCSV(coursePhaseID, "name,question:Motivation\nHermes,x\n", true)
	suite.Equal([]teamDTO.TeamImportError{
		{Line: 1, Message: "column question:Motivation: the application exports no question with this title to this phase. Valid titles are City, German proficiency, Platform"},
	}, result.Errors)

	result = suite.importCSV(coursePhaseID, "name,question:Platform\nHermes,Androd\n", true)
	suite.Equal([]string{"column question:Platform: \"Androd\" is not a value of Platform. Valid values are Android, iOS"}, messages(result.Errors))
}

func (suite *TeamServiceTestSuite) TestImportHeaderProblems() {
	coursePhaseID := uuid.New()
	suite.createSkill(coursePhaseID, "Python")
	result := suite.importCSV(coursePhaseID, "description,gender count,skill:rust,question:unknown,~name,country_list count,country_list\nx,1,,,,,\n", false)
	suite.Equal([]teamDTO.TeamImportError{
		{Line: 1, Message: "column country_list count: a country list takes no count, it allows no member from the list"},
		{Line: 1, Message: "column gender count has no column it counts"},
		{Line: 1, Message: "column question:unknown: the application exports no question with this title to this phase"},
		{Line: 1, Message: "column skill:rust: the survey has no skill \"rust\". Valid skills are Python"},
		{Line: 1, Message: "column ~name: name takes no ~ and no count column"},
		{Line: 1, Message: "the header needs a name column"},
	}, result.Errors)

	result = suite.importCSV(coursePhaseID, "", false)
	suite.Equal([]teamDTO.TeamImportError{{Line: 1, Message: "the file is empty"}}, result.Errors)
}

func (suite *TeamServiceTestSuite) TestImportReplacesOnlyImportedConstraints() {
	coursePhaseID := uuid.New()
	suite.importCSV(coursePhaseID, "name,description,min_size,max_size,gender\nApollo,Rockets,1,3,female\nHermes,,,,male\n", false)
	apollo := suite.teamsByName(coursePhaseID)["Apollo"]
	// Added by hand in Settings and while matching
	for _, origin := range []string{matchingDTO.OriginProject, matchingDTO.OriginMatching} {
		_, err := suite.queries.CreateMatchingConstraint(suite.suiteCtx, db.CreateMatchingConstraintParams{
			ID: uuid.New(), CoursePhaseID: coursePhaseID, TeamIds: []uuid.UUID{apollo.ID}, AttributeKey: "device",
			Operator: "eq", AttributeValue: "MacBook", MinCount: matching.Int4(new(1)), Hard: true, Weight: 10,
			Origin: origin, Source: matchingDTO.SourceManual, Active: true,
		})
		suite.Require().NoError(err)
	}

	result := suite.importCSV(coursePhaseID, "name,nationality\n apollo ,DE\n", false)
	suite.Require().Empty(result.Errors)
	suite.Equal(1, result.Updated)
	suite.Equal(0, result.Created)
	suite.True(result.Projects[0].Exists)

	teams := suite.teamsByName(coursePhaseID)
	suite.Require().Contains(teams, "apollo", "the name is taken from the file")
	suite.Equal(apollo.ID, teams["apollo"].ID)
	suite.Equal("Rockets", teams["apollo"].Description, "without the column the description stays")
	suite.Equal(3, *teams["apollo"].MaxSize, "without the column the size stays")

	var apolloKeys []string
	hermesConstraints := 0
	for _, constraint := range suite.constraints(coursePhaseID) {
		if constraint.TeamIds[0] == apollo.ID {
			apolloKeys = append(apolloKeys, constraint.Origin+"/"+constraint.Source+"/"+constraint.AttributeKey)
		} else {
			hermesConstraints++
		}
	}
	suite.ElementsMatch([]string{"project/manual/device", "matching/manual/device", "project/import/nationality"}, apolloKeys)
	suite.Equal(1, hermesConstraints, "a project the file does not name keeps its constraints")

	suite.importCSV(coursePhaseID, "name,description,max_size\napollo,,\n", false)
	teams = suite.teamsByName(coursePhaseID)
	suite.Equal("", teams["apollo"].Description, "an empty cell in a present column clears the description")
	suite.Nil(teams["apollo"].MaxSize)
}

func (suite *TeamServiceTestSuite) TestImportStudyProgramsWithoutCoreList() {
	coursePhaseID := uuid.New()
	suite.core.setStudyPrograms()
	result := suite.importCSV(coursePhaseID, "name,study_program\nApollo,Underwater Basket Weaving\n", true)
	suite.Require().Empty(result.Errors)
	suite.Equal("Underwater Basket Weaving", result.Projects[0].Constraints[0].Value, "without core's list the value stays as written")
}

func (suite *TeamServiceTestSuite) TestTeamSizesAreValidated() {
	coursePhaseID := uuid.New()
	err := suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"Apollo"}, coursePhaseID, new(5), new(2), "")
	suite.ErrorIs(err, ErrInvalidTeamSize)
	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"Apollo"}, coursePhaseID, new(2), new(5), ""))

	apollo := suite.teamsByName(coursePhaseID)["Apollo"]
	suite.Equal(5, *apollo.MaxSize)
	suite.ErrorIs(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, apollo.ID, "Apollo", nil, new(0), nil), ErrInvalidTeamSize)
	suite.ErrorIs(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, apollo.ID, "Apollo", nil, new(math.MaxInt32+1), nil), ErrInvalidTeamSize)
	suite.Require().NoError(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, apollo.ID, "Apollo", nil, nil, nil))
	suite.Nil(suite.teamsByName(coursePhaseID)["Apollo"].MaxSize, "PUT replaces the sizes")
}

func TestClip(t *testing.T) {
	assert.Equal(t, "Apollo", clip("Apollo"))
	assert.Equal(t, strings.Repeat("ä", maxEchoedLength), clip(strings.Repeat("ä", maxEchoedLength)))
	assert.Equal(t, strings.Repeat("ä", maxEchoedLength)+"...", clip(strings.Repeat("ä", maxEchoedLength+1)))
}

func TestReadCSVLimits(t *testing.T) {
	_, _, err := readCSV("name" + strings.Repeat(",x", maxImportColumns-1) + "\n")
	assert.NoError(t, err)
	_, _, err = readCSV("name" + strings.Repeat(",x", maxImportColumns) + "\n")
	var problem lineError
	require.ErrorAs(t, err, &problem)
	assert.Equal(t, "the file has 101 columns, an import takes at most 100", problem.message)

	_, _, err = readCSV("name\n" + strings.Repeat("a\n", matching.MaxTeamsPerPhase))
	assert.NoError(t, err)
	_, _, err = readCSV("name\n" + strings.Repeat("a\n", matching.MaxTeamsPerPhase+1))
	require.ErrorAs(t, err, &problem)
	assert.Equal(t, matching.MaxTeamsPerPhase+2, problem.line)
	assert.Contains(t, problem.message, "at most 500")
}

func (suite *TeamServiceTestSuite) TestImportCapsErrorsAndClipsEchoedText() {
	coursePhaseID := uuid.New()
	var content strings.Builder
	content.WriteString("name,g" + strings.Repeat("_", 2000) + "ender\n")
	for i := range 300 {
		fmt.Fprintf(&content, "p%d,x\n", i)
	}
	result := suite.importCSV(coursePhaseID, content.String(), true)

	suite.Require().Len(result.Errors, maxImportProblems+1)
	suite.Equal(101, result.Errors[maxImportProblems-1].Line)
	suite.Equal(teamDTO.TeamImportError{Line: 101, Message: "only the first 100 errors are shown, further ones are left out"}, result.Errors[maxImportProblems])
	header := clip("g" + strings.Repeat("_", 2000) + "ender")
	suite.Equal("column "+header+": \"x\" is not a gender. Use male, female, diverse or prefer_not_to_say", result.Errors[0].Message)
	suite.Empty(result.Projects)
}

func (suite *TeamServiceTestSuite) TestImportCapsWarningsButKeepsImporting() {
	coursePhaseID := uuid.New()
	var content strings.Builder
	content.WriteString("name,device\n")
	for i := range 150 {
		fmt.Fprintf(&content, "p%d,Typewriter\n", i)
	}
	result := suite.importCSV(coursePhaseID, content.String(), true)

	suite.Empty(result.Errors)
	suite.Require().Len(result.Warnings, maxImportProblems+1)
	suite.Equal("only the first 100 warnings are shown, further ones are left out", result.Warnings[maxImportProblems].Message)
	suite.Len(result.Projects, 150, "warnings do not stop the import")
}

func (suite *TeamServiceTestSuite) TestImportRefusesTooManyProjects() {
	coursePhaseID := uuid.New()
	names := make([]string, 0, matching.MaxTeamsPerPhase-1)
	for i := range matching.MaxTeamsPerPhase - 1 {
		names = append(names, fmt.Sprintf("Team %d", i))
	}
	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, names, coursePhaseID, nil, nil, ""))

	result := suite.importCSV(coursePhaseID, "name\nTeam 0\nApollo\nHermes\nZeus\n", true)
	suite.Equal([]teamDTO.TeamImportError{{Line: 4, Message: "a course phase has at most 500 projects, this one would get more"}}, result.Errors)

	result = suite.importCSV(coursePhaseID, "name\nTeam 0\nApollo\n", false)
	suite.Empty(result.Errors)
	suite.Len(suite.teamsByName(coursePhaseID), matching.MaxTeamsPerPhase)
}

func (suite *TeamServiceTestSuite) TestImportRefusesTooManyConstraints() {
	coursePhaseID := uuid.New()
	suite.Require().Empty(suite.importCSV(coursePhaseID, "name,gender\nApollo,female\nHermes,\n", false).Errors)
	hermes := suite.teamsByName(coursePhaseID)["Hermes"]
	for range matching.MaxConstraintsPerPhase - 1 {
		_, err := suite.queries.CreateMatchingConstraint(suite.suiteCtx, db.CreateMatchingConstraintParams{
			ID: uuid.New(), CoursePhaseID: coursePhaseID, TeamIds: []uuid.UUID{hermes.ID}, AttributeKey: "gender",
			Operator: "eq", AttributeValue: "male", MinCount: matching.Int4(new(1)), Hard: true, Weight: 10,
			Origin: matchingDTO.OriginProject, Source: matchingDTO.SourceManual, Active: true,
		})
		suite.Require().NoError(err)
	}

	result := suite.importCSV(coursePhaseID, "name,gender\nApollo,male\n", true)
	suite.Empty(result.Errors, "the constraint an earlier import set is replaced, so it does not count")

	result = suite.importCSV(coursePhaseID, "name,gender\nApollo,male\nZeus,female\n", true)
	suite.Equal([]teamDTO.TeamImportError{{Line: 3, Message: "a course phase has at most 1000 constraints, this one would get more"}}, result.Errors)
}

func (suite *TeamServiceTestSuite) TestImportRefusesTooManyValuesInACell() {
	coursePhaseID := uuid.New()
	result := suite.importCSV(coursePhaseID, "name,device\nApollo,\""+strings.Repeat("Typewriter,", maxImportItems)+"Abacus\"\n", false)
	suite.Equal([]teamDTO.TeamImportError{{Line: 2, Message: "column device: a cell lists at most 200 values"}}, result.Errors)
	suite.Empty(suite.teamsByName(coursePhaseID))
}

func (suite *TeamServiceTestSuite) TestImportStopsAtTooManyConstraintsInTheFile() {
	coursePhaseID := uuid.New()
	suite.createSkill(coursePhaseID, "Python")
	skills := "\"" + strings.TrimSuffix(strings.Repeat("Python,", maxImportItems), ",") + "\""
	var content strings.Builder
	content.WriteString("name,skills\n")
	for i := range 10 {
		fmt.Fprintf(&content, "p%d,%s\n", i, skills)
	}
	result := suite.importCSV(coursePhaseID, content.String(), true)
	suite.Equal([]teamDTO.TeamImportError{{Line: 7, Message: "a course phase has at most 1000 constraints, this file has more"}}, result.Errors)
}

func (suite *TeamServiceTestSuite) TestImportChecksTheProjectNameLength() {
	coursePhaseID := uuid.New()
	result := suite.importCSV(coursePhaseID, "name\n"+strings.Repeat("a", MaxTeamNameLength)+"\n"+strings.Repeat("b", MaxTeamNameLength+1)+"\n", true)
	suite.Equal([]teamDTO.TeamImportError{{Line: 3, Message: "the project name has more than 200 characters"}}, result.Errors)
}
