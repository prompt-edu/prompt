package assessments

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentSchemas"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/actionItem"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/assessmentCompletion"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/assessmentDTO"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/categoryAssessment"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/scoreLevel"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/scoreLevel/scoreLevelDTO"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations/evaluationCompletion"
	"github.com/prompt-edu/prompt/servers/assessment/teamScope"
	"github.com/prompt-edu/prompt/servers/assessment/testutils"
	"github.com/prompt-edu/prompt/servers/assessment/utils"
)

func newTestCoursePhaseConfigService(queries db.Queries, conn *pgxpool.Pool) *coursePhaseConfig.CoursePhaseConfigService {
	return coursePhaseConfig.NewCoursePhaseConfigService(queries, conn, assessmentSchemas.NewAssessmentSchemaService(queries, conn))
}

func newTestAssessmentService(queries db.Queries, conn *pgxpool.Pool, coursePhaseConfigService *coursePhaseConfig.CoursePhaseConfigService) *AssessmentService {
	completionService := assessmentCompletion.NewAssessmentCompletionService(queries, conn, coursePhaseConfigService, testutils.CheckTestParticipant)
	return NewAssessmentService(
		queries,
		conn,
		completionService,
		categoryAssessment.NewCategoryAssessmentService(queries, conn, completionService, testutils.CheckTestParticipant),
		actionItem.NewActionItemService(queries, completionService, coursePhaseConfigService, testutils.CheckTestParticipant),
		scoreLevel.NewScoreLevelService(queries),
		evaluations.NewEvaluationService(queries, conn, evaluationCompletion.NewEvaluationCompletionService(queries, conn, coursePhaseConfig.GetTeamsForCoursePhase, coursePhaseConfigService), coursePhaseConfigService, teamScope.ResolveOwnTutorID),
		coursePhaseConfigService,
		testutils.CheckTestParticipant,
	)
}

type AssessmentServiceTestSuite struct {
	suite.Suite
	suiteCtx context.Context
	cleanup  func()
	service  *AssessmentService
}

func (suite *AssessmentServiceTestSuite) SetupSuite() {
	suite.suiteCtx = context.Background()
	// initialize test database from dump
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/assessments.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.service = newTestAssessmentService(*testDB.Queries, testDB.Conn, newTestCoursePhaseConfigService(*testDB.Queries, testDB.Conn))
}

func (suite *AssessmentServiceTestSuite) TearDownSuite() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *AssessmentServiceTestSuite) TestListAssessmentsByCoursePhase() {
	phaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	items, err := suite.service.ListAssessmentsByCoursePhase(suite.suiteCtx, phaseID)
	assert.NoError(suite.T(), err)
	assert.Greater(suite.T(), len(items), 0, "Expected at least one assessment for phase")
}

func (suite *AssessmentServiceTestSuite) TestGetAssessment() {
	id := uuid.MustParse("1950fdb7-d736-4fe6-81f9-b8b1cf7c85df")
	a, err := suite.service.GetAssessment(suite.suiteCtx, id)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), id, a.ID, "Assessment ID should match")
}

func (suite *AssessmentServiceTestSuite) TestGetAssessmentNotFound() {
	id := uuid.New()
	_, err := suite.service.GetAssessment(suite.suiteCtx, id)
	assert.Error(suite.T(), err, "Expected error for non-existent assessment")
}

func (suite *AssessmentServiceTestSuite) TestListAssessmentsByStudentInPhase() {
	phaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	partID := uuid.MustParse("ca42e447-60f9-4fe0-b297-2dae3f924fd7")
	items, err := suite.service.ListAssessmentsByStudentInPhase(suite.suiteCtx, partID, phaseID)
	assert.NoError(suite.T(), err)
	assert.Greater(suite.T(), len(items), 0, "Expected at least one assessment for student in phase")
}

