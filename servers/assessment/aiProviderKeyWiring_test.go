package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	aiProviderKeyRoute        = auditCoursePhaseRoute + "/ai/provider-key"
	aiProviderKeyTemplate     = auditCoursePhaseTemplate + "/ai/provider-key"
	testProviderKeyEncryption = "1:ZTJlLWFzc2Vzc21lbnQta2V5LW5vdC1hLXNlY3JldCE="
)

func TestAIProviderKeyRoutesExistOnlyWithAI(t *testing.T) {
	t.Setenv("AI_ENABLED", "false")
	t.Setenv("ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS", "")
	router, _, _ := newServiceRouter(t, &recordingSink{})

	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, aiProviderKeyRoute, nil))
	require.Equal(t, http.StatusNotFound, resp.Code)

	t.Setenv("AI_ENABLED", "true")
	t.Setenv("ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS", testProviderKeyEncryption)
	router, _, _ = newServiceRouter(t, &recordingSink{})

	resp = httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, aiProviderKeyRoute, nil))
	require.Equal(t, http.StatusUnauthorized, resp.Code)
}

// With AI on, the server refuses to start without the encryption key instead of failing every
// key request later.
func TestRegisterRoutesFailsWithAIButWithoutEncryptionKey(t *testing.T) {
	t.Setenv("AI_ENABLED", "true")
	t.Setenv("ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS", "")
	gin.SetMode(gin.TestMode)
	api := gin.New().Group("/assessment/api")

	require.Error(t, registerRoutes(api, api.Group("/course_phase/:coursePhaseID"), nil))
}

func TestAuditMiddlewareDescribesTheAIProviderKeyRoutes(t *testing.T) {
	t.Setenv("AI_ENABLED", "true")
	t.Setenv("ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS", testProviderKeyEncryption)

	for _, tc := range []auditRouteCase{
		{
			name:      "key set",
			method:    http.MethodPut,
			path:      aiProviderKeyRoute,
			action:    "Set the Logos key for AI features",
			actionKey: "PUT " + aiProviderKeyTemplate,
		},
		{
			name:      "key removed",
			method:    http.MethodDelete,
			path:      aiProviderKeyRoute,
			action:    "Removed the Logos key for AI features",
			actionKey: "DELETE " + aiProviderKeyTemplate,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireDeniedEvent(t, tc)
		})
	}
}

// The suggestion routes need the whole AI client configuration; without it the phase can still
// store its key but offers no AI feature.
func TestActionItemSuggestionRoutesNeedTheAIClient(t *testing.T) {
	t.Setenv("AI_ENABLED", "true")
	t.Setenv("ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS", testProviderKeyEncryption)
	t.Setenv("SERVER_AI_HOST", "http://server-ai:8080")
	t.Setenv("AI_SERVICE_KEY", "assessment-service-key")
	route := auditCoursePhaseRoute + "/ai/action-item-suggestions" + auditParticipationSegment

	for name, status := range map[string]int{"": http.StatusNotFound, "test-model": http.StatusUnauthorized} {
		t.Setenv("ASSESSMENT_AI_MODEL", name)
		router, _, _ := newServiceRouter(t, &recordingSink{})

		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, route, nil))
		require.Equal(t, status, resp.Code, "model %q", name)
	}
}

// The AI server records every call and event itself, so these routes stay out of core's audit log.
func TestAuditMiddlewareSkipsTheAIFeatureRoutes(t *testing.T) {
	t.Setenv("AI_ENABLED", "true")
	t.Setenv("ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS", testProviderKeyEncryption)
	t.Setenv("SERVER_AI_HOST", "http://server-ai:8080")
	t.Setenv("AI_SERVICE_KEY", "assessment-service-key")
	t.Setenv("ASSESSMENT_AI_MODEL", "test-model")
	sink := &recordingSink{}
	router, _, _ := newServiceRouter(t, sink)

	for _, path := range []string{
		auditCoursePhaseRoute + "/ai/action-item-suggestions" + auditParticipationSegment,
		auditCoursePhaseRoute + "/ai/calls/" + auditAssessmentID + "/events",
	} {
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, path, nil))
		require.Equal(t, http.StatusUnauthorized, resp.Code, path)
	}

	time.Sleep(300 * time.Millisecond)
	require.Empty(t, sink.snapshot())
}
