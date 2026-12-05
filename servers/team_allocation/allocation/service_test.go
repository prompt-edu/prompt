package allocation

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type AllocationServiceTestSuite struct {
	suite.Suite
	suiteCtx          context.Context
	cleanup           func()
	allocationService *AllocationService
}

func (suite *AllocationServiceTestSuite) SetupSuite() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/allocations.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.allocationService = NewAllocationService(*testDB.Queries, testDB.Conn, matching.NewMatchingService(*testDB.Queries, testDB.Conn))
	suite.allocationService.resolveParticipants = stubParticipants(tutorFreeParticip, deltaParticip, epsilonParticip, staffFreeParticip)
}

func (suite *AllocationServiceTestSuite) TearDownSuite() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *AllocationServiceTestSuite) TestGetAllAllocations() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")

	allocations, err := suite.allocationService.GetAllAllocations(suite.suiteCtx, coursePhaseID)
	assert.NoError(suite.T(), err)
	assert.Greater(suite.T(), len(allocations), 0, "Expected at least one allocation")

	for _, allocation := range allocations {
		assert.NotEmpty(suite.T(), allocation.CourseParticipationID, "CourseParticipationID should not be empty")
		assert.NotEmpty(suite.T(), allocation.TeamAllocation, "TeamAllocation should not be empty")
	}
}

func (suite *AllocationServiceTestSuite) TestGetAllAllocationsNonExistentCoursePhase() {
	nonExistentID := uuid.New()

	allocations, err := suite.allocationService.GetAllAllocations(suite.suiteCtx, nonExistentID)
	assert.NoError(suite.T(), err, "Should not error for non-existent course phase")
	assert.Equal(suite.T(), 0, len(allocations), "Should return empty list for non-existent course phase")
}

func (suite *AllocationServiceTestSuite) TestGetAllocationByCourseParticipationID() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	courseParticipationID := uuid.MustParse("99999999-9999-9999-9999-999999999991")
	expectedTeamID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")

	teamID, err := suite.allocationService.GetAllocationByCourseParticipationID(suite.suiteCtx, courseParticipationID, coursePhaseID)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), expectedTeamID, teamID, "Should return the correct team ID")
}

func (suite *AllocationServiceTestSuite) TestGetAllocationByCourseParticipationIDNotFound() {
	coursePhaseID := uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	nonExistentID := uuid.New()

	_, err := suite.allocationService.GetAllocationByCourseParticipationID(suite.suiteCtx, nonExistentID, coursePhaseID)
	assert.Error(suite.T(), err, "Should error for non-existent course participation")
}

func (suite *AllocationServiceTestSuite) TestGetAllocationByCourseParticipationIDWrongCoursePhase() {
	wrongCoursePhaseID := uuid.New()
	courseParticipationID := uuid.MustParse("99999999-9999-9999-9999-999999999991")

	_, err := suite.allocationService.GetAllocationByCourseParticipationID(suite.suiteCtx, courseParticipationID, wrongCoursePhaseID)
	assert.Error(suite.T(), err, "Should error for wrong course phase")
}

func (suite *AllocationServiceTestSuite) TestUpsertAllocationCreatesAndMoves() {
	phaseID := uuid.MustParse(writePhase)
	participantID := uuid.MustParse(staffFreeParticip)

	err := suite.allocationService.UpsertAllocation(suite.suiteCtx, "", "", phaseID, participantID, uuid.MustParse(teamDelta))
	assert.NoError(suite.T(), err)

	teamID, err := suite.allocationService.GetAllocationByCourseParticipationID(suite.suiteCtx, participantID, phaseID)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), uuid.MustParse(teamDelta), teamID)

	err = suite.allocationService.UpsertAllocation(suite.suiteCtx, "", "", phaseID, participantID, uuid.MustParse(teamEpsilon))
	assert.NoError(suite.T(), err)

	teamID, err = suite.allocationService.GetAllocationByCourseParticipationID(suite.suiteCtx, participantID, phaseID)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), uuid.MustParse(teamEpsilon), teamID)
}

func (suite *AllocationServiceTestSuite) TestUpsertAllocationRejectsUnknownTeamAndParticipant() {
	phaseID := uuid.MustParse(writePhase)

	err := suite.allocationService.UpsertAllocation(suite.suiteCtx, "", "", phaseID, uuid.MustParse(staffFreeParticip), uuid.New())
	assert.ErrorIs(suite.T(), err, ErrInvalidTeamForPhase)

	err = suite.allocationService.UpsertAllocation(suite.suiteCtx, "", "", phaseID, uuid.New(), uuid.MustParse(teamDelta))
	assert.ErrorIs(suite.T(), err, ErrParticipantNotInPhase)
}

