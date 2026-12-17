package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt/servers/team_allocation/bodyLimit"
	"github.com/prompt-edu/prompt/servers/team_allocation/copy"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/stretchr/testify/require"
)

const (
	auditActorID             = "44444444-4444-4444-4444-444444444444"
	auditCoursePhaseID       = "10000000-0000-0000-0000-000000000001"
	auditSourceCoursePhaseID = "10000000-0000-0000-0000-000000000002"
	auditTeamID              = "10000000-0000-0000-0000-000000000003"
	auditSkillID             = "10000000-0000-0000-0000-000000000004"
	auditParticipationID     = "10000000-0000-0000-0000-000000000005"
	auditConstraintID        = "10000000-0000-0000-0000-000000000006"
	auditBase                = "/team-allocation/api"
	auditCoursePhaseRoute    = auditBase + "/course_phase/" + auditCoursePhaseID
	auditCoursePhaseTemplate = auditBase + "/course_phase/:coursePhaseID"
	auditCopyRoute           = auditBase + "/copy"
)

type recordingSink struct {
	mutex  sync.Mutex
	events []audit.Event
}

func (s *recordingSink) Record(_ context.Context, e audit.Event) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.events = append(s.events, e)
	return nil
}

func (s *recordingSink) snapshot() []audit.Event {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]audit.Event(nil), s.events...)
}

// waitForEvents polls until at least n events arrived: the audit middleware
// delivers to the sink from a background goroutine.
func (s *recordingSink) waitForEvents(n int) []audit.Event {
	deadline := time.Now().Add(5 * time.Second)
	for {
		events := s.snapshot()
		if len(events) >= n || time.Now().After(deadline) {
			return events
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// auditActorMiddleware populates the token user the default actor extractor
// reads. The SDK's MockAuthMiddleware is unusable here: it sets an empty ID,
// which the extractor rejects.
func auditActorMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		keycloakTokenVerifier.SetTokenUser(c, keycloakTokenVerifier.TokenUser{
			ID:        auditActorID,
			FirstName: "Ada",
			LastName:  "Lovelace",
			Email:     "ada@tum.de",
			Roles:     map[string]bool{promptSDK.PromptAdmin: true},
		})
		c.Next()
	}
}

func passThroughAuthMiddleware(_ ...string) gin.HandlerFunc {
	return func(c *gin.Context) { c.Next() }
}

// newServiceRouter builds the router groups the way promptSDK.Bootstrap does, with the test sink
// in place of core's, and registers main.go's routes on them. The actor middleware stands in for a
// token that authenticates but lacks the role the route requires, which is the denial the audit
// middleware is meant to capture.
func newServiceRouter(t *testing.T, sink audit.Sink) (*gin.Engine, *gin.RouterGroup, *gin.RouterGroup) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(audit.Middleware(sink), auditActorMiddleware())
	api := router.Group("/team-allocation/api")
	coursePhaseApi := api.Group("/course_phase/:coursePhaseID")
	require.NoError(t, registerRoutes(api, coursePhaseApi, undialedPool(t)))
	return router, api, coursePhaseApi
}

// undialedPool satisfies constructors that reject a nil pool; denied requests never reach it.
func undialedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://unused")
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

type auditRouteCase struct {
	name          string
	method        string
	url           string
	action        string
	actionKey     string
	coursePhaseID string
}

func requireDeniedEvent(t *testing.T, tc auditRouteCase) {
	t.Helper()

	sink := &recordingSink{}
	router, _, _ := newServiceRouter(t, sink)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(tc.method, tc.url, nil))
	require.Equal(t, http.StatusUnauthorized, resp.Code)

	events := sink.waitForEvents(1)
	require.Len(t, events, 1)
	require.Equal(t, tc.action, events[0].Action)
	require.Equal(t, tc.actionKey, events[0].ActionKey)
	require.Equal(t, audit.OutcomeDenied, events[0].Outcome)
	require.Equal(t, http.StatusUnauthorized, events[0].HTTPStatus)
	require.Equal(t, tc.coursePhaseID, events[0].CoursePhaseID)
	require.Equal(t, auditActorID, events[0].ActorID)
	require.Equal(t, "Ada Lovelace", events[0].ActorName)
}

