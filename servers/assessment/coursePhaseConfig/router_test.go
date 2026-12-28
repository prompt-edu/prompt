package coursePhaseConfig

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentSchemas"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentType"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig/coursePhaseConfigDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type CoursePhaseConfigRouterTestSuite struct {
	suite.Suite
	router                   *gin.Engine
	suiteCtx                 context.Context
	cleanup                  func()
	coursePhaseConfigService *CoursePhaseConfigService
	testCoursePhaseID        uuid.UUID
	conn                     *pgxpool.Pool
}

func (suite *CoursePhaseConfigRouterTestSuite) SetupSuite() {
	if testing.Short() {
		suite.T().Skip("skipping db-backed course phase config router tests in short mode")
	}
	defer func() {
		if r := recover(); r != nil {
			suite.T().Skipf("skipping db-backed course phase config router tests: %v", r)
		}
	}()

	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/coursePhaseConfig.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.conn = testDB.Conn
	suite.coursePhaseConfigService = NewCoursePhaseConfigService(
		*testDB.Queries,
		testDB.Conn,
		assessmentSchemas.NewAssessmentSchemaService(*testDB.Queries, testDB.Conn),
	)

	suite.testCoursePhaseID = uuid.New()
	templateID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000") // From our test data

	// Insert a course phase config entry to enable updates
	_, err = testDB.Conn.Exec(suite.suiteCtx,
		"INSERT INTO course_phase_config (assessment_schema_id, course_phase_id) VALUES ($1, $2)",
		templateID, suite.testCoursePhaseID)
	if err != nil {
		suite.T().Fatalf("Failed to insert test course phase config: %v", err)
	}

	suite.router = gin.Default()
	api := suite.router.Group("/api/course_phase/:coursePhaseID")
	testMiddleWare := func(allowedRoles ...string) gin.HandlerFunc {
		return sdkTestUtils.MockAuthMiddlewareWithEmail(allowedRoles, "lecturer@example.com", "12345", "lecturer")
	}
	RegisterRoutes(api, suite.coursePhaseConfigService, testMiddleWare)
}

