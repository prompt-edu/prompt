package aiProviderKey

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt/servers/assessment/aiProviderKey/aiProviderKeyDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/testutils"
	"github.com/stretchr/testify/suite"
)

type AIProviderKeyRouterTestSuite struct {
	suite.Suite
	ctx      context.Context
	cleanups []func()
	conn     *pgxpool.Pool
	box      *Box
	identity *testutils.Identity
	router   *gin.Engine
}

func (s *AIProviderKeyRouterTestSuite) SetupSuite() {
	s.ctx = context.Background()
	gin.SetMode(gin.TestMode)

	testDB, stopDB, err := sdkTestUtils.SetupTestDBWithMigrations(s.ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) })
	s.Require().NoError(err)
	s.cleanups = append(s.cleanups, stopDB)
	s.conn = testDB.Conn

	identity, stopIdentity, err := testutils.StartIdentity()
	s.Require().NoError(err)
	s.cleanups = append(s.cleanups, stopIdentity)
	s.identity = identity

	s.T().Setenv(encryptionKeysEnv, "1:"+testEncryptionKey)
	s.box, err = NewBox()
	s.Require().NoError(err)

	s.router = gin.New()
	RegisterRoutes(s.router.Group("/assessment/api/course_phase/:coursePhaseID"), NewAIProviderKeyService(*testDB.Queries, s.box), promptSDK.AuthenticationMiddleware)
}

func (s *AIProviderKeyRouterTestSuite) TearDownSuite() {
	for i := len(s.cleanups) - 1; i >= 0; i-- {
		s.cleanups[i]()
	}
}

func TestAIProviderKeyRouterTestSuite(t *testing.T) {
	suite.Run(t, new(AIProviderKeyRouterTestSuite))
}

func keyPath(coursePhaseID uuid.UUID) string {
	return "/assessment/api/course_phase/" + coursePhaseID.String() + "/ai/provider-key"
}

func setKeyBody(key string) string {
	body, _ := json.Marshal(aiProviderKeyDTO.SetProviderKeyRequest{Key: key})
	return string(body)
}

func (s *AIProviderKeyRouterTestSuite) send(method string, coursePhaseID uuid.UUID, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, keyPath(coursePhaseID), strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", token)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func (s *AIProviderKeyRouterTestSuite) lecturer(coursePhaseID uuid.UUID) string {
	return s.identity.Token(uuid.NewString(), testutils.LecturerRole(coursePhaseID.String()))
}

func (s *AIProviderKeyRouterTestSuite) status(coursePhaseID uuid.UUID) aiProviderKeyDTO.ProviderKeyStatus {
	response := s.send(http.MethodGet, coursePhaseID, s.lecturer(coursePhaseID), "")
	s.Require().Equal(http.StatusOK, response.Code, response.Body.String())
	var status aiProviderKeyDTO.ProviderKeyStatus
	s.Require().NoError(json.Unmarshal(response.Body.Bytes(), &status))
	return status
}

func (s *AIProviderKeyRouterTestSuite) storedKey(coursePhaseID uuid.UUID) []byte {
	var sealed []byte
	s.Require().NoError(s.conn.QueryRow(s.ctx, `SELECT encrypted_key FROM ai_provider_key WHERE course_phase_id = $1`, coursePhaseID).Scan(&sealed))
	return sealed
}

func (s *AIProviderKeyRouterTestSuite) keyRows(coursePhaseID uuid.UUID) int {
	var rows int
	s.Require().NoError(s.conn.QueryRow(s.ctx, `SELECT count(*) FROM ai_provider_key WHERE course_phase_id = $1`, coursePhaseID).Scan(&rows))
	return rows
}

func (s *AIProviderKeyRouterTestSuite) TestAuthorizationMatrix() {
	coursePhaseID := uuid.New()
	phase := coursePhaseID.String()

	allowed := map[string]string{
		"PromptAdmin":    s.identity.Token(uuid.NewString(), promptSDK.PromptAdmin),
		"CourseLecturer": s.lecturer(coursePhaseID),
	}
	for name, token := range allowed {
		s.Equal(http.StatusOK, s.send(http.MethodPut, coursePhaseID, token, setKeyBody(testProviderKey)).Code, "set: %s", name)
		s.Equal(http.StatusOK, s.send(http.MethodGet, coursePhaseID, token, "").Code, "get: %s", name)
		s.Equal(http.StatusNoContent, s.send(http.MethodDelete, coursePhaseID, token, "").Code, "delete: %s", name)
	}

	s.Require().Equal(http.StatusOK, s.send(http.MethodPut, coursePhaseID, s.lecturer(coursePhaseID), setKeyBody(testProviderKey)).Code)
	forbidden := map[string]string{
		"no token":                           "",
		"CourseEditor":                       s.identity.Token(uuid.NewString(), testutils.EditorRole(phase)),
		"PromptLecturer without course role": s.identity.Token(uuid.NewString(), promptSDK.PromptLecturer),
		"student":                            s.identity.Token(uuid.NewString(), phase+"-Student"),
		"lecturer of another phase":          s.lecturer(uuid.New()),
	}
	for name, token := range forbidden {
		expected := http.StatusForbidden
		if token == "" {
			expected = http.StatusUnauthorized
		}
		s.Equal(expected, s.send(http.MethodGet, coursePhaseID, token, "").Code, "get: %s", name)
		s.Equal(expected, s.send(http.MethodPut, coursePhaseID, token, setKeyBody("another-logos-key")).Code, "set: %s", name)
		s.Equal(expected, s.send(http.MethodDelete, coursePhaseID, token, "").Code, "delete: %s", name)
	}
	s.Equal("abcd", s.status(coursePhaseID).KeySuffix, "no refused request may change the key")
}

