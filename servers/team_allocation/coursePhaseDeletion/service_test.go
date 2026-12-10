package coursePhaseDeletion

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

var (
	deletedCoursePhaseID   = uuid.MustParse("4179d58a-d00d-4fa7-94a5-397bc69fab02")
	retainedCoursePhaseID  = uuid.MustParse("5179d58a-d00d-4fa7-94a5-397bc69fab03")
	studentParticipationID = uuid.MustParse("99999999-9999-9999-9999-999999999991")
	tutorParticipationID   = uuid.MustParse("99999999-9999-9999-9999-999999999993")
	retainedTutorID        = uuid.MustParse("99999999-9999-9999-9999-999999999994")
)

type CoursePhaseDeletionServiceTestSuite struct {
	suite.Suite
	suiteCtx context.Context
	cleanup  func()
	conn     *pgxpool.Pool
	queries  *db.Queries
	runs     *forgottenPhases
	service  *CoursePhaseDeletionService
}

// forgottenPhases records the phases whose matching run the deletion dropped.
type forgottenPhases struct{ ids []uuid.UUID }

func (f *forgottenPhases) ForgetPhase(coursePhaseID uuid.UUID) { f.ids = append(f.ids, coursePhaseID) }

func (suite *CoursePhaseDeletionServiceTestSuite) SetupTest() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/coursePhaseDeletion.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.conn = testDB.Conn
	suite.queries = testDB.Queries
	suite.runs = &forgottenPhases{}
	suite.service = NewCoursePhaseDeletionService(*testDB.Queries, testDB.Conn, suite.runs)
}

// countRows counts every row of a table. The generated queries for the child tables join their
// parent, so they cannot tell a cascaded delete apart from an orphaned row. Counting the raw table
// is what catches a migration that weakens one of the ON DELETE CASCADE constraints the handler
// relies on.
func (suite *CoursePhaseDeletionServiceTestSuite) countRows(table string) int64 {
	var count int64
	err := suite.conn.QueryRow(suite.suiteCtx, "SELECT count(*) FROM "+table).Scan(&count)
	suite.Require().NoError(err, "Failed to count rows of %s", table)
	return count
}

func (suite *CoursePhaseDeletionServiceTestSuite) countPhaseRows(table string, coursePhaseID uuid.UUID) int64 {
	var count int64
	err := suite.conn.QueryRow(suite.suiteCtx, "SELECT count(*) FROM "+table+" WHERE course_phase_id = $1", coursePhaseID).Scan(&count)
	suite.Require().NoError(err, "Failed to count rows of %s", table)
	return count
}

var matchingTables = []string{
	"matching_config", "matching_constraint", "matching_value_list", "matching_draft", "matching_exclusion",
	"matching_workspace", "waitlist", "published_placement", "publish_mail",
}