func (suite *AssessmentServiceTestSuite) TestDeleteAssessmentNonExisting() {
	id := uuid.New()
	coursePhaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	err := suite.service.DeleteAssessment(suite.suiteCtx, id, coursePhaseID, teamScope.Scope{})
	assert.ErrorIs(suite.T(), err, ErrAssessmentNotFound, "Deleting non-existent assessment should return not-found")
}

func (suite *AssessmentServiceTestSuite) TestDeleteAssessmentRespectsTeamScope() {
	phaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	partID := uuid.MustParse("ca42e447-60f9-4fe0-b297-2dae3f924fd7")
	items, err := suite.service.ListAssessmentsByStudentInPhase(suite.suiteCtx, partID, phaseID)
	assert.NoError(suite.T(), err)
	assert.NotEmpty(suite.T(), items)
	id := items[0].ID

	// An editor whose teams do not include the student must not reset the score.
	err = suite.service.DeleteAssessment(suite.suiteCtx, id, phaseID, teamScope.ConfinedTo([]uuid.UUID{uuid.New()}))
	assert.ErrorIs(suite.T(), err, teamScope.ErrOutsideScope)
	after, err := suite.service.ListAssessmentsByStudentInPhase(suite.suiteCtx, partID, phaseID)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), after, len(items))

	err = suite.service.DeleteAssessment(suite.suiteCtx, id, phaseID, teamScope.ConfinedTo([]uuid.UUID{partID}))
	assert.NoError(suite.T(), err)
	after, err = suite.service.ListAssessmentsByStudentInPhase(suite.suiteCtx, partID, phaseID)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), after, len(items)-1)
}

func (suite *AssessmentServiceTestSuite) TestCreateOrUpdateAssessmentWithEmptyScoreLevel() {
	req := assessmentDTO.CreateOrUpdateAssessmentRequest{
		CourseParticipationID: uuid.MustParse("ca42e447-60f9-4fe0-b297-2dae3f924fd7"),
		CoursePhaseID:         uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9"),
		CompetencyID:          uuid.MustParse("01935143-5e85-7e1d-81bb-96fb3ebf34aa"),
		ScoreLevel:            "",
		Author:                "Test Author",
	}

	err := suite.service.CreateOrUpdateAssessment(suite.suiteCtx, "", req)
	assert.Error(suite.T(), err, "Expected error for empty scoreLevel")
	assert.Equal(suite.T(), ErrInvalidScoreLevel, err, "Expected ErrInvalidScoreLevel")
}

func (suite *AssessmentServiceTestSuite) TestExportStudentAssessmentJSONIncludesAssessmentsCompletionAndActionItems() {
	phaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	partID := uuid.MustParse("ca42e447-60f9-4fe0-b297-2dae3f924fd7")

	err := suite.service.queries.CreateOrUpdateAssessmentCompletion(suite.suiteCtx, db.CreateOrUpdateAssessmentCompletionParams{
		CourseParticipationID: partID,
		CoursePhaseID:         phaseID,
		CompletedAt:           pgtype.Timestamptz{Time: time.Date(2025, 5, 21, 10, 0, 0, 0, time.UTC), Valid: true},
		Author:                "Export Test Author",
		Comment:               "Export general remarks",
		GradeSuggestion:       utils.MapFloat64ToNumeric(4.5),
		Completed:             true,
	})
	assert.NoError(suite.T(), err)

	err = suite.service.queries.CreateActionItem(suite.suiteCtx, db.CreateActionItemParams{
		ID:                    uuid.New(),
		CoursePhaseID:         phaseID,
		CourseParticipationID: partID,
		Action:                "Export action item",
		Author:                "Export Test Author",
	})
	assert.NoError(suite.T(), err)

	export, err := suite.service.ExportStudentAssessment(suite.suiteCtx, phaseID, partID, AssessmentExportFormatJSON)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), phaseID, export.CoursePhaseID)
	assert.Equal(suite.T(), partID, export.CourseParticipationID)
	assert.True(suite.T(), export.StudentAssessment.AssessmentCompletion.Completed)
	assert.Equal(suite.T(), "Export general remarks", export.StudentAssessment.AssessmentCompletion.Comment)
	assert.Equal(suite.T(), 4.5, export.StudentAssessment.AssessmentCompletion.GradeSuggestion)
	assert.True(suite.T(), export.StudentAssessment.AssessmentCompletion.CompletedAt.Valid)
	assert.NotEmpty(suite.T(), export.StudentAssessment.Assessments)
	assert.NotEmpty(suite.T(), export.ActionItems)
	foundExportActionItem := false
	for _, item := range export.ActionItems {
		if strings.Contains(item.Action, "Export action item") {
			foundExportActionItem = true
			break
		}
	}
	assert.True(suite.T(), foundExportActionItem)
}

