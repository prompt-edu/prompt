package main

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/prompt-edu/prompt/servers/self_team_allocation/bodyLimit"
	"github.com/prompt-edu/prompt/servers/self_team_allocation/copy"
	"github.com/stretchr/testify/require"
)

const (
	auditActorID             = "44444444-4444-4444-4444-444444444444"
	auditCoursePhaseID       = "10000000-0000-0000-0000-000000000001"
	auditSourceCoursePhaseID = "10000000-0000-0000-0000-000000000002"
	auditTeamID              = "10000000-0000-0000-0000-000000000003"
	auditTutorID             = "10000000-0000-0000-0000-000000000004"
	auditCoursePhaseRoute    = "/self-team-allocation/api/course_phase/" + auditCoursePhaseID
	auditCoursePhaseTemplate = "/self-team-allocation/api/course_phase/:coursePhaseID"
	auditCopyRoute           = "/self-team-allocation/api/copy"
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

// requireNoEvents fails as soon as an event arrives within the window. The
// middleware delivers from a background goroutine, so an event that must not
// exist has to be ruled out over time rather than at a single instant.
func requireNoEvents(t *testing.T, sink *recordingSink) {
	t.Helper()
	require.Never(t, func() bool { return len(sink.snapshot()) > 0 }, time.Second, 25*time.Millisecond)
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
	api := router.Group("/self-team-allocation/api")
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

// auditCopyRouter reaches the copy handler itself, which the denied paths never
// do: copy.RegisterRoutes wires the real SDK auth middleware, so a request
// without a bearer token stops before the handler.
func auditCopyRouter(sink audit.Sink) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	api := router.Group("self-team-allocation/api")
	api.Use(audit.Middleware(sink))
	api.Use(auditActorMiddleware())
	promptTypes.RegisterCopyEndpoint(api, passThroughAuthMiddleware(), &copy.SelfTeamCopyHandler{})

	return router
}

func requireDeniedEvent(t *testing.T, method, url, action, actionKey string) {
	t.Helper()

	sink := &recordingSink{}
	router, _, _ := newServiceRouter(t, sink)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(method, url, nil))
	require.Equal(t, http.StatusUnauthorized, resp.Code)

	events := sink.waitForEvents(1)
	require.Len(t, events, 1)
	require.Equal(t, action, events[0].Action)
	require.Equal(t, actionKey, events[0].ActionKey)
	require.Equal(t, audit.OutcomeDenied, events[0].Outcome)
	require.Equal(t, http.StatusUnauthorized, events[0].HTTPStatus)
	require.Equal(t, auditCoursePhaseID, events[0].CoursePhaseID)
	require.Equal(t, auditActorID, events[0].ActorID)
	require.Equal(t, "Ada Lovelace", events[0].ActorName)
}

func TestAuditMiddlewareUsesDescribedLabels(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		url       string
		action    string
		actionKey string
	}{
		{
			name:      "join a team",
			method:    http.MethodPut,
			url:       auditCoursePhaseRoute + "/team/" + auditTeamID + "/assignment",
			action:    "Joined a team",
			actionKey: "PUT " + auditCoursePhaseTemplate + "/team/:teamID/assignment",
		},
		{
			name:      "leave a team",
			method:    http.MethodDelete,
			url:       auditCoursePhaseRoute + "/team/" + auditTeamID + "/assignment",
			action:    "Left a team",
			actionKey: "DELETE " + auditCoursePhaseTemplate + "/team/:teamID/assignment",
		},
		{
			name:      "tutor import",
			method:    http.MethodPost,
			url:       auditCoursePhaseRoute + "/team/tutors",
			action:    "Imported tutors",
			actionKey: "POST " + auditCoursePhaseTemplate + "/team/tutors",
		},
		{
			name:      "manual tutor creation",
			method:    http.MethodPost,
			url:       auditCoursePhaseRoute + "/team/" + auditTeamID + "/tutor",
			action:    "Added a tutor to a team",
			actionKey: "POST " + auditCoursePhaseTemplate + "/team/:teamID/tutor",
		},
		{
			name:      "timeframe update",
			method:    http.MethodPut,
			url:       auditCoursePhaseRoute + "/timeframe",
			action:    "Updated the self team allocation timeframe",
			actionKey: "PUT " + auditCoursePhaseTemplate + "/timeframe",
		},
		{
			name:      "phase data deletion",
			method:    http.MethodDelete,
			url:       auditCoursePhaseRoute,
			action:    "Deleted the self team allocation phase data",
			actionKey: "DELETE " + auditCoursePhaseTemplate,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireDeniedEvent(t, tt.method, tt.url, tt.action, tt.actionKey)
		})
	}
}

func TestAuditMiddlewareUsesDerivedLabels(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		url       string
		action    string
		actionKey string
	}{
		{
			name:      "team creation",
			method:    http.MethodPost,
			url:       auditCoursePhaseRoute + "/team",
			action:    "Created team",
			actionKey: "POST " + auditCoursePhaseTemplate + "/team",
		},
		{
			name:      "team deletion",
			method:    http.MethodDelete,
			url:       auditCoursePhaseRoute + "/team/" + auditTeamID,
			action:    "Deleted team",
			actionKey: "DELETE " + auditCoursePhaseTemplate + "/team/:teamID",
		},
		{
			name:      "tutor deletion",
			method:    http.MethodDelete,
			url:       auditCoursePhaseRoute + "/team/tutor/" + auditTutorID,
			action:    "Deleted tutor",
			actionKey: "DELETE " + auditCoursePhaseTemplate + "/team/tutor/:tutorID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireDeniedEvent(t, tt.method, tt.url, tt.action, tt.actionKey)
		})
	}
}

func TestAuditMiddlewareIgnoresReads(t *testing.T) {
	sink := &recordingSink{}
	router, _, _ := newServiceRouter(t, sink)

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, auditCoursePhaseRoute+"/team", nil))
	require.Equal(t, http.StatusUnauthorized, resp.Code)

	requireNoEvents(t, sink)
}

// The module carries nothing over, so a copy must not appear in the audit log
// claiming that it did.
func TestHandlePhaseCopyRecordsNothing(t *testing.T) {
	sink := &recordingSink{}
	router := auditCopyRouter(sink)

	body, err := json.Marshal(promptTypes.PhaseCopyRequest{
		SourceCoursePhaseID: uuid.MustParse(auditSourceCoursePhaseID),
		TargetCoursePhaseID: uuid.MustParse(auditCoursePhaseID),
	})
	require.NoError(t, err)

	resp := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, auditCopyRoute, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(resp, request)
	require.Equal(t, http.StatusOK, resp.Code)

	requireNoEvents(t, sink)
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

	for _, path := range []string{"/self-team-allocation/api/body-cap-probe", "/self-team-allocation/api/course_phase/" + auditCoursePhaseID + "/body-cap-probe"} {
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(make([]byte, bodyLimit.DefaultMaxBytes+1))))
		require.Equal(t, http.StatusRequestEntityTooLarge, resp.Code, path)
	}
}
