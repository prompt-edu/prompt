package survey

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type SurveyRouterTestSuite struct {
	suite.Suite
	router        *gin.Engine
	suiteCtx      context.Context
	cleanup       func()
	surveyService *SurveyService
}

func (suite *SurveyRouterTestSuite) SetupSuite() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/survey.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.surveyService = NewSurveyService(*testDB.Queries, testDB.Conn, matching.NewMatchingService(*testDB.Queries, testDB.Conn))
	suite.router = gin.Default()
	api := suite.router.Group("/api/course_phase/:coursePhaseID")
	testMiddleware := func(allowedRoles ...string) gin.HandlerFunc {
		inner := sdkTestUtils.MockAuthMiddlewareWithEmail(allowedRoles, "student@example.com", "03711111", "ab12cde")
		return func(c *gin.Context) {
			c.Set("courseParticipationID", uuid.MustParse("99999999-9999-9999-9999-999999999991"))
			inner(c)
		}
	}
	RegisterRoutes(api, suite.surveyService, testMiddleware)
}

func (suite *SurveyRouterTestSuite) TearDownSuite() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *SurveyRouterTestSuite) TestGetSurveyForm() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/survey/form", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var surveyForm surveyDTO.SurveyForm
	err := json.Unmarshal(resp.Body.Bytes(), &surveyForm)
	assert.NoError(suite.T(), err)
	assert.Greater(suite.T(), len(surveyForm.Teams), 0, "Should return teams")
	assert.GreaterOrEqual(suite.T(), len(surveyForm.Skills), 0, "Should return skills")
}

func (suite *SurveyRouterTestSuite) TestGetSurveyFormInvalidCoursePhaseID() {
	req, _ := http.NewRequest("GET", "/api/course_phase/invalid-uuid/survey/form", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *SurveyRouterTestSuite) TestSubmitSurveyResponse() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"

	surveyResponse := surveyDTO.StudentSurveyResponse{
		TeamPreferences: []surveyDTO.StudentTeamPreferenceResponse{
			{
				TeamID:     uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
				Preference: 1,
			},
			{
				TeamID:     uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
				Preference: 2,
			},
			{
				TeamID:     uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc"),
				Preference: 3,
			},
			{
				TeamID:     uuid.MustParse("dddddddd-dddd-dddd-dddd-dddddddddddd"),
				Preference: 4,
			},
			{
				TeamID:     uuid.MustParse("eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee"),
				Preference: 5,
			},
			{
				TeamID:     uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff"),
				Preference: 6,
			},
		},
		SkillResponses: []surveyDTO.StudentSkillResponse{
			{
				SkillID:    uuid.MustParse("11111111-1111-1111-1111-111111111111"),
				SkillLevel: db.SkillLevelOk,
			},
			{
				SkillID:    uuid.MustParse("22222222-2222-2222-2222-222222222222"),
				SkillLevel: db.SkillLevelGood,
			},
			{
				SkillID:    uuid.MustParse("33333333-3333-3333-3333-333333333333"),
				SkillLevel: db.SkillLevelBad,
			},
			{
				SkillID:    uuid.MustParse("44444444-4444-4444-4444-444444444444"),
				SkillLevel: db.SkillLevelVeryGood,
			},
			{
				SkillID:    uuid.MustParse("55555555-5555-5555-5555-555555555555"),
				SkillLevel: db.SkillLevelOk,
			},
		},
	}

	body, _ := json.Marshal(surveyResponse)
	req, _ := http.NewRequest("POST", "/api/course_phase/"+coursePhaseID+"/survey/answers", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)
}

func (suite *SurveyRouterTestSuite) TestSubmitSurveyResponseInvalidJSON() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	req, _ := http.NewRequest("POST", "/api/course_phase/"+coursePhaseID+"/survey/answers", bytes.NewBuffer([]byte("invalid json")))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *SurveyRouterTestSuite) TestSetSurveyTimeframe() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"

	testMiddleware := func(allowedRoles ...string) gin.HandlerFunc {
		return sdkTestUtils.MockAuthMiddlewareWithEmail(allowedRoles, "lecturer@example.com", "03711111", "ab12cde")
	}

	// Use a local router to avoid overwriting the shared suite router
	localRouter := gin.Default()
	api := localRouter.Group("/api/course_phase/:coursePhaseID")
	RegisterRoutes(api, suite.surveyService, testMiddleware)

	timeframeReq := surveyDTO.SurveyTimeframe{
		SurveyStart:    time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC),
		SurveyDeadline: time.Date(2030, 12, 31, 23, 59, 59, 0, time.UTC),
	}

	body, _ := json.Marshal(timeframeReq)
	req, _ := http.NewRequest("PUT", "/api/course_phase/"+coursePhaseID+"/survey/timeframe", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()

	localRouter.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)
}

