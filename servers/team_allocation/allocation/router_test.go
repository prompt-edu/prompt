package allocation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt/servers/team_allocation/allocation/allocationDTO"
	"github.com/prompt-edu/prompt/servers/team_allocation/coreRequests"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

const (
	scopedTutorLogin  = "ab12cde"
	projectLeadLogin  = "pl34ead"
	teamGammaParticip = "99999999-9999-9999-9999-999999999993"
	teamAlphaParticip = "99999999-9999-9999-9999-999999999991"
	teamBetaParticip  = "99999999-9999-9999-9999-999999999992"

	// The write fixtures live in their own course phase so allocation writes cannot
	// disturb the read assertions above, whatever order the suite runs in.
	writePhase         = "5179d58a-d00d-4fa7-94a5-397bc69fab03"
	teamDelta          = "dddddddd-dddd-dddd-dddd-dddddddddddd"
	teamEpsilon        = "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee"
	tutorFreeParticip  = "99999999-9999-9999-9999-999999999995"
	deltaParticip      = "99999999-9999-9999-9999-999999999996"
	epsilonParticip    = "99999999-9999-9999-9999-999999999997"
	staffFreeParticip  = "99999999-9999-9999-9999-99999999999a"
	unknownParticipant = "99999999-9999-9999-9999-9999999999ff"

	tutorlessPhase    = "6179d58a-d00d-4fa7-94a5-397bc69fab04"
	tutorlessParticip = "99999999-9999-9999-9999-9999999999b1"
)

// tutorAuthMiddleware mocks an authenticated CourseEditor (non-lecturer) so the tutor-scoping
// middleware resolves a team instead of taking the lecturer/admin pass-through branch.
func tutorAuthMiddleware(login string) func(allowedRoles ...string) gin.HandlerFunc {
	return roleAuthMiddleware(keycloakTokenVerifier.TokenUser{
		IsEditor:        true,
		IsLecturer:      false,
		UniversityLogin: login,
	})
}

// roleAuthMiddleware sets tokenUser and answers 403 unless the route admits one of the roles
// the user holds, as the SDK's authorization middleware does for the built-in roles.
func roleAuthMiddleware(tokenUser keycloakTokenVerifier.TokenUser) func(allowedRoles ...string) gin.HandlerFunc {
	return func(allowedRoles ...string) gin.HandlerFunc {
		return func(c *gin.Context) {
			admits := func(role string, held bool) bool { return held && slices.Contains(allowedRoles, role) }
			if !admits(promptSDK.PromptAdmin, tokenUser.Roles[promptSDK.PromptAdmin]) &&
				!admits(promptSDK.PromptLecturer, tokenUser.Roles[promptSDK.PromptLecturer]) &&
				!admits(promptSDK.CourseLecturer, tokenUser.IsLecturer) &&
				!admits(promptSDK.CourseEditor, tokenUser.IsEditor) &&
				!admits(promptSDK.CourseStudent, tokenUser.IsStudentOfCourse) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Access denied"})
				return
			}
			keycloakTokenVerifier.SetTokenUser(c, tokenUser)
			c.Next()
		}
	}
}

// lecturerAuthMiddleware mocks a course lecturer, who keeps unrestricted write access.
func lecturerAuthMiddleware() func(allowedRoles ...string) gin.HandlerFunc {
	return roleAuthMiddleware(keycloakTokenVerifier.TokenUser{IsLecturer: true})
}

// promptLecturerTutorAuthMiddleware mocks a tutor who also holds the global
// PROMPT_Lecturer role. The write routes do not admit that role directly, so the
// user arrives as a course editor.
func promptLecturerTutorAuthMiddleware(login string) func(allowedRoles ...string) gin.HandlerFunc {
	return roleAuthMiddleware(keycloakTokenVerifier.TokenUser{
		Roles:           map[string]bool{promptSDK.PromptLecturer: true},
		IsEditor:        true,
		IsLecturer:      false,
		UniversityLogin: login,
	})
}

// stubParticipants replaces the core lookup with a fixed membership set.
func stubParticipants(courseParticipationIDs ...string) participantResolver {
	return func(authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, error) {
		participants := make(map[uuid.UUID]coreRequests.Participant, len(courseParticipationIDs))
		for _, id := range courseParticipationIDs {
			participants[uuid.MustParse(id)] = coreRequests.Participant{FirstName: "Test", LastName: "Student"}
		}
		return participants, nil
	}
}