func (suite *CoursePhaseConfigRouterTestSuite) TearDownSuite() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetTeamsForCoursePhase() {
	// Test GET request for teams
	url := fmt.Sprintf("/api/course_phase/%s/config/teams", suite.testCoursePhaseID.String())
	req, err := http.NewRequest("GET", url, nil)
	assert.NoError(suite.T(), err)

	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	// Since this calls an external service, we expect it to potentially fail
	// but we're testing that the endpoint exists and handles requests properly
	// The status should be either 200 (success) or 500 (external service failure)
	assert.True(suite.T(), w.Code == http.StatusOK || w.Code == http.StatusInternalServerError,
		"Should return either OK or Internal Server Error")

	if w.Code == http.StatusOK {
		var teams []promptTypes.Team
		err = json.Unmarshal(w.Body.Bytes(), &teams)
		assert.NoError(suite.T(), err, "Response should be valid JSON array of teams")
		// Teams array can be empty, that's valid
	}
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetTeamsForCoursePhaseInvalidID() {
	// Test GET request with invalid UUID
	url := "/api/course_phase/invalid-uuid/config/teams"
	req, err := http.NewRequest("GET", url, nil)
	assert.NoError(suite.T(), err)

	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)

	var response map[string]string
	err = json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Contains(suite.T(), response["error"], "Invalid course phase ID")
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetTeamsForCoursePhaseNonExistent() {
	nonExistentID := uuid.New()

	// Test GET request for non-existent course phase
	url := fmt.Sprintf("/api/course_phase/%s/config/teams", nonExistentID.String())
	req, err := http.NewRequest("GET", url, nil)
	assert.NoError(suite.T(), err)

	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	// Since this calls an external service, we expect it to potentially fail
	// The status should be either 200 (success with empty array) or 500 (external service failure)
	assert.True(suite.T(), w.Code == http.StatusOK || w.Code == http.StatusInternalServerError,
		"Should return either OK or Internal Server Error for non-existent course phase")

	if w.Code == http.StatusOK {
		var teams []promptTypes.Team
		err = json.Unmarshal(w.Body.Bytes(), &teams)
		assert.NoError(suite.T(), err, "Response should be valid JSON array")
		// For non-existent course phase, teams array should be empty
	}
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetCoursePhaseConfig() {
	req, _ := http.NewRequest("GET", fmt.Sprintf("/api/course_phase/%s/config", suite.testCoursePhaseID.String()), nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.True(suite.T(), resp.Code == http.StatusOK || resp.Code == http.StatusInternalServerError)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetCoursePhaseConfigReportsTheAIState() {
	coursePhaseID := uuid.New()
	getConfig := func() coursePhaseConfigDTO.CoursePhaseConfig {
		req, _ := http.NewRequest("GET", fmt.Sprintf("/api/course_phase/%s/config", coursePhaseID), nil)
		resp := httptest.NewRecorder()
		suite.router.ServeHTTP(resp, req)
		suite.Require().Equal(http.StatusOK, resp.Code, resp.Body.String())
		var config coursePhaseConfigDTO.CoursePhaseConfig
		suite.Require().NoError(json.Unmarshal(resp.Body.Bytes(), &config))
		return config
	}

	suite.T().Setenv("AI_ENABLED", "false")
	config := getConfig()
	suite.False(config.AIEnabled)
	suite.False(config.AIProviderKeyConfigured)

	suite.T().Setenv("AI_ENABLED", "true")
	suite.True(getConfig().AIEnabled)

	_, err := suite.conn.Exec(suite.suiteCtx,
		`INSERT INTO ai_provider_key (course_phase_id, encrypted_key, key_suffix, set_by) VALUES ($1, '\x01'::bytea, 'abcd', 'Lecturer')`,
		coursePhaseID)
	suite.Require().NoError(err)
	suite.True(getConfig().AIProviderKeyConfigured)
	suite.False(getConfig().AIAvailable, "a server without an AI gateway offers no AI")

	serverHealthy := true
	suite.coursePhaseConfigService.SetAIAvailability(func(context.Context, uuid.UUID) bool { return serverHealthy })
	defer suite.coursePhaseConfigService.SetAIAvailability(nil)
	suite.True(getConfig().AIAvailable)

	serverHealthy = false
	suite.False(getConfig().AIAvailable, "an unhealthy AI server")

	serverHealthy = true
	configAs := func(tokenUser keycloakTokenVerifier.TokenUser) coursePhaseConfigDTO.CoursePhaseConfig {
		router := gin.New()
		RegisterRoutes(router.Group("/api/course_phase/:coursePhaseID"), suite.coursePhaseConfigService, func(...string) gin.HandlerFunc {
			return func(c *gin.Context) { keycloakTokenVerifier.SetTokenUser(c, tokenUser) }
		})
		req, _ := http.NewRequest("GET", fmt.Sprintf("/api/course_phase/%s/config", coursePhaseID), nil)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		suite.Require().Equal(http.StatusOK, resp.Code, resp.Body.String())
		var config coursePhaseConfigDTO.CoursePhaseConfig
		suite.Require().NoError(json.Unmarshal(resp.Body.Bytes(), &config))
		return config
	}
	editorConfig := configAs(keycloakTokenVerifier.TokenUser{IsEditor: true})
	suite.True(editorConfig.AIAvailable, "tutors request suggestions for their own teams")
	suite.True(editorConfig.AIProviderKeyConfigured)
	suite.False(configAs(keycloakTokenVerifier.TokenUser{IsStudentOfCourse: true}).AIAvailable, "students get no AI feature")

	suite.T().Setenv("AI_ENABLED", "false")
	suite.False(getConfig().AIAvailable, "AI switched off")
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetCoursePhaseConfigInvalidID() {
	req, _ := http.NewRequest("GET", "/api/course_phase/invalid-uuid/config", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestPutCoursePhaseConfigRejectsTooLongTutorDisplayName() {
	body := fmt.Sprintf(`{"tutorDisplayName": %q}`, strings.Repeat("a", 51))
	req, _ := http.NewRequest("PUT", fmt.Sprintf("/api/course_phase/%s/config", uuid.New()), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetParticipationsForCoursePhase() {
	req, _ := http.NewRequest("GET", fmt.Sprintf("/api/course_phase/%s/config/participations", suite.testCoursePhaseID.String()), nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	// This endpoint may return success or error depending on external service availability
	assert.True(suite.T(), resp.Code == http.StatusOK || resp.Code == http.StatusInternalServerError)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetParticipationsForCoursePhaseInvalidID() {
	req, _ := http.NewRequest("GET", "/api/course_phase/invalid-uuid/config/participations", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetIncompleteReminderRecipientsInvalidID() {
	req, _ := http.NewRequest("GET", "/api/course_phase/invalid-uuid/config/reminders/incomplete?type=self", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetIncompleteReminderRecipientsInvalidType() {
	req, _ := http.NewRequest(
		"GET",
		fmt.Sprintf("/api/course_phase/%s/config/reminders/incomplete?type=invalid", suite.testCoursePhaseID.String()),
		nil,
	)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetIncompleteReminderRecipientsSuccess() {
	oldGetEvaluationReminderRecipients := suite.coursePhaseConfigService.getEvaluationReminderRecipients
	suite.T().Cleanup(func() {
		suite.coursePhaseConfigService.getEvaluationReminderRecipients = oldGetEvaluationReminderRecipients
	})

	deadline := time.Now().Add(-1 * time.Hour)
	suite.coursePhaseConfigService.getEvaluationReminderRecipients = func(
		ctx context.Context,
		authHeader string,
		coursePhaseID uuid.UUID,
		evaluationType assessmentType.AssessmentType,
	) (coursePhaseConfigDTO.EvaluationReminderRecipients, error) {
		return coursePhaseConfigDTO.EvaluationReminderRecipients{
			EvaluationType:                         evaluationType,
			EvaluationEnabled:                      true,
			Deadline:                               &deadline,
			DeadlinePassed:                         true,
			IncompleteAuthorCourseParticipationIDs: []uuid.UUID{uuid.MustParse("11111111-1111-1111-1111-111111111111")},
			TotalAuthors:                           2,
			CompletedAuthors:                       1,
		}, nil
	}

	req, _ := http.NewRequest(
		"GET",
		fmt.Sprintf("/api/course_phase/%s/config/reminders/incomplete?type=self", suite.testCoursePhaseID.String()),
		nil,
	)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var body coursePhaseConfigDTO.EvaluationReminderRecipients
	err := json.Unmarshal(resp.Body.Bytes(), &body)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), assessmentType.Self, body.EvaluationType)
	assert.Equal(suite.T(), 1, len(body.IncompleteAuthorCourseParticipationIDs))
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetIncompleteReminderRecipientsDisabled() {
	oldGetEvaluationReminderRecipients := suite.coursePhaseConfigService.getEvaluationReminderRecipients
	suite.T().Cleanup(func() {
		suite.coursePhaseConfigService.getEvaluationReminderRecipients = oldGetEvaluationReminderRecipients
	})

	suite.coursePhaseConfigService.getEvaluationReminderRecipients = func(
		ctx context.Context,
		authHeader string,
		coursePhaseID uuid.UUID,
		evaluationType assessmentType.AssessmentType,
	) (coursePhaseConfigDTO.EvaluationReminderRecipients, error) {
		return coursePhaseConfigDTO.EvaluationReminderRecipients{
			EvaluationType:                         evaluationType,
			EvaluationEnabled:                      false,
			DeadlinePassed:                         true,
			IncompleteAuthorCourseParticipationIDs: []uuid.UUID{},
			TotalAuthors:                           2,
			CompletedAuthors:                       2,
		}, nil
	}

	req, _ := http.NewRequest(
		"GET",
		fmt.Sprintf("/api/course_phase/%s/config/reminders/incomplete?type=peer", suite.testCoursePhaseID.String()),
		nil,
	)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusConflict, resp.Code)
	assert.Contains(suite.T(), resp.Body.String(), "disabled")
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetIncompleteReminderRecipientsDeadlineNotPassed() {
	oldGetEvaluationReminderRecipients := suite.coursePhaseConfigService.getEvaluationReminderRecipients
	suite.T().Cleanup(func() {
		suite.coursePhaseConfigService.getEvaluationReminderRecipients = oldGetEvaluationReminderRecipients
	})

	deadline := time.Now().Add(2 * time.Hour)
	suite.coursePhaseConfigService.getEvaluationReminderRecipients = func(
		ctx context.Context,
		authHeader string,
		coursePhaseID uuid.UUID,
		evaluationType assessmentType.AssessmentType,
	) (coursePhaseConfigDTO.EvaluationReminderRecipients, error) {
		return coursePhaseConfigDTO.EvaluationReminderRecipients{
			EvaluationType:                         evaluationType,
			EvaluationEnabled:                      true,
			Deadline:                               &deadline,
			DeadlinePassed:                         false,
			IncompleteAuthorCourseParticipationIDs: []uuid.UUID{},
			TotalAuthors:                           2,
			CompletedAuthors:                       2,
		}, nil
	}

	req, _ := http.NewRequest(
		"GET",
		fmt.Sprintf("/api/course_phase/%s/config/reminders/incomplete?type=tutor", suite.testCoursePhaseID.String()),
		nil,
	)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusConflict, resp.Code)
	assert.Contains(suite.T(), resp.Body.String(), "deadline")
}

func (suite *CoursePhaseConfigRouterTestSuite) TestSendEvaluationReminderInvalidID() {
	req, _ := http.NewRequest("POST", "/api/course_phase/invalid-uuid/config/reminders/send", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestSendEvaluationReminderInvalidType() {
	req, _ := http.NewRequest(
		"POST",
		fmt.Sprintf("/api/course_phase/%s/config/reminders/send", suite.testCoursePhaseID.String()),
		strings.NewReader(`{"evaluationType":"invalid"}`),
	)
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestSendEvaluationReminderSuccess() {
	oldSendEvaluationReminderManualTrigger := suite.coursePhaseConfigService.sendEvaluationReminderManualTrigger
	suite.T().Cleanup(func() {
		suite.coursePhaseConfigService.sendEvaluationReminderManualTrigger = oldSendEvaluationReminderManualTrigger
	})

	fixedNow := time.Date(2026, time.January, 12, 10, 0, 0, 0, time.UTC)
	suite.coursePhaseConfigService.sendEvaluationReminderManualTrigger = func(
		ctx context.Context,
		authHeader string,
		coursePhaseID uuid.UUID,
		evaluationType assessmentType.AssessmentType,
	) (coursePhaseConfigDTO.EvaluationReminderSendReport, error) {
		return coursePhaseConfigDTO.EvaluationReminderSendReport{
			SuccessfulEmails:    []string{"alice@example.com"},
			FailedEmails:        []string{},
			RequestedRecipients: 1,
			EvaluationType:      evaluationType,
			DeadlinePassed:      true,
			SentAt:              fixedNow,
		}, nil
	}

	req, _ := http.NewRequest(
		"POST",
		fmt.Sprintf("/api/course_phase/%s/config/reminders/send", suite.testCoursePhaseID.String()),
		strings.NewReader(`{"evaluationType":"self"}`),
	)
	req.Header.Set("Content-Type", "application/json")

	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusOK, resp.Code)
	assert.Contains(suite.T(), resp.Body.String(), "alice@example.com")
}

func (suite *CoursePhaseConfigRouterTestSuite) TestGetEvaluationReminderStatus() {
	sentAt := time.Date(2026, time.January, 12, 10, 0, 0, 0, time.UTC)
	err := suite.coursePhaseConfigService.queries.UpsertEvaluationReminderLastSentAt(suite.suiteCtx, db.UpsertEvaluationReminderLastSentAtParams{
		CoursePhaseID:  suite.testCoursePhaseID,
		EvaluationType: db.AssessmentTypePeer,
		LastSentAt:     pgtype.Timestamptz{Time: sentAt, Valid: true},
	})
	suite.Require().NoError(err)

	req, _ := http.NewRequest("GET", fmt.Sprintf("/api/course_phase/%s/config/reminders", suite.testCoursePhaseID.String()), nil)
	resp := httptest.NewRecorder()
	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var status coursePhaseConfigDTO.EvaluationReminderStatus
	suite.Require().NoError(json.Unmarshal(resp.Body.Bytes(), &status))
	assert.Len(suite.T(), status.LastSentAtByType, 1)
	assert.True(suite.T(), sentAt.Equal(status.LastSentAtByType[assessmentType.Peer]))
}

func (suite *CoursePhaseConfigRouterTestSuite) stubCoreCoursePhase(err error) {
	oldGetCoreCoursePhaseFn := getCoreCoursePhaseFn
	suite.T().Cleanup(func() { getCoreCoursePhaseFn = oldGetCoreCoursePhaseFn })
	getCoreCoursePhaseFn = func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (coreCoursePhaseResponse, error) {
		return coreCoursePhaseResponse{ID: coursePhaseID, RestrictedData: map[string]any{}}, err
	}
}

func (suite *CoursePhaseConfigRouterTestSuite) releaseResults() (*httptest.ResponseRecorder, uuid.UUID) {
	testID := uuid.New()
	schemaID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	_, err := suite.coursePhaseConfigService.conn.Exec(suite.suiteCtx,
		"INSERT INTO course_phase_config (assessment_schema_id, course_phase_id, results_released) VALUES ($1, $2, $3)",
		schemaID, testID, false)
	assert.NoError(suite.T(), err)

	req, _ := http.NewRequest("POST", fmt.Sprintf("/api/course_phase/%s/config/release", testID.String()), nil)
	resp := httptest.NewRecorder()
	suite.router.ServeHTTP(resp, req)
	return resp, testID
}

func (suite *CoursePhaseConfigRouterTestSuite) TestReleaseResults() {
	suite.stubCoreCoursePhase(nil)

	resp, testID := suite.releaseResults()
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var response coursePhaseConfigDTO.ReleaseResultsResponse
	assert.NoError(suite.T(), json.Unmarshal(resp.Body.Bytes(), &response))
	assert.Nil(suite.T(), response.MailReport)
	assert.Empty(suite.T(), response.MailError)

	config, err := suite.coursePhaseConfigService.GetCoursePhaseConfig(suite.suiteCtx, testID)
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), config.ResultsReleased)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestReleaseResultsSucceedsWhenMailFails() {
	suite.stubCoreCoursePhase(fmt.Errorf("core unavailable"))

	resp, testID := suite.releaseResults()
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var response coursePhaseConfigDTO.ReleaseResultsResponse
	assert.NoError(suite.T(), json.Unmarshal(resp.Body.Bytes(), &response))
	assert.NotEmpty(suite.T(), response.MailError)

	config, err := suite.coursePhaseConfigService.GetCoursePhaseConfig(suite.suiteCtx, testID)
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), config.ResultsReleased)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestReleaseResultsInvalidID() {
	req, _ := http.NewRequest("POST", "/api/course_phase/invalid-uuid/config/release", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestUnreleaseResults() {
	testID := uuid.New()
	schemaID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	_, err := suite.coursePhaseConfigService.conn.Exec(suite.suiteCtx,
		"INSERT INTO course_phase_config (assessment_schema_id, course_phase_id, results_released) VALUES ($1, $2, $3)",
		schemaID, testID, true)
	assert.NoError(suite.T(), err)

	req, _ := http.NewRequest("POST", fmt.Sprintf("/api/course_phase/%s/config/unrelease", testID.String()), nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	config, err := suite.coursePhaseConfigService.GetCoursePhaseConfig(suite.suiteCtx, testID)
	assert.NoError(suite.T(), err)
	assert.False(suite.T(), config.ResultsReleased)
}

func (suite *CoursePhaseConfigRouterTestSuite) TestUnreleaseResultsInvalidID() {
	req, _ := http.NewRequest("POST", "/api/course_phase/invalid-uuid/config/unrelease", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func TestCoursePhaseConfigRouterTestSuite(t *testing.T) {
	suite.Run(t, new(CoursePhaseConfigRouterTestSuite))
}
