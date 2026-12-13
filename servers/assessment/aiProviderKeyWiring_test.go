package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