func (suite *AllocationRouterTestSuite) routerAs(login string) *gin.Engine {
	router := gin.New()
	api := router.Group("/api/course_phase/:coursePhaseID")
	RegisterRoutes(api, suite.allocationService, tutorAuthMiddleware(login))
	return router
}

type AllocationRouterTestSuite struct {
	suite.Suite
	router            *gin.Engine
	suiteCtx          context.Context
	cleanup           func()
	allocationService *AllocationService
}

func (suite *AllocationRouterTestSuite) SetupSuite() {
	suite.suiteCtx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.suiteCtx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/allocations.sql")
	if err != nil {
		suite.T().Fatalf("Failed to set up test database: %v", err)
	}
	suite.cleanup = cleanup
	suite.allocationService = NewAllocationService(*testDB.Queries, testDB.Conn, matching.NewMatchingService(*testDB.Queries, testDB.Conn))
	suite.allocationService.resolveParticipants = stubParticipants(tutorFreeParticip, deltaParticip, epsilonParticip, staffFreeParticip)
	suite.router = gin.Default()
	api := suite.router.Group("/api/course_phase/:coursePhaseID")
	testMiddleware := func(allowedRoles ...string) gin.HandlerFunc {
		return sdkTestUtils.MockAuthMiddlewareWithEmail(allowedRoles, "admin@example.com", "03711111", "ab12cde")
	}
	RegisterRoutes(api, suite.allocationService, testMiddleware)
}

func (suite *AllocationRouterTestSuite) TearDownSuite() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *AllocationRouterTestSuite) TestGetAllAllocations() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var allocations []map[string]interface{}
	err := json.Unmarshal(resp.Body.Bytes(), &allocations)
	assert.NoError(suite.T(), err)
	assert.Greater(suite.T(), len(allocations), 0, "Should return a list of allocations")
}

func (suite *AllocationRouterTestSuite) TestGetAllAllocationsInvalidCoursePhaseID() {
	req, _ := http.NewRequest("GET", "/api/course_phase/invalid-uuid/allocation", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *AllocationRouterTestSuite) TestGetAllocationByCourseParticipationID() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	courseParticipationID := "99999999-9999-9999-9999-999999999991"
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation/"+courseParticipationID, nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var allocation allocationDTO.Allocation
	err := json.Unmarshal(resp.Body.Bytes(), &allocation)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), new(uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")), allocation.TeamAllocation)
}

func (suite *AllocationRouterTestSuite) TestGetAllocationByCourseParticipationIDInvalidID() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation/invalid-uuid", nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

// A participant without a team gets null rather than a 404, which promptSDK.ResolveParticipation
// would turn into an error for every phase that resolves the team allocation.
func (suite *AllocationRouterTestSuite) TestGetAllocationByCourseParticipationIDWithoutTeam() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	nonExistentID := uuid.New().String()
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation/"+nonExistentID, nil)
	resp := httptest.NewRecorder()

	suite.router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)
	assert.JSONEq(suite.T(), `{"teamAllocation": null}`, resp.Body.String())
}

func (suite *AllocationRouterTestSuite) TestTutorSeesOnlyOwnTeamAllocations() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	router := suite.routerAs(scopedTutorLogin)
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation", nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var allocations []map[string]interface{}
	assert.NoError(suite.T(), json.Unmarshal(resp.Body.Bytes(), &allocations))
	assert.Len(suite.T(), allocations, 1, "Tutor should only see allocations for their team")
	assert.Equal(suite.T(), teamAlphaParticip, allocations[0]["courseParticipationID"])
}

func (suite *AllocationRouterTestSuite) TestTutorOfSeveralTeamsSeesTheirAllocations() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	router := suite.routerAs(projectLeadLogin)
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation", nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)
	var allocations []map[string]interface{}
	assert.NoError(suite.T(), json.Unmarshal(resp.Body.Bytes(), &allocations))
	participations := make([]interface{}, 0, len(allocations))
	for _, allocation := range allocations {
		participations = append(participations, allocation["courseParticipationID"])
	}
	assert.ElementsMatch(suite.T(), []interface{}{teamAlphaParticip, teamGammaParticip}, participations)

	for participation, expected := range map[string]int{teamAlphaParticip: http.StatusOK, teamGammaParticip: http.StatusOK, teamBetaParticip: http.StatusForbidden} {
		req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation/"+participation, nil)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		assert.Equal(suite.T(), expected, resp.Code, "allocation of %s", participation)
	}
}