func (suite *AssessmentServiceTestSuite) TestExportStudentAssessmentJSONWithoutOptionalData() {
	phaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	partID := uuid.New()

	export, err := suite.service.ExportStudentAssessment(suite.suiteCtx, phaseID, partID, AssessmentExportFormatJSON)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), phaseID, export.CoursePhaseID)
	assert.Equal(suite.T(), partID, export.CourseParticipationID)
	assert.False(suite.T(), export.StudentAssessment.AssessmentCompletion.Completed)
	assert.False(suite.T(), export.StudentAssessment.AssessmentCompletion.CompletedAt.Valid)
	assert.Empty(suite.T(), export.StudentAssessment.AssessmentCompletion.Comment)
	assert.Empty(suite.T(), export.StudentAssessment.Assessments)
	assert.Empty(suite.T(), export.StudentAssessment.CategoryAssessments)
	assert.Empty(suite.T(), export.ActionItems)
}

func (suite *AssessmentServiceTestSuite) TestExportStudentAssessmentUnsupportedFormat() {
	phaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	partID := uuid.MustParse("ca42e447-60f9-4fe0-b297-2dae3f924fd7")

	_, err := suite.service.ExportStudentAssessment(suite.suiteCtx, phaseID, partID, "pdf")
	assert.Error(suite.T(), err)
	assert.True(suite.T(), errors.Is(err, ErrUnsupportedAssessmentExportFormat))
}

func TestAssessmentServiceTestSuite(t *testing.T) {
	suite.Run(t, new(AssessmentServiceTestSuite))
}

func (suite *AssessmentServiceTestSuite) TestIndependentAssessmentsAreKeptPerAssessor() {
	phaseID := uuid.New()
	partID := uuid.New()
	competencyID := uuid.MustParse("20725c05-bfd7-45a7-a981-d092e14f98d3")
	_, err := suite.service.conn.Exec(suite.suiteCtx,
		`INSERT INTO course_phase_config (assessment_schema_id, course_phase_id, start, independent_assessment_enabled)
		 VALUES ('550e8400-e29b-41d4-a716-446655440000', $1, NOW() - INTERVAL '1 day', TRUE)`, phaseID)
	assert.NoError(suite.T(), err)

	save := func(authorID string, scoreLevel scoreLevelDTO.ScoreLevel) error {
		return suite.service.CreateOrUpdateIndependentAssessment(suite.suiteCtx, "", assessmentDTO.CreateOrUpdateAssessmentRequest{
			CourseParticipationID: partID,
			CoursePhaseID:         phaseID,
			CompetencyID:          competencyID,
			ScoreLevel:            scoreLevel,
			Author:                "Assessor " + authorID,
			AuthorID:              authorID,
		})
	}
	assert.NoError(suite.T(), save("coach", scoreLevelDTO.ScoreLevelGood))
	assert.NoError(suite.T(), save("lecturer", scoreLevelDTO.ScoreLevelOk))
	assert.NoError(suite.T(), save("coach", scoreLevelDTO.ScoreLevelVeryGood))

	studentAssessment, err := suite.service.GetStudentAssessment(suite.suiteCtx, phaseID, partID, "coach")
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), studentAssessment.IndependentAssessments, 2, "Each assessor keeps one row per competency")
	assert.Len(suite.T(), studentAssessment.MyIndependentAssessments, 1)
	assert.Equal(suite.T(), scoreLevelDTO.ScoreLevelVeryGood, studentAssessment.MyIndependentAssessments[0].ScoreLevel)
	assert.Empty(suite.T(), studentAssessment.Assessments, "Independent scores must not touch the final assessment")

	_, err = suite.service.conn.Exec(suite.suiteCtx,
		`INSERT INTO assessment_completion (course_participation_id, course_phase_id, completed_at, author, completed)
		 VALUES ($1, $2, NOW(), 'Lecturer', TRUE)`, partID, phaseID)
	assert.NoError(suite.T(), err)
	assert.ErrorIs(suite.T(), save("coach", scoreLevelDTO.ScoreLevelBad), assessmentCompletion.ErrAssessmentCompleted,
		"Independent scores freeze once the final assessment is marked final")
}

