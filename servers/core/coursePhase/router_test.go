package coursePhase

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt/servers/core/coursePhase/coursePhaseDTO"
	"github.com/prompt-edu/prompt/servers/core/coursePhase/resolution"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt/servers/core/meta"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type RouterTestSuite struct {
	suite.Suite
	router             *gin.Engine
	ctx                context.Context
	cleanup            func()
	coursePhaseService *CoursePhaseService
	validation         *permissionValidation.ValidationService
}

func (suite *RouterTestSuite) SetupSuite() {
	suite.ctx = context.Background()

	// Set up PostgreSQL container
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/course_phase_test.sql")
	if err != nil {
		log.Fatalf("Failed to set up test database: %v", err)
	}

	suite.cleanup = cleanup
	suite.coursePhaseService = NewCoursePhaseService(*testDB.Queries, testDB.Conn, resolution.NewResolutionService("localhost:8080"))
	suite.validation = permissionValidation.NewValidationService(*testDB.Queries)

	suite.router = setupRouter(suite.coursePhaseService)
}

func (suite *RouterTestSuite) TearDownSuite() {
	suite.cleanup()
}

func setupRouter(service *CoursePhaseService) *gin.Engine {
	router := gin.Default()
	api := router.Group("/api")
	authMiddleware := func() gin.HandlerFunc {
		return sdkTestUtils.MockAuthMiddleware([]string{"PROMPT_Admin", "iPraktikum-ios24245-Lecturer"})
	}
	permissionIDMiddleware := sdkTestUtils.MockPermissionMiddleware
	setupCoursePhaseRouter(api, service, authMiddleware, permissionIDMiddleware, permissionIDMiddleware)
	return router
}

func (suite *RouterTestSuite) TestGetCoursePhaseByID() {
	req := httptest.NewRequest(http.MethodGet, "/api/course_phases/3d1f3b00-87f3-433b-a713-178c4050411b", nil)
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var coursePhase coursePhaseDTO.CoursePhase
	err := json.Unmarshal(w.Body.Bytes(), &coursePhase)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Test", coursePhase.Name, "Expected course phase name to match")
	assert.False(suite.T(), coursePhase.IsInitialPhase, "Expected course phase to not be an initial phase")
	assert.Equal(suite.T(), uuid.MustParse("3f42d322-e5bf-4faa-b576-51f2cab14c2e"), coursePhase.CourseID, "Expected CourseID to match")
	assert.Equal(suite.T(), uuid.MustParse("7dc1c4e8-4255-4874-80a0-0c12b958744b"), coursePhase.CoursePhaseTypeID, "Expected CoursePhaseTypeID to match")
	assert.Equal(suite.T(), "test-value", coursePhase.RestrictedData["test-key"], "Expected MetaData to match")
}

// The Admins of a course's org are Lecturer-equivalent on it, so they see its restricted data. The
// Admins of its parent org or of another org see the phase as its students do, without it.
func (suite *RouterTestSuite) TestGetCoursePhaseByIDRestrictedDataForOrgAdmins() {
	const labPhaseID = "4b7e0c2a-1f3d-4e5a-9b6c-7d8e9f0a1b24"
	const labStudent = "ws2526-Lab-" + permissionValidation.CourseStudent

	tests := []struct {
		name               string
		roles              []string
		seesRestrictedData bool
	}{
		{name: "admin of the course's org", roles: []string{"org-ase-lab-Admin"}, seesRestrictedData: true},
		{name: "admin of the parent org", roles: []string{"org-ase-Admin", labStudent}},
		{name: "admin of another org", roles: []string{"org-other-Admin", labStudent}},
	}

	for _, tc := range tests {
		suite.Run(tc.name, func() {
			router := gin.New()
			authMiddleware := func() gin.HandlerFunc {
				return func(c *gin.Context) {
					c.Set(keycloakTokenVerifier.CtxTokenIssuedAt, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
					sdkTestUtils.MockAuthMiddleware(tc.roles)(c)
				}
			}
			RegisterRoutes(router.Group("/api"), suite.coursePhaseService, authMiddleware, suite.validation.CheckCoursePhasePermission, suite.validation.CheckCoursePermission)

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/course_phases/"+labPhaseID, nil))

			suite.Require().Equal(http.StatusOK, w.Code)
			var coursePhase coursePhaseDTO.CoursePhase
			suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &coursePhase))
			if tc.seesRestrictedData {
				suite.Equal("lab-value", coursePhase.RestrictedData["lab-key"])
			} else {
				suite.Empty(coursePhase.RestrictedData)
			}
		})
	}
}