func (suite *AllocationRouterTestSuite) TestTutorOfSeveralTeamsCannotWrite() {
	router := suite.routerAs(projectLeadLogin)
	resp := suite.putAllocation(router, writePhase, unknownParticipant, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusForbidden, resp.Code)

	_, err := suite.allocationService.queries.GetAllocationForStudent(suite.suiteCtx, db.GetAllocationForStudentParams{
		CourseParticipationID: uuid.MustParse(unknownParticipant),
		CoursePhaseID:         uuid.MustParse(writePhase),
	})
	assert.ErrorIs(suite.T(), err, pgx.ErrNoRows, "the refused write must not allocate the participant")
}

func (suite *AllocationRouterTestSuite) TestTutorAllowedOnOwnAllocation() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	router := suite.routerAs(scopedTutorLogin)
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation/"+teamAlphaParticip, nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)
}

func (suite *AllocationRouterTestSuite) TestTutorForbiddenOnOtherAllocation() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	router := suite.routerAs(scopedTutorLogin)
	req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+"/allocation/"+teamBetaParticip, nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusForbidden, resp.Code)
}

func (suite *AllocationRouterTestSuite) TestEditorWithoutTutorRowForbiddenInPhaseWithTutors() {
	coursePhaseID := "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	for _, login := range []string{"zz99zzz", ""} {
		router := suite.routerAs(login)
		for _, path := range []string{"/allocation", "/allocation/" + teamAlphaParticip} {
			req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID+path, nil)
			resp := httptest.NewRecorder()

			router.ServeHTTP(resp, req)

			assert.Equal(suite.T(), http.StatusForbidden, resp.Code, "login %q on %s", login, path)
		}
	}
}

func (suite *AllocationRouterTestSuite) TestEditorReadsButCannotWriteInPhaseWithoutTutors() {
	router := suite.routerAs("zz99zzz")
	req, _ := http.NewRequest("GET", "/api/course_phase/"+tutorlessPhase+"/allocation", nil)
	resp := httptest.NewRecorder()

	router.ServeHTTP(resp, req)

	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var allocations []map[string]interface{}
	assert.NoError(suite.T(), json.Unmarshal(resp.Body.Bytes(), &allocations))
	assert.Len(suite.T(), allocations, 2, "An editor in a phase without tutors should see every allocation of the phase")

	deleteResp := suite.deleteAllocation(router, tutorlessPhase, tutorlessParticip)
	assert.Equal(suite.T(), http.StatusForbidden, deleteResp.Code, "an editor must not write allocations")
}

func (suite *AllocationRouterTestSuite) putAllocation(router *gin.Engine, coursePhaseID, courseParticipationID, body string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest(http.MethodPut, "/api/course_phase/"+coursePhaseID+"/allocation/"+courseParticipationID, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	return resp
}

func (suite *AllocationRouterTestSuite) deleteAllocation(router *gin.Engine, coursePhaseID, courseParticipationID string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest(http.MethodDelete, "/api/course_phase/"+coursePhaseID+"/allocation/"+courseParticipationID, nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	return resp
}

func (suite *AllocationRouterTestSuite) storedTeam(courseParticipationID string) (uuid.UUID, error) {
	return suite.allocationService.GetAllocationByCourseParticipationID(suite.suiteCtx, uuid.MustParse(courseParticipationID), uuid.MustParse(writePhase))
}

func (suite *AllocationRouterTestSuite) TestAdminAssignsParticipantToAnyTeam() {
	resp := suite.putAllocation(suite.router, writePhase, staffFreeParticip, `{"teamID":"`+teamEpsilon+`"}`)
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	var allocation allocationDTO.Allocation
	assert.NoError(suite.T(), json.Unmarshal(resp.Body.Bytes(), &allocation))
	assert.Equal(suite.T(), new(uuid.MustParse(teamEpsilon)), allocation.TeamAllocation)

	stored, err := suite.allocationService.queries.GetAllocationForStudent(suite.suiteCtx, db.GetAllocationForStudentParams{
		CourseParticipationID: uuid.MustParse(staffFreeParticip),
		CoursePhaseID:         uuid.MustParse(writePhase),
	})
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), uuid.MustParse(teamEpsilon), stored.TeamID)
	assert.Equal(suite.T(), "Test", stored.StudentFirstName, "the participant's name is cached on the allocation")
	assert.Equal(suite.T(), "Student", stored.StudentLastName)
}