func (suite *SurveyRouterTestSuite) TestGetSurveyStatisticsWhileSurveyOpen() {
	req, _ := http.NewRequest("GET", "/api/course_phase/4179d58a-d00d-4fa7-94a5-397bc69fab02/survey/statistics", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var stats surveyDTO.SurveyStatistics
	err := json.Unmarshal(resp.Body.Bytes(), &stats)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), int64(6), stats.RespondentCount)
	assert.Len(suite.T(), stats.TeamPopularityStatistics, 6)
	assert.NotEmpty(suite.T(), stats.SkillDistributionStatistics)

	mostPopular := stats.TeamPopularityStatistics[0]
	assert.Equal(suite.T(), "Team Alpha", mostPopular.TeamName)
	assert.Equal(suite.T(), int64(6), mostPopular.ResponseCount)
	assert.NotNil(suite.T(), mostPopular.AvgPreference)

	unratedTeam := stats.TeamPopularityStatistics[len(stats.TeamPopularityStatistics)-1]
	assert.Equal(suite.T(), "Team Zeta", unratedTeam.TeamName)
	assert.Equal(suite.T(), int64(0), unratedTeam.ResponseCount)
	assert.Nil(suite.T(), unratedTeam.AvgPreference)
	assert.NotNil(suite.T(), unratedTeam.PreferenceCounts)
	assert.Empty(suite.T(), unratedTeam.PreferenceCounts)

	var unratedSkill *surveyDTO.SkillDistributionStats
	for i := range stats.SkillDistributionStatistics {
		if stats.SkillDistributionStatistics[i].SkillName == "Kotlin" {
			unratedSkill = &stats.SkillDistributionStatistics[i]
		}
	}
	assert.NotNil(suite.T(), unratedSkill, "skills without responses should still be listed")
	assert.Empty(suite.T(), unratedSkill.LevelCounts)
}

func (suite *SurveyRouterTestSuite) TestGetSurveyStatisticsEmptyPhase() {
	req, _ := http.NewRequest("GET", "/api/course_phase/"+uuid.NewString()+"/survey/statistics", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var stats surveyDTO.SurveyStatistics
	err := json.Unmarshal(resp.Body.Bytes(), &stats)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), int64(0), stats.RespondentCount)
	assert.Empty(suite.T(), stats.TeamPopularityStatistics)
	assert.Empty(suite.T(), stats.SkillDistributionStatistics)
}

func TestSurveyRouterTestSuite(t *testing.T) {
	suite.Run(t, new(SurveyRouterTestSuite))
}

func (suite *SurveyRouterTestSuite) TestSurveyIsNotFoundWhileTurnedOff() {
	coursePhaseID := uuid.New()
	_, err := suite.surveyService.conn.Exec(suite.suiteCtx,
		`INSERT INTO matching_config (course_phase_id, survey_enabled) VALUES ($1, FALSE)`, coursePhaseID)
	suite.Require().NoError(err)

	for _, request := range []struct{ method, body string }{{"GET", ""}, {"POST", `{"teamPreferences":[],"skillResponses":[]}`}} {
		path := "/api/course_phase/" + coursePhaseID.String() + "/survey/form"
		if request.method == "POST" {
			path = "/api/course_phase/" + coursePhaseID.String() + "/survey/answers"
		}
		req, _ := http.NewRequest(request.method, path, bytes.NewBufferString(request.body))
		resp := httptest.NewRecorder()
		suite.router.ServeHTTP(resp, req)
		suite.Equal(http.StatusNotFound, resp.Code, request.method)
		suite.JSONEq(`{"error":"survey not active"}`, resp.Body.String())
	}
}

func (suite *SurveyRouterTestSuite) TestSubmitOutsideTheSurveyWindowIsAClientError() {
	coursePhaseID := uuid.New()
	_, err := suite.surveyService.conn.Exec(suite.suiteCtx,
		`INSERT INTO matching_config (course_phase_id, preference_mode, skills_enabled) VALUES ($1, 'none', FALSE)`, coursePhaseID)
	suite.Require().NoError(err)
	submit := func() *httptest.ResponseRecorder {
		req, _ := http.NewRequest("POST", "/api/course_phase/"+coursePhaseID.String()+"/survey/answers", bytes.NewBufferString(`{}`))
		resp := httptest.NewRecorder()
		suite.router.ServeHTTP(resp, req)
		return resp
	}

	suite.Equal(http.StatusNotFound, submit().Code, "no timeframe")

	suite.Require().NoError(suite.surveyService.SetSurveyTimeframe(suite.suiteCtx, coursePhaseID, time.Now().Add(time.Hour), time.Now().Add(2*time.Hour)))
	suite.Equal(http.StatusBadRequest, submit().Code, "not started")

	suite.Require().NoError(suite.surveyService.SetSurveyTimeframe(suite.suiteCtx, coursePhaseID, time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour)))
	suite.Equal(http.StatusBadRequest, submit().Code, "deadline passed")
}

func (suite *SurveyRouterTestSuite) TestSetSurveyTimeframeWithDeadlineBeforeStart() {
	body, _ := json.Marshal(surveyDTO.SurveyTimeframe{
		SurveyStart:    time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC),
		SurveyDeadline: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	req, _ := http.NewRequest("PUT", "/api/course_phase/"+uuid.NewString()+"/survey/timeframe", bytes.NewBuffer(body))
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	suite.Equal(http.StatusBadRequest, resp.Code)
	suite.Contains(resp.Body.String(), "survey start must be before survey deadline")
}
