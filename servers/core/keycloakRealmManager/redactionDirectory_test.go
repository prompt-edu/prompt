package keycloakRealmManager

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prompt-edu/prompt-sdk/serviceAuth"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/keycloakRealmManager/keycloakRealmDTO"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedactionDirectoryNeedsTheServiceKeyOnTopOfTheCallersRole(t *testing.T) {
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(context.Background(), "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) }, "../database_dumps/course_test.sql")
	require.NoError(t, err)
	t.Cleanup(cleanup)
	const (
		coursePhaseID = "3d1f3b00-87f3-433b-a713-178c4050411b"
		lecturerLogin = "ge12abc"
		editorLogin   = "ge34def"
		serviceKey    = "directory-key"
	)
	realm := newFakeRealm()
	realm.addGroup("Prompt/ios24245-iPraktikum/Lecturer", lecturerLogin)
	editorGroupID := realm.addGroup("Prompt/ios24245-iPraktikum/Editor", editorLogin)

	callerHasRole := true
	var checkedRoles []string
	checkPermission := func(_ *gin.Context, _ uuid.UUID, allowedRoles ...string) (bool, error) {
		checkedRoles = allowedRoles
		return callerHasRole, nil
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	noAuth := func() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }
	RegisterRedactionDirectoryRoute(router.Group("/api"), realm.startWithQueries(t, *testDB.Queries), noAuth, checkPermission, serviceAuth.ParseKeys("assessment:"+serviceKey))

	get := func(phaseID, service, key string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/api/course_phases/"+phaseID+"/redaction-directory", nil)
		if key != "" {
			request.Header.Set(serviceHeader, service)
			request.Header.Set(serviceTokenHeader, key)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		return w
	}

	for name, credentials := range map[string][2]string{
		"no service key":    {"", ""},
		"wrong service key": {"assessment", "guessed"},
		"unknown service":   {"interview", serviceKey},
	} {
		w := get(coursePhaseID, credentials[0], credentials[1])
		assert.Equal(t, http.StatusUnauthorized, w.Code, name)
		assert.NotContains(t, w.Body.String(), lecturerLogin, name)
	}
	assert.Empty(t, realm.recordedCalls(), "a call without the service key never reaches Keycloak")

	callerHasRole = false
	w := get(coursePhaseID, "assessment", serviceKey)
	assert.Equal(t, http.StatusForbidden, w.Code, "the service key alone is not enough")
	assert.NotContains(t, w.Body.String(), lecturerLogin)
	assert.ElementsMatch(t, []string{permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor}, checkedRoles)

	callerHasRole = true
	w = get(coursePhaseID, "assessment", serviceKey)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var staff keycloakRealmDTO.CourseStaff
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &staff))
	require.Len(t, staff.Lecturers, 1)
	require.Len(t, staff.Editors, 1)
	assert.Equal(t, lecturerLogin, staff.Lecturers[0].UniversityLogin)
	assert.Equal(t, editorLogin, staff.Editors[0].UniversityLogin)

	assert.Equal(t, http.StatusNotFound, get(uuid.NewString(), "assessment", serviceKey).Code)

	realm.deleteGroup(editorGroupID)
	w = get(coursePhaseID, "assessment", serviceKey)
	assert.Equal(t, http.StatusInternalServerError, w.Code, "a missing staff group is not a course without editors")
	assert.NotContains(t, w.Body.String(), lecturerLogin)

	realm.addGroup("Prompt/ios24245-iPraktikum/Editor")
	w = get(coursePhaseID, "assessment", serviceKey)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	staff = keycloakRealmDTO.CourseStaff{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &staff))
	assert.Len(t, staff.Lecturers, 1)
	assert.Empty(t, staff.Editors, "an existing group without members is a valid empty list")
}