func TestAuditMiddlewareUsesDescribedLabels(t *testing.T) {
	tests := []auditRouteCase{
		{
			name:          "team creation",
			method:        http.MethodPost,
			url:           auditCoursePhaseRoute + "/team",
			action:        "Created teams",
			actionKey:     "POST " + auditCoursePhaseTemplate + "/team",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "student name import",
			method:        http.MethodPost,
			url:           auditCoursePhaseRoute + "/team/student-names",
			action:        "Added student names to team allocations",
			actionKey:     "POST " + auditCoursePhaseTemplate + "/team/student-names",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "tutor import",
			method:        http.MethodPost,
			url:           auditCoursePhaseRoute + "/team/tutors",
			action:        "Imported tutors",
			actionKey:     "POST " + auditCoursePhaseTemplate + "/team/tutors",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "tutor added to a team",
			method:        http.MethodPost,
			url:           auditCoursePhaseRoute + "/team/" + auditTeamID + "/tutors",
			action:        "Added a tutor to a team",
			actionKey:     "POST " + auditCoursePhaseTemplate + "/team/:teamID/tutors",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "tutor removed from a team",
			method:        http.MethodDelete,
			url:           auditCoursePhaseRoute + "/team/" + auditTeamID + "/tutors/" + auditParticipationID,
			action:        "Removed a tutor from a team",
			actionKey:     "DELETE " + auditCoursePhaseTemplate + "/team/:teamID/tutors/:tutorID",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "skill creation",
			method:        http.MethodPost,
			url:           auditCoursePhaseRoute + "/skill",
			action:        "Created skills",
			actionKey:     "POST " + auditCoursePhaseTemplate + "/skill",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "survey submission",
			method:        http.MethodPost,
			url:           auditCoursePhaseRoute + "/survey/answers",
			action:        "Submitted survey answers",
			actionKey:     "POST " + auditCoursePhaseTemplate + "/survey/answers",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "survey timeframe update",
			method:        http.MethodPut,
			url:           auditCoursePhaseRoute + "/survey/timeframe",
			action:        "Updated the survey timeframe",
			actionKey:     "PUT " + auditCoursePhaseTemplate + "/survey/timeframe",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "phase data deletion",
			method:        http.MethodDelete,
			url:           auditCoursePhaseRoute,
			action:        "Deleted the team allocation phase data",
			actionKey:     "DELETE " + auditCoursePhaseTemplate,
			coursePhaseID: auditCoursePhaseID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireDeniedEvent(t, tt)
		})
	}
}

func matchingRouteCase(name, method, path, action string) auditRouteCase {
	route := path
	if path == "/matching/constraints/:constraintID" {
		route = "/matching/constraints/" + auditConstraintID
	}
	return auditRouteCase{
		name:          name,
		method:        method,
		url:           auditCoursePhaseRoute + route,
		action:        action,
		actionKey:     method + " " + auditCoursePhaseTemplate + path,
		coursePhaseID: auditCoursePhaseID,
	}
}

func TestAuditMiddlewareCoversMatchingRoutes(t *testing.T) {
	tests := []auditRouteCase{
		matchingRouteCase("team import", http.MethodPost, "/team/import", "Imported teams"),
		matchingRouteCase("config update", http.MethodPut, "/matching/config", "Updated the matching configuration"),
		matchingRouteCase("constraint creation", http.MethodPost, "/matching/constraints", "Created a matching constraint"),
		matchingRouteCase("constraint update", http.MethodPut, "/matching/constraints/:constraintID", "Updated a matching constraint"),
		matchingRouteCase("constraint deletion", http.MethodDelete, "/matching/constraints/:constraintID", "Deleted a matching constraint"),
		matchingRouteCase("run start", http.MethodPost, "/matching/run", "Started a matching run"),
		matchingRouteCase("run discard", http.MethodDelete, "/matching/run", "Discarded the matching run"),
		matchingRouteCase("proposal apply", http.MethodPost, "/matching/run/apply", "Applied the matching proposal"),
		matchingRouteCase("save", http.MethodPost, "/matching/save", "Saved the team allocation"),
		matchingRouteCase("publish", http.MethodPost, "/matching/publish", "Published the team allocation"),
		matchingRouteCase("waitlist close", http.MethodPost, "/matching/waitlist/close", "Closed the waitlist"),
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireDeniedEvent(t, tt)
		})
	}
}

func TestAuditMiddlewareUsesDerivedLabels(t *testing.T) {
	tests := []auditRouteCase{
		{
			name:          "team update",
			method:        http.MethodPut,
			url:           auditCoursePhaseRoute + "/team/" + auditTeamID,
			action:        "Updated team",
			actionKey:     "PUT " + auditCoursePhaseTemplate + "/team/:teamID",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "team deletion",
			method:        http.MethodDelete,
			url:           auditCoursePhaseRoute + "/team/" + auditTeamID,
			action:        "Deleted team",
			actionKey:     "DELETE " + auditCoursePhaseTemplate + "/team/:teamID",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "skill update",
			method:        http.MethodPut,
			url:           auditCoursePhaseRoute + "/skill/" + auditSkillID,
			action:        "Updated skill",
			actionKey:     "PUT " + auditCoursePhaseTemplate + "/skill/:skillID",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "skill deletion",
			method:        http.MethodDelete,
			url:           auditCoursePhaseRoute + "/skill/" + auditSkillID,
			action:        "Deleted skill",
			actionKey:     "DELETE " + auditCoursePhaseTemplate + "/skill/:skillID",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "allocation update",
			method:        http.MethodPut,
			url:           auditCoursePhaseRoute + "/allocation/" + auditParticipationID,
			action:        "Updated allocation",
			actionKey:     "PUT " + auditCoursePhaseTemplate + "/allocation/:courseParticipationID",
			coursePhaseID: auditCoursePhaseID,
		},
		{
			name:          "allocation deletion",
			method:        http.MethodDelete,
			url:           auditCoursePhaseRoute + "/allocation/" + auditParticipationID,
			action:        "Deleted allocation",
			actionKey:     "DELETE " + auditCoursePhaseTemplate + "/allocation/:courseParticipationID",
			coursePhaseID: auditCoursePhaseID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireDeniedEvent(t, tt)
		})
	}
}