// seedMatching gives the phase a row in every matching table.
func (suite *CoursePhaseDeletionServiceTestSuite) seedMatching(coursePhaseID uuid.UUID) {
	teams, err := suite.queries.GetTeamsByCoursePhase(suite.suiteCtx, coursePhaseID)
	suite.Require().NoError(err)
	suite.Require().NotEmpty(teams)
	teamID := teams[0].ID
	student, waitlisted := uuid.New(), uuid.New()
	statements := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO matching_config (course_phase_id) VALUES ($1)`, []any{coursePhaseID}},
		{`INSERT INTO matching_constraint (id, course_phase_id, attribute_key, min_count, origin) VALUES (gen_random_uuid(), $1, 'gender', 1, 'project')`, []any{coursePhaseID}},
		{`INSERT INTO matching_value_list (id, course_phase_id, name, values) VALUES (gen_random_uuid(), $1, 'Embargo', ARRAY['KP'])`, []any{coursePhaseID}},
		{`INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3)`, []any{coursePhaseID, student, teamID}},
		{`INSERT INTO matching_exclusion (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3)`, []any{coursePhaseID, waitlisted, teamID}},
		{`INSERT INTO matching_workspace (course_phase_id) VALUES ($1)`, []any{coursePhaseID}},
		{`INSERT INTO waitlist (course_phase_id, course_participation_id, position) VALUES ($1, $2, 1)`, []any{coursePhaseID, waitlisted}},
		{`INSERT INTO published_placement (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3)`, []any{coursePhaseID, student, teamID}},
		{`INSERT INTO publish_mail (course_phase_id, course_participation_id, publish_id, placement) VALUES ($1, $2, gen_random_uuid(), 'waitlist')`, []any{coursePhaseID, student}},
	}
	for _, statement := range statements {
		_, err := suite.conn.Exec(suite.suiteCtx, statement.sql, statement.args...)
		suite.Require().NoError(err, statement.sql)
	}
}

func (suite *CoursePhaseDeletionServiceTestSuite) TearDownTest() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

// testContext builds the gin context the SDK handler signature expects, backed by the suite context.
func (suite *CoursePhaseDeletionServiceTestSuite) testContext() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/delete", nil).WithContext(suite.suiteCtx)
	return c
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestHandleCoursePhaseDeletion() {
	t := suite.T()

	suite.seedMatching(deletedCoursePhaseID)

	// The seeded course phase holds data before the deletion.
	teams, err := suite.queries.GetTeamsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.NotEmpty(t, teams, "Expected seeded teams for the course phase under deletion")

	err = suite.service.HandleCoursePhaseDeletion(suite.testContext(), deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.Equal(t, []uuid.UUID{deletedCoursePhaseID}, suite.runs.ids, "Expected the matching run of the phase to be dropped")

	teams, err = suite.queries.GetTeamsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.Empty(t, teams, "Expected all teams of the course phase to be deleted")

	skills, err := suite.queries.GetSkillsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.Empty(t, skills, "Expected all skills of the course phase to be deleted")

	_, err = suite.queries.GetSurveyTimeframe(suite.suiteCtx, deletedCoursePhaseID)
	assert.ErrorIs(t, err, pgx.ErrNoRows, "Expected the survey timeframe to be deleted")

	assert.Zero(t, suite.countPhaseRows("tease_workspace", deletedCoursePhaseID), "Expected the tease workspace to be deleted")
	for _, table := range matchingTables {
		assert.Zero(t, suite.countPhaseRows(table, deletedCoursePhaseID), "Expected %s to be emptied for the phase", table)
	}

	// The remaining tables are emptied by the ON DELETE CASCADE constraints.
	allocations, err := suite.queries.GetAllocationsByCoursePhase(suite.suiteCtx, deletedCoursePhaseID)
	assert.NoError(t, err)
	assert.Empty(t, allocations, "Expected allocations to be cascaded away with the teams")

	// student_team_preference_response and student_skill_response carry no course phase of their
	// own, so the rows left over are exactly the ones of the retained course phase. Counting the
	// raw tables also fails if a cascade stops firing and leaves the rows orphaned.
	assert.EqualValues(t, 1, suite.countRows("student_team_preference_response"),
		"Expected only the retained course phase to keep a team preference response")
	assert.EqualValues(t, 1, suite.countRows("student_skill_response"),
		"Expected only the retained course phase to keep a skill response")

	tutors, err := suite.queries.GetTutorsByCourseParticipationID(suite.suiteCtx, db.GetTutorsByCourseParticipationIDParams{
		CourseParticipationID: tutorParticipationID,
		CoursePhaseID:         deletedCoursePhaseID,
	})
	assert.NoError(t, err)
	assert.Empty(t, tutors, "Expected tutors to be cascaded away with the teams")
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestHandleCoursePhaseDeletionKeepsOtherCoursePhases() {
	t := suite.T()

	suite.seedMatching(deletedCoursePhaseID)
	suite.seedMatching(retainedCoursePhaseID)

	err := suite.service.HandleCoursePhaseDeletion(suite.testContext(), deletedCoursePhaseID)
	assert.NoError(t, err)

	for _, table := range matchingTables {
		assert.EqualValues(t, 1, suite.countPhaseRows(table, retainedCoursePhaseID), "Expected the other course phase to keep its %s row", table)
	}

	teams, err := suite.queries.GetTeamsByCoursePhase(suite.suiteCtx, retainedCoursePhaseID)
	assert.NoError(t, err)
	assert.Len(t, teams, 1, "Expected the other course phase to keep its team")

	skills, err := suite.queries.GetSkillsByCoursePhase(suite.suiteCtx, retainedCoursePhaseID)
	assert.NoError(t, err)
	assert.Len(t, skills, 1, "Expected the other course phase to keep its skill")

	_, err = suite.queries.GetSurveyTimeframe(suite.suiteCtx, retainedCoursePhaseID)
	assert.NoError(t, err, "Expected the other course phase to keep its survey timeframe")

	assert.EqualValues(t, 1, suite.countPhaseRows("tease_workspace", retainedCoursePhaseID), "Expected the other course phase to keep its tease workspace")

	allocations, err := suite.queries.GetAllocationsByCoursePhase(suite.suiteCtx, retainedCoursePhaseID)
	assert.NoError(t, err)
	assert.Len(t, allocations, 1, "Expected the other course phase to keep its allocation")

	preferences, err := suite.queries.GetStudentTeamPreferences(suite.suiteCtx, db.GetStudentTeamPreferencesParams{
		CourseParticipationID: studentParticipationID,
		CoursePhaseID:         retainedCoursePhaseID,
	})
	assert.NoError(t, err)
	assert.Len(t, preferences, 1, "Expected the other course phase to keep its team preference response")

	skillResponses, err := suite.queries.GetStudentSkillResponses(suite.suiteCtx, db.GetStudentSkillResponsesParams{
		CourseParticipationID: studentParticipationID,
		CoursePhaseID:         retainedCoursePhaseID,
	})
	assert.NoError(t, err)
	assert.Len(t, skillResponses, 1, "Expected the other course phase to keep its skill response")

	tutors, err := suite.queries.GetTutorsByCourseParticipationID(suite.suiteCtx, db.GetTutorsByCourseParticipationIDParams{
		CourseParticipationID: retainedTutorID,
		CoursePhaseID:         retainedCoursePhaseID,
	})
	assert.NoError(t, err)
	assert.Len(t, tutors, 1, "Expected the other course phase to keep its tutor")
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
