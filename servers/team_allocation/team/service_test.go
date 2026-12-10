package teams

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type TeamServiceTestSuite struct {
	suite.Suite
	suiteCtx    context.Context
	cleanup     func()
	queries     *db.Queries
	teamService *TeamsService
	matching    *matching.MatchingService
	core        *fakeCore
}

func (suite *TeamServiceTestSuite) SetupSuite() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/teams.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.queries = testDB.Queries
	// The matching service reads the core address when it is built
	suite.core = newFakeCore()
	previousCore, hadCore := os.LookupEnv("SERVER_CORE_HOST")
	suite.Require().NoError(os.Setenv("SERVER_CORE_HOST", suite.core.server.URL))
	suite.matching = matching.NewMatchingService(*testDB.Queries, testDB.Conn)
	if hadCore {
		suite.Require().NoError(os.Setenv("SERVER_CORE_HOST", previousCore))
	} else {
		suite.Require().NoError(os.Unsetenv("SERVER_CORE_HOST"))
	}
	suite.teamService = NewTeamsService(*testDB.Queries, testDB.Conn, suite.matching)
}

func (suite *TeamServiceTestSuite) TearDownSuite() {
	if suite.core != nil {
		suite.core.server.Close()
	}
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *TeamServiceTestSuite) SetupTest() {
	suite.core.setStudyPrograms()
}

func (suite *TeamServiceTestSuite) TestGetAllTeams() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")

	teams, err := suite.teamService.GetAllTeams(suite.suiteCtx, coursePhaseID, false)
	assert.NoError(suite.T(), err)
	assert.GreaterOrEqual(suite.T(), len(teams), 0, "Expected at least zero teams")

	for _, team := range teams {
		assert.NotEmpty(suite.T(), team.ID, "Team ID should not be empty")
		assert.NotEmpty(suite.T(), team.Name, "Team name should not be empty")
	}
}

func (suite *TeamServiceTestSuite) TestGetAllTeamsNonExistentCoursePhase() {
	nonExistentID := uuid.New()

	teams, err := suite.teamService.GetAllTeams(suite.suiteCtx, nonExistentID, false)
	assert.NoError(suite.T(), err, "Should not error for non-existent course phase")
	assert.Equal(suite.T(), 0, len(teams), "Should return empty list for non-existent course phase")
}

func (suite *TeamServiceTestSuite) TestGetTeamByID() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	teamID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")

	team, err := suite.teamService.GetTeamByID(suite.suiteCtx, coursePhaseID, teamID)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), teamID, team.ID, "Team ID should match")
	assert.Equal(suite.T(), "Team Alpha", team.Name, "Team name should match")
}

func (suite *TeamServiceTestSuite) TestGetTeamByIDNotFound() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	nonExistentID := uuid.New()

	_, err := suite.teamService.GetTeamByID(suite.suiteCtx, coursePhaseID, nonExistentID)
	assert.Error(suite.T(), err, "Should error for non-existent team")
}

func (suite *TeamServiceTestSuite) TestCreateNewTeams() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	newTeamNames := []string{"Team Epsilon", "Team Zeta", "Team Eta"}

	err := suite.teamService.CreateNewTeams(suite.suiteCtx, newTeamNames, coursePhaseID, nil, nil, "")
	assert.NoError(suite.T(), err)

	// Note: We can't easily verify the teams were created without calling GetAllTeams
	// which might have different behavior depending on allocations
}

func (suite *TeamServiceTestSuite) TestCreateNewTeamsEmptyList() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	emptyTeamNames := []string{}

	err := suite.teamService.CreateNewTeams(suite.suiteCtx, emptyTeamNames, coursePhaseID, nil, nil, "")
	assert.NoError(suite.T(), err, "Should not error for empty team list")
}

func (suite *TeamServiceTestSuite) TestUpdateTeamName() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	teamID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	newTeamName := "Updated Team Alpha"

	err := suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, teamID, newTeamName, nil, nil, nil)
	assert.NoError(suite.T(), err)

	// Verify the team was updated
	team, err := suite.teamService.GetTeamByID(suite.suiteCtx, coursePhaseID, teamID)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), newTeamName, team.Name, "Team name should be updated")
}

func (suite *TeamServiceTestSuite) TestProjectDescription() {
	coursePhaseID := uuid.New()
	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"Atlas"}, coursePhaseID, nil, nil, "Build a sensor network.\nSecond line."))
	teams, err := suite.teamService.GetAllTeams(suite.suiteCtx, coursePhaseID, false)
	suite.Require().NoError(err)
	suite.Require().Len(teams, 1)
	suite.Equal("Build a sensor network.\nSecond line.", teams[0].Description)

	// No description keeps the current one, an empty one clears it
	suite.Require().NoError(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, teams[0].ID, "Atlas II", nil, nil, nil))
	team, err := suite.teamService.GetTeamByID(suite.suiteCtx, coursePhaseID, teams[0].ID)
	suite.Require().NoError(err)
	suite.Equal("Atlas II", team.Name)
	suite.Equal("Build a sensor network.\nSecond line.", team.Description)
	suite.Require().NoError(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, teams[0].ID, "Atlas II", nil, nil, new("")))
	team, err = suite.teamService.GetTeamByID(suite.suiteCtx, coursePhaseID, teams[0].ID)
	suite.Require().NoError(err)
	suite.Empty(team.Description)

	// The limit counts characters, not bytes
	suite.NoError(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, teams[0].ID, "Atlas II", nil, nil, new(strings.Repeat("ä", MaxDescriptionLength))))
	tooLong := strings.Repeat("a", MaxDescriptionLength+1)
	suite.ErrorIs(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, teams[0].ID, "Atlas II", nil, nil, &tooLong), ErrDescriptionTooLong)
	suite.ErrorIs(suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"Boreas"}, coursePhaseID, nil, nil, tooLong), ErrDescriptionTooLong)
}

