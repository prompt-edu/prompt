package survey

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type SurveyServiceTestSuite struct {
	suite.Suite
	suiteCtx      context.Context
	cleanup       func()
	surveyService *SurveyService
}

func (suite *SurveyServiceTestSuite) SetupSuite() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/survey.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.surveyService = NewSurveyService(*testDB.Queries, testDB.Conn, matching.NewMatchingService(*testDB.Queries, testDB.Conn))
}

func (suite *SurveyServiceTestSuite) TearDownSuite() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *SurveyServiceTestSuite) TestGetSurveyForm() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	_, err := suite.surveyService.conn.Exec(suite.suiteCtx,
		`UPDATE team SET description = 'What the project is about' WHERE course_phase_id = $1`, coursePhaseID)
	suite.Require().NoError(err)

	surveyForm, err := suite.surveyService.GetSurveyForm(suite.suiteCtx, coursePhaseID)
	assert.NoError(suite.T(), err)
	assert.Greater(suite.T(), len(surveyForm.Teams), 0, "Should return teams")
	assert.Equal(suite.T(), "What the project is about", surveyForm.Teams[0].Description, "students read the description when they rank")
	assert.GreaterOrEqual(suite.T(), len(surveyForm.Skills), 0, "Should return skills")
	assert.NotZero(suite.T(), surveyForm.Deadline, "Should have a deadline")
}

func (suite *SurveyServiceTestSuite) TestGetSurveyFormNonExistentCoursePhase() {
	nonExistentID := uuid.New()

	_, err := suite.surveyService.GetSurveyForm(suite.suiteCtx, nonExistentID)
	assert.Error(suite.T(), err, "Should error for non-existent course phase")
}

func (suite *SurveyServiceTestSuite) TestGetSurveyTimeframe() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")

	timeframe, err := suite.surveyService.GetSurveyTimeframe(suite.suiteCtx, coursePhaseID)
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), timeframe.TimeframeSet, "Timeframe should be set")
	assert.NotZero(suite.T(), timeframe.SurveyStart, "Should have a start time")
	assert.NotZero(suite.T(), timeframe.SurveyDeadline, "Should have a deadline")
}

func (suite *SurveyServiceTestSuite) TestGetSurveyTimeframeNonExistent() {
	nonExistentID := uuid.New()

	timeframe, err := suite.surveyService.GetSurveyTimeframe(suite.suiteCtx, nonExistentID)
	assert.NoError(suite.T(), err, "Should not error for non-existent timeframe")
	assert.False(suite.T(), timeframe.TimeframeSet, "Timeframe should not be set")
}

func (suite *SurveyServiceTestSuite) TestSetSurveyTimeframePreservesInstantForNonUTCZone() {
	berlin, err := time.LoadLocation("Europe/Berlin")
	assert.NoError(suite.T(), err)

	coursePhaseID := uuid.New()
	start := time.Date(2026, 1, 15, 12, 34, 56, 123456000, berlin)
	deadline := start.Add(48 * time.Hour)

	err = suite.surveyService.SetSurveyTimeframe(suite.suiteCtx, coursePhaseID, start, deadline)
	assert.NoError(suite.T(), err)

	timeframe, err := suite.surveyService.GetSurveyTimeframe(suite.suiteCtx, coursePhaseID)
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), start.Equal(timeframe.SurveyStart))
	assert.True(suite.T(), deadline.Equal(timeframe.SurveyDeadline))
}

func (suite *SurveyServiceTestSuite) TestParallelSubmissionsKeepOneRanking() {
	coursePhaseID := uuid.New()
	studentID := uuid.New()
	teamIDs := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	for i, teamID := range teamIDs {
		_, err := suite.surveyService.conn.Exec(suite.suiteCtx,
			`INSERT INTO team (id, name, course_phase_id) VALUES ($1, $2, $3)`, teamID, fmt.Sprintf("Team %d", i), coursePhaseID)
		suite.Require().NoError(err)
	}
	suite.Require().NoError(suite.surveyService.SetSurveyTimeframe(suite.suiteCtx, coursePhaseID, time.Now().Add(-time.Hour), time.Now().Add(time.Hour)))

	// Disjoint team sets never collide on the primary key, so only the lock keeps them apart.
	submissions := []surveyDTO.StudentSurveyResponse{
		{TeamPreferences: []surveyDTO.StudentTeamPreferenceResponse{{TeamID: teamIDs[0], Preference: 1}, {TeamID: teamIDs[1], Preference: 2}}},
		{TeamPreferences: []surveyDTO.StudentTeamPreferenceResponse{{TeamID: teamIDs[2], Preference: 1}, {TeamID: teamIDs[3], Preference: 2}}},
	}

	for round := 0; round < 5; round++ {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(submission surveyDTO.StudentSurveyResponse) {
				defer wg.Done()
				assert.NoError(suite.T(), suite.surveyService.SubmitSurveyResponses(suite.suiteCtx, studentID, coursePhaseID, submission))
			}(submissions[i%2])
		}
		wg.Wait()

		stored, err := suite.surveyService.GetStudentSurveyResponses(suite.suiteCtx, studentID, coursePhaseID)
		suite.Require().NoError(err)
		matches := func(submission surveyDTO.StudentSurveyResponse) bool {
			return assert.ObjectsAreEqual(submission.TeamPreferences, sortedByPreference(stored.TeamPreferences))
		}
		suite.Truef(matches(submissions[0]) || matches(submissions[1]), "round %d stored %v", round, stored.TeamPreferences)
	}
}

func sortedByPreference(preferences []surveyDTO.StudentTeamPreferenceResponse) []surveyDTO.StudentTeamPreferenceResponse {
	sorted := slices.Clone(preferences)
	slices.SortFunc(sorted, func(a, b surveyDTO.StudentTeamPreferenceResponse) int { return int(a.Preference - b.Preference) })
	return sorted
}

func TestSurveyServiceTestSuite(t *testing.T) {
	suite.Run(t, new(SurveyServiceTestSuite))
}
