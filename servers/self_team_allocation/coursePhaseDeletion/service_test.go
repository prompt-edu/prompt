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
	db "github.com/prompt-edu/prompt/servers/self_team_allocation/db/sqlc"
	"github.com/stretchr/testify/suite"
)

// Seeded in database_dumps/base.sql with rows in every table below.
var deletedCoursePhaseID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

var coursePhaseTables = []string{"team", "assignments", "tutor", "timeframe"}

type CoursePhaseDeletionServiceTestSuite struct {
	suite.Suite
	suiteCtx context.Context
	cleanup  func()
	conn     *pgxpool.Pool
	service  *CoursePhaseDeletionService
}

func (suite *CoursePhaseDeletionServiceTestSuite) SetupTest() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/base.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.conn = testDB.Conn
	suite.service = NewCoursePhaseDeletionService(*testDB.Queries, testDB.Conn)
}

func (suite *CoursePhaseDeletionServiceTestSuite) TearDownTest() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *CoursePhaseDeletionServiceTestSuite) deletePhase(coursePhaseID uuid.UUID) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodDelete, "/", nil).WithContext(suite.suiteCtx)
	suite.Require().NoError(suite.service.HandleCoursePhaseDeletion(c, coursePhaseID))
}

func (suite *CoursePhaseDeletionServiceTestSuite) countRows(table, condition string) int64 {
	var count int64
	err := suite.conn.QueryRow(suite.suiteCtx, "SELECT count(*) FROM "+table+" WHERE course_phase_id "+condition+" $1", deletedCoursePhaseID).Scan(&count)
	suite.Require().NoError(err, "Failed to count rows of %s", table)
	return count
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestDeletesEveryRowOfThePhase() {
	for _, table := range coursePhaseTables {
		suite.Require().NotZero(suite.countRows(table, "="), "Expected seeded %s rows for the deleted phase", table)
	}

	suite.deletePhase(deletedCoursePhaseID)

	for _, table := range coursePhaseTables {
		suite.Zero(suite.countRows(table, "="), "Expected %s to hold no row of the deleted phase", table)
	}
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestKeepsOtherCoursePhases() {
	before := map[string]int64{}
	for _, table := range coursePhaseTables {
		before[table] = suite.countRows(table, "<>")
		suite.Require().NotZero(before[table], "Expected seeded %s rows for other phases", table)
	}

	suite.deletePhase(deletedCoursePhaseID)

	for _, table := range coursePhaseTables {
		suite.Equal(before[table], suite.countRows(table, "<>"), "Expected %s to keep the rows of other phases", table)
	}
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestCoursePhaseTablesMatchTheSchema() {
	rows, err := suite.conn.Query(suite.suiteCtx, `
		SELECT c.table_name
		FROM information_schema.columns c
		         JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = 'public'
		  AND c.column_name = 'course_phase_id'
		  AND t.table_type = 'BASE TABLE'`)
	suite.Require().NoError(err)
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var table string
		suite.Require().NoError(rows.Scan(&table))
		tables = append(tables, table)
	}
	suite.Require().NoError(rows.Err())
	suite.ElementsMatch(coursePhaseTables, tables,
		"Expected every table with a course_phase_id column to be deleted by HandleCoursePhaseDeletion")
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestIsIdempotent() {
	suite.deletePhase(deletedCoursePhaseID)
	suite.deletePhase(deletedCoursePhaseID)
}

func (suite *CoursePhaseDeletionServiceTestSuite) TestPhaseWithoutStoredData() {
	suite.deletePhase(uuid.New())
}

func TestCoursePhaseDeletionServiceTestSuite(t *testing.T) {
	suite.Run(t, new(CoursePhaseDeletionServiceTestSuite))
}