func TestAuditMiddlewareIgnoresReads(t *testing.T) {
	sink := &recordingSink{}
	router, _, _ := newServiceRouter(t, sink)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, auditCoursePhaseRoute+"/team", nil))
	require.Equal(t, http.StatusUnauthorized, resp.Code)

	time.Sleep(300 * time.Millisecond)
	require.Empty(t, sink.snapshot())
}

// Draft changes come with every drag, so the log keeps only save and publish
func TestAuditMiddlewareSkipsDraftChanges(t *testing.T) {
	sink := &recordingSink{}
	router, _, _ := newServiceRouter(t, sink)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, auditCoursePhaseRoute+"/matching/ops", bytes.NewBufferString(`{"ops":[]}`)))
	require.Equal(t, http.StatusUnauthorized, resp.Code)

	time.Sleep(300 * time.Millisecond)
	require.Empty(t, sink.snapshot())
}

func postCopyRequest(t *testing.T, router *gin.Engine, source, target uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()

	body, err := json.Marshal(promptTypes.PhaseCopyRequest{SourceCoursePhaseID: source, TargetCoursePhaseID: target})
	require.NoError(t, err)

	resp := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, auditCopyRoute, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(resp, request)
	return resp
}

// auditCopyRouter reaches the copy handler itself, which the denied paths never
// do: copy.RegisterRoutes wires the real SDK auth middleware, so a request
// without a bearer token stops before the handler. The group layout and the
// audit label mirror what copy.RegisterRoutes builds.
func auditCopyRouter(sink audit.Sink, copyService *copy.CopyService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	api := router.Group("/team-allocation/api")
	api.Use(audit.Middleware(sink))
	api.Use(auditActorMiddleware())
	promptTypes.RegisterCopyEndpoint(
		api.Group("", audit.Describe("Copied course phase")),
		passThroughAuthMiddleware(),
		copyService,
	)

	return router
}

// unreachableQuestions stands in for the matching service when core does not answer. The copy must
// go on without the question ids.
type unreachableQuestions struct{}

func (unreachableQuestions) CopiedAnswerKeys(string, uuid.UUID, uuid.UUID) (map[string]string, error) {
	return nil, errors.New("core is unreachable")
}

// Core detects copy support by posting a copy of a phase onto itself, forwarding the
// caller's token, so that probe must leave no trace in the audit log.
func TestHandlePhaseCopyProbeRecordsNothing(t *testing.T) {
	sink := &recordingSink{}
	router := auditCopyRouter(sink, copy.NewCopyService(*db.New(nil), nil, nil))

	phaseID := uuid.MustParse(auditCoursePhaseID)
	require.Equal(t, http.StatusOK, postCopyRequest(t, router, phaseID, phaseID).Code)

	time.Sleep(300 * time.Millisecond)
	require.Empty(t, sink.snapshot())
}

func TestHandlePhaseCopyRecordsScopedEvent(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "database_dumps/skills.sql")
	require.NoError(t, err)
	defer cleanup()

	sink := &recordingSink{}
	router := auditCopyRouter(sink, copy.NewCopyService(*testDB.Queries, testDB.Conn, unreachableQuestions{}))

	source := uuid.MustParse(auditSourceCoursePhaseID)
	target := uuid.MustParse(auditCoursePhaseID)
	require.Equal(t, http.StatusOK, postCopyRequest(t, router, source, target).Code)

	events := sink.waitForEvents(1)
	require.Len(t, events, 1)
	require.Equal(t, "Copied course phase", events[0].Action)
	require.Equal(t, audit.OutcomeSuccess, events[0].Outcome)
	require.Equal(t, "coursePhase", events[0].EntityType)
	require.Equal(t, auditCoursePhaseID, events[0].EntityID)
	require.Equal(t, auditCoursePhaseID, events[0].CoursePhaseID)
	require.Equal(t, auditSourceCoursePhaseID, events[0].Metadata["sourceCoursePhaseID"])
	require.Equal(t, auditActorID, events[0].ActorID)
}

// Bootstrap creates the course phase group before registerRoutes runs, so the body cap has to be
// registered on both groups to reach every route.
func TestBodyCapCoversBothGroups(t *testing.T) {
	router, api, coursePhaseApi := newServiceRouter(t, &recordingSink{})
	readBody := func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
		}
	}
	api.POST("/body-cap-probe", readBody)
	coursePhaseApi.POST("/body-cap-probe", readBody)

	for _, path := range []string{"/team-allocation/api/body-cap-probe", "/team-allocation/api/course_phase/" + auditCoursePhaseID + "/body-cap-probe"} {
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(make([]byte, bodyLimit.DefaultMaxBytes+1))))
		require.Equal(t, http.StatusRequestEntityTooLarge, resp.Code, path)
	}
}