func (suite *RouterTestSuite) TestCreateCoursePhase() {
	jsonData := `{"new_key": "new_value"}`
	var data meta.MetaData
	err := json.Unmarshal([]byte(jsonData), &data)
	assert.NoError(suite.T(), err)

	jsonData = `{"new_key2": "new_value"}`
	var studentData meta.MetaData
	err = json.Unmarshal([]byte(jsonData), &studentData)
	assert.NoError(suite.T(), err)

	newCoursePhase := coursePhaseDTO.CreateCoursePhase{
		Name:                "New Phase",
		IsInitialPhase:      false,
		RestrictedData:      data,
		StudentReadableData: studentData,
		CoursePhaseTypeID:   uuid.MustParse("7dc1c4e8-4255-4874-80a0-0c12b958744c"),
	}

	body, _ := json.Marshal(newCoursePhase)
	req := httptest.NewRequest(http.MethodPost, "/api/course_phases/course/3f42d322-e5bf-4faa-b576-51f2cab14c2e", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusCreated, w.Code)

	var createdCoursePhase coursePhaseDTO.CoursePhase
	err = json.Unmarshal(w.Body.Bytes(), &createdCoursePhase)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "New Phase", createdCoursePhase.Name, "Expected course phase name to match")
	assert.False(suite.T(), createdCoursePhase.IsInitialPhase, "Expected course phase to not be an initial phase")
	assert.Equal(suite.T(), uuid.MustParse("3f42d322-e5bf-4faa-b576-51f2cab14c2e"), createdCoursePhase.CourseID, "Expected CourseID to match")
	assert.Equal(suite.T(), newCoursePhase.RestrictedData, createdCoursePhase.RestrictedData, "Expected MetaData to match")
	assert.Equal(suite.T(), newCoursePhase.StudentReadableData, createdCoursePhase.StudentReadableData, "Expected MetaData to match")
	assert.Equal(suite.T(), newCoursePhase.CoursePhaseTypeID, createdCoursePhase.CoursePhaseTypeID, "Expected CoursePhaseTypeID to match")
}

func (suite *RouterTestSuite) TestUpdateCoursePhase() {
	jsonData := `{"updated_key": "updated_value"}`
	var data meta.MetaData
	err := json.Unmarshal([]byte(jsonData), &data)
	assert.NoError(suite.T(), err)

	jsonData = `{"new_key2": "new_value"}`
	var studentData meta.MetaData
	err = json.Unmarshal([]byte(jsonData), &studentData)
	assert.NoError(suite.T(), err)

	updatedCoursePhase := coursePhaseDTO.UpdateCoursePhase{
		Name:                pgtype.Text{Valid: true, String: "Updated Phase"},
		RestrictedData:      data,
		StudentReadableData: studentData,
	}

	body, _ := json.Marshal(updatedCoursePhase)
	req := httptest.NewRequest(http.MethodPut, "/api/course_phases/3d1f3b00-87f3-433b-a713-178c4050411b", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	// Verify the update by fetching the updated course phase
	fetchReq := httptest.NewRequest(http.MethodGet, "/api/course_phases/3d1f3b00-87f3-433b-a713-178c4050411b", nil)
	fetchRes := httptest.NewRecorder()
	suite.router.ServeHTTP(fetchRes, fetchReq)

	assert.Equal(suite.T(), http.StatusOK, fetchRes.Code)

	var fetchedCoursePhase coursePhaseDTO.CoursePhase
	err = json.Unmarshal(fetchRes.Body.Bytes(), &fetchedCoursePhase)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Updated Phase", fetchedCoursePhase.Name, "Expected updated course phase name to match")
	assert.Equal(suite.T(), updatedCoursePhase.RestrictedData["updated_key"], fetchedCoursePhase.RestrictedData["updated_key"], "Expected updated metadata to match")
	assert.Equal(suite.T(), "test-value", fetchedCoursePhase.RestrictedData["test-key"], "Expected existing metadata to match")
	assert.Equal(suite.T(), updatedCoursePhase.StudentReadableData["new_key2"], fetchedCoursePhase.StudentReadableData["new_key2"], "Expected updated metadata to match")

}

func (suite *RouterTestSuite) TestUpdateCoursePhaseIgnoresBodyID() {
	pathPhaseID := "92bb0532-39e5-453d-bc50-fa61ea0128b2"
	bodyPhaseID := "3d1f3b00-87f3-433b-a713-178c4050411b"

	body := `{"id": "` + bodyPhaseID + `", "name": "Renamed Through Path"}`
	req := httptest.NewRequest(http.MethodPut, "/api/course_phases/"+pathPhaseID, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusOK, w.Code)

	pathPhase, err := suite.coursePhaseService.GetCoursePhaseByID(suite.ctx, uuid.MustParse(pathPhaseID))
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Renamed Through Path", pathPhase.Name)

	bodyPhase, err := suite.coursePhaseService.GetCoursePhaseByID(suite.ctx, uuid.MustParse(bodyPhaseID))
	assert.NoError(suite.T(), err)
	assert.NotEqual(suite.T(), "Renamed Through Path", bodyPhase.Name)
}

func (suite *RouterTestSuite) TestCreateCoursePhaseIgnoresBodyCourseID() {
	body := `{"courseID": "` + uuid.NewString() + `", "name": "Body Course Ignored", "coursePhaseTypeID": "7dc1c4e8-4255-4874-80a0-0c12b958744c"}`
	req := httptest.NewRequest(http.MethodPost, "/api/course_phases/course/3f42d322-e5bf-4faa-b576-51f2cab14c2e", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusCreated, w.Code)

	var created coursePhaseDTO.CoursePhase
	assert.NoError(suite.T(), json.Unmarshal(w.Body.Bytes(), &created))
	assert.Equal(suite.T(), uuid.MustParse("3f42d322-e5bf-4faa-b576-51f2cab14c2e"), created.CourseID)
}

func (suite *RouterTestSuite) TestUpdateCoursePhaseNotFound() {
	req := httptest.NewRequest(http.MethodPut, "/api/course_phases/"+uuid.NewString(), bytes.NewReader([]byte(`{"name": "Missing"}`)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusNotFound, w.Code)
}

func TestRouterTestSuite(t *testing.T) {
	suite.Run(t, new(RouterTestSuite))
}
