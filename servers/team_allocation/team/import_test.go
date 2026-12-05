package teams

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/team/teamDTO"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseImportColumn(t *testing.T) {
	tests := map[string]importColumn{
		"device=MacBook":         {key: "device", operator: "eq", value: "MacBook", hard: true},
		"~nationality = German":  {key: "nationality", operator: "eq", value: "German"},
		"gender!=male":           {key: "gender", operator: "neq", value: "male", hard: true},
		"semester>=4":            {key: "semester", operator: "gte", value: "4", hard: true},
		"level<=2":               {key: "level", operator: "lte", value: "2", hard: true},
		"teamSize":               {key: "teamSize", operator: "eq", hard: true},
		"skill:abc>=4":           {key: "skill:abc", operator: "gte", value: "4", hard: true},
		"answer:q1=Yes, please!": {key: "answer:q1", operator: "eq", value: "Yes, please!", hard: true},
	}
	for header, expected := range tests {
		t.Run(header, func(t *testing.T) {
			column, err := parseImportColumn(header)
			require.NoError(t, err)
			assert.Equal(t, expected, column)
		})
	}
	_, err := parseImportColumn("=x")
	assert.Error(t, err)
}

func TestParseRange(t *testing.T) {
	tests := map[string][2]*int{
		"3":   {new(3), new(3)},
		"2-4": {new(2), new(4)},
		"2-":  {new(2), nil},
		"-4":  {nil, new(4)},
	}
	for value, expected := range tests {
		minCount, maxCount, err := parseRange(value)
		require.NoError(t, err, value)
		assert.Equal(t, expected[0], minCount, value)
		assert.Equal(t, expected[1], maxCount, value)
	}
	for _, value := range []string{"-", "a", "1-b", "99999999999"} {
		_, _, err := parseRange(value)
		assert.Error(t, err, value)
	}
}