func (suite *AllocationRouterTestSuite) TestCourseLecturerMovesParticipantBetweenTeams() {
	router := gin.New()
	api := router.Group("/api/course_phase/:coursePhaseID")
	RegisterRoutes(api, suite.allocationService, lecturerAuthMiddleware())

	resp := suite.putAllocation(router, writePhase, epsilonParticip, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	teamID, err := suite.storedTeam(epsilonParticip)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), uuid.MustParse(teamDelta), teamID)

	// Restore the seeded allocation so the other cases see the fixture unchanged.
	restore := suite.putAllocation(router, writePhase, epsilonParticip, `{"teamID":"`+teamEpsilon+`"}`)
	assert.Equal(suite.T(), http.StatusOK, restore.Code)
}

func (suite *AllocationRouterTestSuite) TestCourseLecturerRemovesAllocation() {
	router := suite.routerWith(lecturerAuthMiddleware())

	resp := suite.putAllocation(router, writePhase, staffFreeParticip, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusOK, resp.Code)

	deleteResp := suite.deleteAllocation(router, writePhase, staffFreeParticip)
	assert.Equal(suite.T(), http.StatusNoContent, deleteResp.Code)

	_, err := suite.storedTeam(staffFreeParticip)
	assert.Error(suite.T(), err, "the allocation must be gone")
}

func (suite *AllocationRouterTestSuite) TestTutorCannotWriteOwnTeamAllocations() {
	router := suite.routerAs(scopedTutorLogin)

	assignResp := suite.putAllocation(router, writePhase, tutorFreeParticip, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusForbidden, assignResp.Code, "a tutor must not pick up an unallocated participant")

	_, err := suite.storedTeam(tutorFreeParticip)
	assert.Error(suite.T(), err, "a refused write must not create an allocation")

	pullResp := suite.putAllocation(router, writePhase, epsilonParticip, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusForbidden, pullResp.Code, "a tutor must not pull a participant into their team")

	deleteResp := suite.deleteAllocation(router, writePhase, deltaParticip)
	assert.Equal(suite.T(), http.StatusForbidden, deleteResp.Code, "a tutor must not remove a participant from their team")

	teamID, err := suite.storedTeam(deltaParticip)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), uuid.MustParse(teamDelta), teamID, "the tutor's own team must be untouched")
}

func (suite *AllocationRouterTestSuite) TestNonTutorEditorCannotWrite() {
	router := suite.routerAs("zz99zzz")
	resp := suite.putAllocation(router, writePhase, staffFreeParticip, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusForbidden, resp.Code, "an editor without a tutor record must not write")

	deleteResp := suite.deleteAllocation(router, writePhase, epsilonParticip)
	assert.Equal(suite.T(), http.StatusForbidden, deleteResp.Code)
}

func (suite *AllocationRouterTestSuite) TestDeleteUnknownAllocationReturnsNotFound() {
	resp := suite.deleteAllocation(suite.router, writePhase, unknownParticipant)
	assert.Equal(suite.T(), http.StatusNotFound, resp.Code)
}

func (suite *AllocationRouterTestSuite) TestUpdateAllocationRejectsTeamFromAnotherPhase() {
	resp := suite.putAllocation(suite.router, writePhase, staffFreeParticip, `{"teamID":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"}`)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *AllocationRouterTestSuite) TestUpdateAllocationRejectsNonParticipant() {
	resp := suite.putAllocation(suite.router, writePhase, unknownParticipant, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)

	_, err := suite.storedTeam(unknownParticipant)
	assert.Error(suite.T(), err, "a rejected write must not create an allocation")
}

func (suite *AllocationRouterTestSuite) TestUpdateAllocationFailsClosedWhenCoreIsUnavailable() {
	original := suite.allocationService.resolveParticipants
	suite.allocationService.resolveParticipants = func(authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, error) {
		return nil, errors.New("core unreachable")
	}
	defer func() { suite.allocationService.resolveParticipants = original }()

	resp := suite.putAllocation(suite.router, writePhase, unknownParticipant, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusBadGateway, resp.Code)

	_, err := suite.storedTeam(unknownParticipant)
	assert.Error(suite.T(), err, "an unverified write must not reach the database")
}