func (suite *AssessmentServiceTestSuite) TestDeleteOwnIndependentAssessment() {
	phaseID := uuid.New()
	partID := uuid.New()
	_, err := suite.service.conn.Exec(suite.suiteCtx,
		`INSERT INTO course_phase_config (assessment_schema_id, course_phase_id, start, independent_assessment_enabled)
		 VALUES ('550e8400-e29b-41d4-a716-446655440000', $1, NOW() - INTERVAL '1 day', TRUE)`, phaseID)
	assert.NoError(suite.T(), err)
	for _, authorID := range []string{"coach", "lecturer"} {
		assert.NoError(suite.T(), suite.service.CreateOrUpdateIndependentAssessment(suite.suiteCtx, "", assessmentDTO.CreateOrUpdateAssessmentRequest{
			CourseParticipationID: partID,
			CoursePhaseID:         phaseID,
			CompetencyID:          uuid.MustParse("20725c05-bfd7-45a7-a981-d092e14f98d3"),
			ScoreLevel:            scoreLevelDTO.ScoreLevelGood,
			Author:                "Assessor " + authorID,
			AuthorID:              authorID,
		}))
	}
	scoresOf := func(viewerID string) []assessmentDTO.Assessment {
		studentAssessment, err := suite.service.GetStudentAssessment(suite.suiteCtx, phaseID, partID, viewerID)
		assert.NoError(suite.T(), err)
		return studentAssessment.MyIndependentAssessments
	}
	coachScoreID := scoresOf("coach")[0].ID
	lecturerScoreID := scoresOf("lecturer")[0].ID

	assert.ErrorIs(suite.T(), suite.service.DeleteOwnIndependentAssessment(suite.suiteCtx, lecturerScoreID, phaseID, "coach", teamScope.Scope{}), ErrAssessmentNotFound,
		"Another assessor's score reads as not found")
	assert.ErrorIs(suite.T(), suite.service.DeleteOwnIndependentAssessment(suite.suiteCtx, coachScoreID, uuid.New(), "coach", teamScope.Scope{}), ErrAssessmentNotFound,
		"The phase in the URL scopes the delete")
	assert.ErrorIs(suite.T(), suite.service.DeleteOwnIndependentAssessment(suite.suiteCtx, coachScoreID, phaseID, "coach", teamScope.ConfinedTo([]uuid.UUID{uuid.New()})), teamScope.ErrOutsideScope,
		"A tutor cannot delete a score of a participant outside their team")
	assert.Len(suite.T(), scoresOf("coach"), 1, "A delete outside the team is rolled back")

	_, err = suite.service.conn.Exec(suite.suiteCtx,
		`INSERT INTO assessment_completion (course_participation_id, course_phase_id, completed_at, author, completed)
		 VALUES ($1, $2, NOW(), 'Lecturer', TRUE)`, partID, phaseID)
	assert.NoError(suite.T(), err)
	assert.ErrorIs(suite.T(), suite.service.DeleteOwnIndependentAssessment(suite.suiteCtx, coachScoreID, phaseID, "coach", teamScope.Scope{}), assessmentCompletion.ErrAssessmentCompleted)
	assert.Len(suite.T(), scoresOf("coach"), 1, "A rejected delete is rolled back")

	_, err = suite.service.conn.Exec(suite.suiteCtx,
		`UPDATE assessment_completion SET completed = FALSE WHERE course_participation_id = $1 AND course_phase_id = $2`, partID, phaseID)
	assert.NoError(suite.T(), err)
	assert.NoError(suite.T(), suite.service.DeleteOwnIndependentAssessment(suite.suiteCtx, coachScoreID, phaseID, "coach", teamScope.Scope{}))
	assert.Empty(suite.T(), scoresOf("coach"))
	assert.Len(suite.T(), scoresOf("lecturer"), 1, "Other assessors' scores stay")
}