func TestParseImportHeader(t *testing.T) {
	acceptAll := func(string) error { return nil }
	_, problems, err := parseImportHeader([]string{"team", "minSize", "maxSize"}, acceptAll)
	require.NoError(t, err)
	assert.Len(t, problems, 1)

	unknown := func(key string) error {
		if key == "shoeSize" {
			return fmt.Errorf("%w: unknown attribute %s", matching.ErrInvalidInput, key)
		}
		return nil
	}
	columns, problems, err := parseImportHeader([]string{"Name", " minSize", "MAXSIZE", "gender=female", "shoeSize>=42"}, unknown)
	require.NoError(t, err)
	assert.Len(t, columns, 1)
	assert.Equal(t, []string{"column shoeSize>=42: unknown attribute shoeSize"}, problems)

	coreDown := errors.New("core is down")
	_, _, err = parseImportHeader([]string{"name", "minSize", "maxSize", "answer:q=1"}, func(string) error { return coreDown })
	assert.ErrorIs(t, err, coreDown, "a failed lookup is no problem of the CSV")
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

func (suite *TeamServiceTestSuite) TestImportTeamsCreatesTeamsWithConstraints() {
	coursePhaseID := uuid.New()
	csv := "\ufeffname,minSize,maxSize,gender=female,~device=MacBook,teamSize\n" +
		"Apollo,3,5,1-,2,\n" +
		"\n" +
		"Hermes,,6,,,4-6\n"

	preview := suite.importCSV(coursePhaseID, csv, true)
	suite.Equal(teamDTO.TeamImportResult{Created: 2, Constraints: 3, Errors: []teamDTO.TeamImportError{}}, preview)
	suite.Empty(suite.teamsByName(coursePhaseID), "a dry run writes nothing")

	suite.Equal(preview, suite.importCSV(coursePhaseID, csv, false))
	teams := suite.teamsByName(coursePhaseID)
	suite.Require().Len(teams, 2)
	suite.Equal(3, *teams["Apollo"].MinSize)
	suite.Equal(5, *teams["Apollo"].MaxSize)
	suite.Nil(teams["Hermes"].MinSize)

	byKey := make(map[string]db.MatchingConstraint)
	for _, constraint := range suite.constraints(coursePhaseID) {
		suite.Equal("project", constraint.Origin)
		suite.Len(constraint.TeamIds, 1)
		byKey[constraint.AttributeKey] = constraint
	}
	suite.Require().Len(byKey, 3)
	suite.Equal(teams["Apollo"].ID, byKey["gender"].TeamIds[0])
	suite.True(byKey["gender"].Hard)
	suite.EqualValues(1, byKey["gender"].MinCount.Int32)
	suite.False(byKey["gender"].MaxCount.Valid)
	suite.False(byKey["device"].Hard)
	suite.EqualValues(10, byKey["device"].Weight)
	suite.EqualValues(2, byKey["device"].MaxCount.Int32)
	suite.Equal(teams["Hermes"].ID, byKey["teamSize"].TeamIds[0])
	suite.EqualValues(4, byKey["teamSize"].MinCount.Int32)
	suite.EqualValues(6, byKey["teamSize"].MaxCount.Int32)
}

func (suite *TeamServiceTestSuite) TestImportTeamsWritesNothingWhenARowIsWrong() {
	coursePhaseID := uuid.New()
	result := suite.importCSV(coursePhaseID,
		"name,minSize,maxSize,gender=female\n"+
			"Apollo,1,3,1\n"+
			"Hermes,x,3,\n"+
			"apollo,,,\n"+
			"Zeus,4,2,\n"+
			"Ares,,,5-1\n", false)

	lines := make([]int, 0, len(result.Errors))
	for _, importError := range result.Errors {
		lines = append(lines, importError.Line)
	}
	suite.Equal([]int{3, 4, 5, 6}, lines)
	suite.Empty(suite.teamsByName(coursePhaseID))
	suite.Empty(suite.constraints(coursePhaseID))

	result = suite.importCSV(coursePhaseID, "name,minSize,maxSize,gender=female,device=MacBook\nApollo,,,,x\nHermes,,,,3-1\n", false)
	suite.Require().Len(result.Errors, 2)
	suite.Contains(result.Errors[0].Message, "column device=MacBook", "the empty gender cell does not shift the column")
	suite.Contains(result.Errors[1].Message, "column device=MacBook")

	result = suite.importCSV(coursePhaseID, "name,minSize,maxSize,shoeSize=42\nApollo,,,1\n", false)
	suite.Require().Len(result.Errors, 1)
	suite.Equal(1, result.Errors[0].Line)
}

func (suite *TeamServiceTestSuite) TestImportTeamsUpdatesExistingTeamsAndReplacesTheirConstraints() {
	coursePhaseID := uuid.New()
	suite.importCSV(coursePhaseID, "name,minSize,maxSize,gender=female\nApollo,1,3,1\nHermes,,,2\n", false)
	apollo := suite.teamsByName(coursePhaseID)["Apollo"]
	_, err := suite.queries.CreateMatchingConstraint(suite.suiteCtx, db.CreateMatchingConstraintParams{
		ID: uuid.New(), CoursePhaseID: coursePhaseID, TeamIds: []uuid.UUID{apollo.ID}, AttributeKey: "device",
		Operator: "eq", AttributeValue: "MacBook", MinCount: matching.Int4(new(1)), Hard: true, Weight: 10, Origin: "matching", Active: true,
	})
	suite.Require().NoError(err)

	result := suite.importCSV(coursePhaseID, "name,minSize,maxSize\n apollo ,2,4\n", false)
	suite.Equal(1, result.Updated)
	suite.Equal(0, result.Created)

	teams := suite.teamsByName(coursePhaseID)
	suite.Require().Contains(teams, "apollo", "the name is taken from the CSV")
	suite.Equal(apollo.ID, teams["apollo"].ID)
	suite.Equal(2, *teams["apollo"].MinSize)

	remaining := make(map[uuid.UUID]string)
	for _, constraint := range suite.constraints(coursePhaseID) {
		remaining[constraint.TeamIds[0]] = constraint.Origin
	}
	suite.Len(remaining, 2, "Hermes keeps its constraint, Apollo only the one added while matching")
	suite.Equal("matching", remaining[apollo.ID])
	suite.Contains(remaining, teams["Hermes"].ID)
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
