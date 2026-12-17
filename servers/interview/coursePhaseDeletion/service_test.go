package coursePhaseDeletion

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/interview/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

var (
	// Seeded in database_dumps/coursePhaseDeletion.sql with two slots, two assignments and two reviews.
	deletedCoursePhaseID = uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	// Seeded with one slot, one assignment and one review.
	retainedCoursePhaseID = uuid.MustParse("5179d58a-d00d-4fa7-94a5-397bc69fab03")
)

type CoursePhaseDeletionServiceTestSuite struct {
	suite.Suite
	suiteCtx context.Context
	cleanup  func()
	conn     *pgxpool.Pool
	queries  *db.Queries
	service  *CoursePhaseDeletionService
}

func (suite *CoursePhaseDeletionServiceTestSuite) SetupTest() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/coursePhaseDeletion.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.conn = testDB.Conn
	suite.queries = testDB.Queries
	suite.service = NewCoursePhaseDeletionService(*testDB.Queries, testDB.Conn)
}

func (suite *CoursePhaseDeletionServiceTestSuite) TearDownTest() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

// countAssignments counts the raw interview_assignment rows of a course phase. No generated query
// reads assignments by phase without joining their slot, so counting the table directly is what
// catches a migration that weakens the ON DELETE CASCADE the handler relies on.
func (suite *CoursePhaseDeletionServiceTestSuite) countAssignments(coursePhaseID uuid.UUID) int64 {
	var count int64
	err := suite.conn.QueryRow(suite.suiteCtx,
		"SELECT count(*) FROM interview_assignment WHERE course_phase_id = $1", coursePhaseID).Scan(&count)
	suite.Require().NoError(err)
	return count
}

// testContext builds the gin context the SDK handler signature expects, backed by the suite context.
func (suite *CoursePhaseDeletionServiceTestSuite) testContext() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodDelete, "/", nil).WithContext(suite.suiteCtx)
	return c
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestHandleCoursePhaseDeletion() {
	t := suite.T()

	// The seeded course phase holds data before the deletion.
	slots, err := suite.queries.GetInterviewSlotsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.NotEmpty(t, slots, "Expected seeded interview slots for the course phase under deletion")
	assert.NotZero(t, suite.countAssignments(deletedCoursePhaseID), "Expected seeded assignments for the course phase under deletion")
	reviews, err := suite.queries.GetInterviewReviewsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.NotEmpty(t, reviews, "Expected seeded interview reviews for the course phase under deletion")

	err = suite.service.HandleCoursePhaseDeletion(suite.testContext(), deletedCoursePhaseID)
	assert.NoError(t, err)

	slots, err = suite.queries.GetInterviewSlotsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.Empty(t, slots, "Expected all interview slots of the course phase to be deleted")

	assert.Zero(t, suite.countAssignments(deletedCoursePhaseID), "Expected assignments to be cascaded away with the slots")

	reviews, err = suite.queries.GetInterviewReviewsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.Empty(t, reviews, "Expected all interview reviews of the course phase to be deleted")
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestHandleCoursePhaseDeletionKeepsOtherCoursePhases() {
	t := suite.T()

	err := suite.service.HandleCoursePhaseDeletion(suite.testContext(), deletedCoursePhaseID)
	assert.NoError(t, err)

	slots, err := suite.queries.GetInterviewSlotsByCoursePhase(suite.suiteCtx, retainedCoursePhaseID)
	assert.NoError(t, err)
	assert.Len(t, slots, 1, "Expected the other course phase to keep its interview slot")

	assert.EqualValues(t, 1, suite.countAssignments(retainedCoursePhaseID), "Expected the other course phase to keep its assignment")

	reviews, err := suite.queries.GetInterviewReviewsByCoursePhase(suite.suiteCtx, retainedCoursePhaseID)
	assert.NoError(t, err)
	assert.Len(t, reviews, 1, "Expected the other course phase to keep its interview review")
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestHandleCoursePhaseDeletionIsIdempotent() {
	t := suite.T()

	assert.NoError(t, suite.service.HandleCoursePhaseDeletion(suite.testContext(), deletedCoursePhaseID))
	assert.NoError(t, suite.service.HandleCoursePhaseDeletion(suite.testContext(), deletedCoursePhaseID),
		"Expected repeating the deletion to succeed")
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestHandleCoursePhaseDeletionWithoutStoredData() {
	assert.NoError(suite.T(), suite.service.HandleCoursePhaseDeletion(suite.testContext(), uuid.New()),
		"Expected deleting a course phase without stored data to succeed")
}

func TestCoursePhaseDeletionServiceTestSuite(t *testing.T) {
	suite.Run(t, new(CoursePhaseDeletionServiceTestSuite))
}
