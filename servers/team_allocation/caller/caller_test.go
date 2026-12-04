package caller

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/stretchr/testify/assert"
)

func contextWith(user *keycloakTokenVerifier.TokenUser) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if user != nil {
		keycloakTokenVerifier.SetTokenUser(c, *user)
	}
	return c
}

func TestIsStudentOnly(t *testing.T) {
	tests := map[string]struct {
		user *keycloakTokenVerifier.TokenUser
		want bool
	}{
		"no token user": {nil, true},
		"student":       {&keycloakTokenVerifier.TokenUser{IsStudentOfCourse: true}, true},
		"lecturer":      {&keycloakTokenVerifier.TokenUser{IsLecturer: true}, false},
		"editor":        {&keycloakTokenVerifier.TokenUser{IsEditor: true}, false},
		"admin":         {&keycloakTokenVerifier.TokenUser{Roles: map[string]bool{promptSDK.PromptAdmin: true}}, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, test.want, IsStudentOnly(contextWith(test.user)))
		})
	}
}

func TestName(t *testing.T) {
	assert.Equal(t, "Ada Lovelace", Name(contextWith(&keycloakTokenVerifier.TokenUser{FirstName: "Ada", LastName: "Lovelace", Email: "ada@tum.de"})))
	assert.Equal(t, "ada@tum.de", Name(contextWith(&keycloakTokenVerifier.TokenUser{Email: "ada@tum.de"})))
}