func (suite *AllocationServiceTestSuite) TestDeleteAllocationRemovesRowAndReportsMissing() {
	phaseID := uuid.MustParse(writePhase)

	err := suite.allocationService.DeleteAllocation(suite.suiteCtx, "", phaseID, uuid.MustParse(deltaParticip))
	assert.NoError(suite.T(), err)

	err = suite.allocationService.DeleteAllocation(suite.suiteCtx, "", phaseID, uuid.MustParse(deltaParticip))
	assert.ErrorIs(suite.T(), err, ErrAllocationNotFound)
}

func (suite *AllocationServiceTestSuite) TestAllocationChangesKeepTheDraftInStep() {
	ctx, queries := suite.suiteCtx, suite.allocationService.queries
	phaseID, teamA, teamB := uuid.New(), uuid.New(), uuid.New()
	s1, s2, s3 := uuid.MustParse(tutorFreeParticip), uuid.MustParse(epsilonParticip), uuid.MustParse(staffFreeParticip)
	exec := func(sql string, args ...any) {
		_, err := suite.allocationService.conn.Exec(ctx, sql, args...)
		suite.Require().NoError(err)
	}
	exec(`INSERT INTO team (id, name, course_phase_id) VALUES ($1, 'A', $3), ($2, 'B', $3)`, teamA, teamB, phaseID)
	// Saved and draft agree: s1 in A, s2 and s3 waiting.
	exec(`INSERT INTO matching_workspace (course_phase_id, version, saved_version) VALUES ($1, 3, 3)`, phaseID)
	exec(`INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id) VALUES ($1, $2, $3, $4)`, uuid.New(), s1, teamA, phaseID)
	exec(`INSERT INTO waitlist (course_phase_id, course_participation_id, position) VALUES ($1, $2, 1), ($1, $3, 2)`, phaseID, s2, s3)
	exec(`INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id, locked) VALUES ($1, $2, $3, TRUE)`, phaseID, s1, teamA)
	exec(`INSERT INTO matching_draft (course_phase_id, course_participation_id, waitlist_position) VALUES ($1, $2, 1), ($1, $3, 2)`, phaseID, s2, s3)
	draft := func() map[uuid.UUID]db.MatchingDraft {
		rows, err := queries.GetMatchingDraft(ctx, phaseID)
		suite.Require().NoError(err)
		result := map[uuid.UUID]db.MatchingDraft{}
		for _, row := range rows {
			result[row.CourseParticipationID] = row
		}
		return result
	}
	workspace := func() db.MatchingWorkspace {
		row, err := queries.GetMatchingWorkspace(ctx, phaseID)
		suite.Require().NoError(err)
		return row
	}

	suite.Require().NoError(suite.allocationService.UpsertAllocation(ctx, "", "Ada", phaseID, s2, teamB))
	rows := draft()
	suite.Equal(teamB, uuid.UUID(rows[s2].TeamID.Bytes))
	suite.False(rows[s2].WaitlistPosition.Valid)
	suite.Equal("manual", rows[s2].ChangeSource.String)
	suite.Equal("Ada", rows[s2].ChangedBy.String)
	suite.EqualValues(1, rows[s3].WaitlistPosition.Int32, "the waitlist closes the gap")
	waitlist, err := queries.GetWaitlist(ctx, phaseID)
	suite.Require().NoError(err)
	suite.Equal([]db.Waitlist{{CoursePhaseID: phaseID, CourseParticipationID: s3, Position: 1}}, waitlist)
	ws := workspace()
	suite.EqualValues(4, ws.Version)
	suite.EqualValues(4, ws.SavedVersion.Int64, "nothing was unsaved, so nothing is now")

	// With an unsaved change in the draft, the saved version stays behind.
	exec(`UPDATE matching_workspace SET version = 5 WHERE course_phase_id = $1`, phaseID)
	suite.Require().NoError(suite.allocationService.DeleteAllocation(ctx, "Ada", phaseID, s1))
	rows = draft()
	suite.False(rows[s1].TeamID.Valid)
	suite.False(rows[s1].Locked, "the pool has no locks")
	ws = workspace()
	suite.EqualValues(6, ws.Version)
	suite.EqualValues(4, ws.SavedVersion.Int64)

	suite.ErrorIs(suite.allocationService.DeleteAllocation(ctx, "Ada", phaseID, s1), ErrAllocationNotFound)
	suite.EqualValues(6, workspace().Version, "a failed change rolls back the draft as well")
}

func TestAllocationServiceTestSuite(t *testing.T) {
	suite.Run(t, new(AllocationServiceTestSuite))
}
