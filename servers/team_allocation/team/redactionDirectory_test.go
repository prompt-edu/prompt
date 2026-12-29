package teams

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt-sdk/serviceAuth"
	"github.com/prompt-edu/prompt/servers/team_allocation/team/teamDTO"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	directoryPhaseID    = "4179d58a-d00d-4fa7-94a5-397bc69fab02"
	directoryServiceKey = "directory-key"
)

func (suite *TeamRouterTestSuite) getRedactionDirectory(tokenUser keycloakTokenVerifier.TokenUser, service, key string) *httptest.ResponseRecorder {
	router := gin.New()
	RegisterRedactionDirectoryRoute(router.Group("/api/course_phase/:coursePhaseID"), suite.teamService, roleAuthMiddleware(tokenUser), serviceAuth.ParseKeys("assessment:"+directoryServiceKey))
	req := httptest.NewRequest(http.MethodGet, "/api/course_phase/"+directoryPhaseID+"/team/redaction-directory", nil)
	if key != "" {
		req.Header.Set(ai.ServiceHeader, service)
		req.Header.Set(ai.ServiceTokenHeader, key)
	}
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	return resp
}

func (suite *TeamRouterTestSuite) TestRedactionDirectoryNeedsTheServiceKeyOnTopOfTheCallersRole() {
	for name, tokenUser := range map[string]keycloakTokenVerifier.TokenUser{
		"tutor":    {IsEditor: true, UniversityLogin: scopedTutorLogin},
		"lecturer": {IsLecturer: true},
	} {
		for credentials, sent := range map[string][2]string{
			"no service key":    {"", ""},
			"wrong service key": {"assessment", "guessed"},
			"unknown service":   {"interview", directoryServiceKey},
		} {
			resp := suite.getRedactionDirectory(tokenUser, sent[0], sent[1])
			assert.Equal(suite.T(), http.StatusUnauthorized, resp.Code, name+", "+credentials)
			assert.NotContains(suite.T(), resp.Body.String(), projectLeadLogin, name+", "+credentials)
		}
	}

	resp := suite.getRedactionDirectory(keycloakTokenVerifier.TokenUser{IsStudentOfCourse: true}, "assessment", directoryServiceKey)
	assert.Equal(suite.T(), http.StatusForbidden, resp.Code, "the service key alone is not enough")
	assert.NotContains(suite.T(), resp.Body.String(), projectLeadLogin)
}

func (suite *TeamRouterTestSuite) TestRedactionDirectoryIsNotScopedToTheTutorsTeams() {
	resp := suite.getRedactionDirectory(keycloakTokenVerifier.TokenUser{IsEditor: true, UniversityLogin: scopedTutorLogin}, "assessment", directoryServiceKey)
	require.Equal(suite.T(), http.StatusOK, resp.Code, resp.Body.String())

	var directory teamDTO.RedactionDirectory
	require.NoError(suite.T(), json.Unmarshal(resp.Body.Bytes(), &directory))
	var teamIDs, tutorLogins []string
	for _, team := range directory.Teams {
		teamIDs = append(teamIDs, team.ID.String())
	}
	for _, tutor := range directory.Tutors {
		tutorLogins = append(tutorLogins, tutor.UniversityLogin)
	}
	assert.Subset(suite.T(), teamIDs, []string{teamAlphaID, teamGammaID}, "the tutor only leads team alpha")
	assert.Subset(suite.T(), tutorLogins, []string{scopedTutorLogin, projectLeadLogin})
}