func (suite *AllocationRouterTestSuite) TestUpdateAllocationRejectsOversizedBody() {
	body := `{"teamID":"` + teamDelta + `","padding":"` + strings.Repeat("x", maxAllocationBodyBytes) + `"}`
	resp := suite.putAllocation(suite.router, writePhase, staffFreeParticip, body)
	assert.Equal(suite.T(), http.StatusRequestEntityTooLarge, resp.Code)
}

func (suite *AllocationRouterTestSuite) TestUpdateAllocationRejectsMissingTeamID() {
	resp := suite.putAllocation(suite.router, writePhase, staffFreeParticip, `{}`)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)
}

func (suite *AllocationRouterTestSuite) TestUpdateAllocationRejectsInvalidIDs() {
	resp := suite.putAllocation(suite.router, "invalid-uuid", staffFreeParticip, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusBadRequest, resp.Code)

	nilParticipation := suite.putAllocation(suite.router, writePhase, uuid.Nil.String(), `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusBadRequest, nilParticipation.Code)
}

func (suite *AllocationRouterTestSuite) routerWith(authMiddleware func(allowedRoles ...string) gin.HandlerFunc) *gin.Engine {
	router := gin.New()
	api := router.Group("/api/course_phase/:coursePhaseID")
	RegisterRoutes(api, suite.allocationService, authMiddleware)
	return router
}

func (suite *AllocationRouterTestSuite) TestPromptLecturerTutorCannotWrite() {
	router := suite.routerWith(promptLecturerTutorAuthMiddleware(scopedTutorLogin))

	resp := suite.putAllocation(router, writePhase, deltaParticip, `{"teamID":"`+teamDelta+`"}`)
	assert.Equal(suite.T(), http.StatusForbidden, resp.Code, "the global lecturer role must not grant a tutor write access")

	deleteResp := suite.deleteAllocation(router, writePhase, deltaParticip)
	assert.Equal(suite.T(), http.StatusForbidden, deleteResp.Code)

	teamID, err := suite.storedTeam(deltaParticip)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), uuid.MustParse(teamDelta), teamID)
}

func TestAllocationRouterTestSuite(t *testing.T) {
	suite.Run(t, new(AllocationRouterTestSuite))
}

func (suite *AllocationRouterTestSuite) TestStudentsSeeOnlyThePublishedAllocation() {
	coursePhaseID, teamID, studentID := uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		_, err := suite.allocationService.conn.Exec(suite.suiteCtx, sql, args...)
		suite.Require().NoError(err)
	}
	exec(`INSERT INTO team (id, name, course_phase_id) VALUES ($1, 'Apollo', $2)`, teamID, coursePhaseID)
	exec(`INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id) VALUES ($1, $2, $3, $4)`,
		uuid.New(), studentID, teamID, coursePhaseID)

	router := gin.New()
	RegisterRoutes(router.Group("/api/course_phase/:coursePhaseID"), suite.allocationService,
		roleAuthMiddleware(keycloakTokenVerifier.TokenUser{IsStudentOfCourse: true, CourseParticipationID: studentID}))
	request := func(path string) *httptest.ResponseRecorder {
		req, _ := http.NewRequest("GET", "/api/course_phase/"+coursePhaseID.String()+"/allocation"+path, nil)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	get := func(path string) *httptest.ResponseRecorder {
		resp := request(path)
		suite.Require().Equal(http.StatusOK, resp.Code)
		return resp
	}

	suite.JSONEq(`[]`, get("").Body.String(), "the saved allocation is not published yet")
	suite.JSONEq(`{"teamAllocation":null}`, get("/"+studentID.String()).Body.String())

	otherStudentID := uuid.New()
	exec(`INSERT INTO published_placement (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3), ($1, $4, $3)`,
		coursePhaseID, studentID, teamID, otherStudentID)
	suite.JSONEq(`[{"courseParticipationID":"`+studentID.String()+`","teamAllocation":"`+teamID.String()+`"}]`, get("").Body.String(),
		"students see their own allocation only")
	suite.JSONEq(`{"teamAllocation":"`+teamID.String()+`"}`, get("/"+studentID.String()).Body.String())
	suite.Equal(http.StatusForbidden, request("/"+otherStudentID.String()).Code)
}