func (suite *TeamServiceTestSuite) TestUpdateTeamNameNonExistent() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	nonExistentID := uuid.New()
	newTeamName := "Non-existent Team"

	err := suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, nonExistentID, newTeamName, nil, nil, nil)
	assert.NoError(suite.T(), err, "UpdateTeam does not return error for non-existent team")
}

func (suite *TeamServiceTestSuite) TestDeleteTeam() {
	coursePhaseID := uuid.New()
	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"Team Omega"}, coursePhaseID, nil, nil, ""))
	teams, err := suite.teamService.GetAllTeams(suite.suiteCtx, coursePhaseID, false)
	suite.Require().NoError(err)
	suite.Require().Len(teams, 1)
	teamID := teams[0].ID
	// A placement in the draft alone does not keep the team: the student goes back to the pool.
	_, err = suite.teamService.conn.Exec(suite.suiteCtx,
		`INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3)`, coursePhaseID, uuid.New(), teamID)
	suite.Require().NoError(err)

	err = suite.teamService.DeleteTeam(suite.suiteCtx, coursePhaseID, teamID)
	assert.NoError(suite.T(), err)

	// Verify team is deleted
	_, err = suite.teamService.GetTeamByID(suite.suiteCtx, coursePhaseID, teamID)
	assert.Error(suite.T(), err, "Team should not exist after deletion")
}

func (suite *TeamServiceTestSuite) TestDeleteTeamWithSavedOrPublishedMembersIsRefused() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	// Team Beta has a saved allocation in the seed data.
	err := suite.teamService.DeleteTeam(suite.suiteCtx, coursePhaseID, uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"))
	suite.ErrorIs(err, ErrTeamHasMembers)

	otherPhase := uuid.New()
	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"Team Psi"}, otherPhase, nil, nil, ""))
	teams, err := suite.teamService.GetAllTeams(suite.suiteCtx, otherPhase, false)
	suite.Require().NoError(err)
	_, err = suite.teamService.conn.Exec(suite.suiteCtx,
		`INSERT INTO published_placement (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3)`, otherPhase, uuid.New(), teams[0].ID)
	suite.Require().NoError(err)
	suite.ErrorIs(suite.teamService.DeleteTeam(suite.suiteCtx, otherPhase, teams[0].ID), ErrTeamHasMembers)

	// Through another phase the guard says nothing about the team, and nothing is deleted
	suite.NoError(suite.teamService.DeleteTeam(suite.suiteCtx, uuid.New(), teams[0].ID))
	_, err = suite.teamService.GetTeamByID(suite.suiteCtx, otherPhase, teams[0].ID)
	suite.NoError(err)
}

func (suite *TeamServiceTestSuite) TestDeleteTeamNonExistent() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	nonExistentID := uuid.New()

	err := suite.teamService.DeleteTeam(suite.suiteCtx, coursePhaseID, nonExistentID)
	assert.NoError(suite.T(), err, "DeleteTeam does not return error for non-existent team")
}

func TestTeamServiceTestSuite(t *testing.T) {
	suite.Run(t, new(TeamServiceTestSuite))
}

func (suite *TeamServiceTestSuite) TestTeamNamesAreValidated() {
	coursePhaseID := uuid.New()
	for _, name := range []string{"", "  ", strings.Repeat("a", MaxTeamNameLength+1)} {
		suite.ErrorIs(suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"Apollo", name}, coursePhaseID, nil, nil, ""), ErrInvalidTeamName, name)
	}
	suite.Empty(suite.teamsByName(coursePhaseID), "a bad name writes nothing")

	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, []string{strings.Repeat("ä", MaxTeamNameLength)}, coursePhaseID, nil, nil, ""))
	teamID := suite.teamsByName(coursePhaseID)[strings.Repeat("ä", MaxTeamNameLength)].ID
	suite.ErrorIs(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, teamID, " ", nil, nil, nil), ErrInvalidTeamName)
	suite.ErrorIs(suite.teamService.UpdateTeam(suite.suiteCtx, coursePhaseID, teamID, strings.Repeat("a", MaxTeamNameLength+1), nil, nil, nil), ErrInvalidTeamName)
}

func (suite *TeamServiceTestSuite) TestTeamsPerPhaseAreLimited() {
	coursePhaseID := uuid.New()
	names := make([]string, 0, matching.MaxTeamsPerPhase)
	for i := range matching.MaxTeamsPerPhase {
		names = append(names, fmt.Sprintf("Team %d", i))
	}
	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, names[:10], coursePhaseID, nil, nil, ""))
	suite.Require().NoError(suite.teamService.CreateNewTeams(suite.suiteCtx, names[10:], coursePhaseID, nil, nil, ""))
	err := suite.teamService.CreateNewTeams(suite.suiteCtx, []string{"One too many"}, coursePhaseID, nil, nil, "")
	suite.ErrorIs(err, ErrTooManyTeams)
	suite.Contains(err.Error(), "500")
	suite.Len(suite.teamsByName(coursePhaseID), matching.MaxTeamsPerPhase)
}