func (s *AIProviderKeyRouterTestSuite) TestSetKeyStoresItSealedAndNeverReturnsIt() {
	coursePhaseID := uuid.New()

	response := s.send(http.MethodPut, coursePhaseID, s.lecturer(coursePhaseID), setKeyBody("  "+testProviderKey+"  "))
	s.Require().Equal(http.StatusOK, response.Code, response.Body.String())
	s.NotContains(response.Body.String(), testProviderKey)

	status := s.status(coursePhaseID)
	s.True(status.Configured)
	s.Equal("abcd", status.KeySuffix)
	s.Equal(testutils.TokenFirstName+" "+testutils.TokenLastName, status.SetBy)
	s.Require().NotNil(status.SetAt)
	s.False(status.SetAt.IsZero())

	getResponse := s.send(http.MethodGet, coursePhaseID, s.lecturer(coursePhaseID), "")
	s.NotContains(getResponse.Body.String(), testProviderKey)

	sealed := s.storedKey(coursePhaseID)
	s.NotContains(string(sealed), testProviderKey)
	opened, err := s.box.Open(coursePhaseID, sealed)
	s.Require().NoError(err)
	s.Equal(testProviderKey, opened, "the key is stored trimmed")
	_, err = s.box.Open(uuid.New(), sealed)
	s.Error(err, "the sealed key is bound to its course phase")
}

func (s *AIProviderKeyRouterTestSuite) TestSetKeyReplacesThePreviousKey() {
	coursePhaseID := uuid.New()

	s.Require().Equal(http.StatusOK, s.send(http.MethodPut, coursePhaseID, s.lecturer(coursePhaseID), setKeyBody(testProviderKey)).Code)
	s.Require().Equal(http.StatusOK, s.send(http.MethodPut, coursePhaseID, s.lecturer(coursePhaseID), setKeyBody("rotated-logos-key-wxyz")).Code)

	s.Equal(1, s.keyRows(coursePhaseID))
	s.Equal("wxyz", s.status(coursePhaseID).KeySuffix)
	opened, err := s.box.Open(coursePhaseID, s.storedKey(coursePhaseID))
	s.Require().NoError(err)
	s.Equal("rotated-logos-key-wxyz", opened)
}

func (s *AIProviderKeyRouterTestSuite) TestSetKeyRefusesKeysTheAIServerWouldRefuse() {
	coursePhaseID := uuid.New()

	for name, body := range map[string]string{
		"too short":     setKeyBody("short"),
		"inner space":   setKeyBody("logos key with spaces"),
		"too long":      setKeyBody(strings.Repeat("k", 513)),
		"empty":         setKeyBody(""),
		"missing field": `{}`,
		"not JSON":      `logos-test-key-abcd`,
	} {
		response := s.send(http.MethodPut, coursePhaseID, s.lecturer(coursePhaseID), body)
		s.Equal(http.StatusBadRequest, response.Code, name)
	}
	s.Zero(s.keyRows(coursePhaseID))
}

func (s *AIProviderKeyRouterTestSuite) TestDeleteKey() {
	coursePhaseID := uuid.New()
	otherPhaseID := uuid.New()
	s.Require().Equal(http.StatusOK, s.send(http.MethodPut, coursePhaseID, s.lecturer(coursePhaseID), setKeyBody(testProviderKey)).Code)
	s.Require().Equal(http.StatusOK, s.send(http.MethodPut, otherPhaseID, s.lecturer(otherPhaseID), setKeyBody(testProviderKey)).Code)

	s.Equal(http.StatusNoContent, s.send(http.MethodDelete, coursePhaseID, s.lecturer(coursePhaseID), "").Code)
	s.Equal(aiProviderKeyDTO.ProviderKeyStatus{Configured: false}, s.status(coursePhaseID))
	s.Equal(http.StatusNoContent, s.send(http.MethodDelete, coursePhaseID, s.lecturer(coursePhaseID), "").Code, "deleting a missing key succeeds")
	s.True(s.status(otherPhaseID).Configured, "other phases keep their key")
}