func (suite *AssessmentServiceTestSuite) TestSaveScoreRejectsCompetencyOutsidePhaseSchema() {
	phaseID := uuid.New()
	_, err := suite.service.conn.Exec(suite.suiteCtx,
		`INSERT INTO course_phase_config (assessment_schema_id, course_phase_id, start, independent_assessment_enabled)
		 VALUES ('550e8400-e29b-41d4-a716-446655440001', $1, NOW() - INTERVAL '1 day', TRUE)`, phaseID)
	assert.NoError(suite.T(), err)

	req := assessmentDTO.CreateOrUpdateAssessmentRequest{
		CourseParticipationID: uuid.New(),
		CoursePhaseID:         phaseID,
		CompetencyID:          uuid.MustParse("20725c05-bfd7-45a7-a981-d092e14f98d3"),
		ScoreLevel:            scoreLevelDTO.ScoreLevelGood,
		Author:                "Lecturer",
		AuthorID:              "lecturer",
	}
	assert.ErrorIs(suite.T(), suite.service.CreateOrUpdateAssessment(suite.suiteCtx, "", req), ErrCompetencyNotInPhase)
	assert.ErrorIs(suite.T(), suite.service.CreateOrUpdateIndependentAssessment(suite.suiteCtx, "", req), ErrCompetencyNotInPhase)

	req.CompetencyID = uuid.New()
	assert.ErrorIs(suite.T(), suite.service.CreateOrUpdateAssessment(suite.suiteCtx, "", req), ErrCompetencyNotInPhase)
}

func (suite *AssessmentServiceTestSuite) TestSaveScoreRejectsParticipantOutsidePhase() {
	phaseID := uuid.MustParse("24461b6b-3c3a-4bc6-ba42-69eeb1514da9")
	req := assessmentDTO.CreateOrUpdateAssessmentRequest{
		CourseParticipationID: testutils.OutsideParticipationID,
		CoursePhaseID:         phaseID,
		CompetencyID:          uuid.MustParse("01935143-5e85-7e1d-81bb-96fb3ebf34aa"),
		ScoreLevel:            scoreLevelDTO.ScoreLevelGood,
		Author:                "Lecturer",
		AuthorID:              "lecturer",
	}
	assert.ErrorIs(suite.T(), suite.service.CreateOrUpdateAssessment(suite.suiteCtx, "", req), coursePhaseConfig.ErrParticipantNotInPhase)
	assert.ErrorIs(suite.T(), suite.service.CreateOrUpdateIndependentAssessment(suite.suiteCtx, "", req), coursePhaseConfig.ErrParticipantNotInPhase)

	assessments, err := suite.service.ListAssessmentsByStudentInPhase(suite.suiteCtx, testutils.OutsideParticipationID, phaseID)
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), assessments)
}
