package caller

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func TestTokenExpiry(t *testing.T) {
	jwt := func(payload string) string {
		return "Bearer header." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".signature"
	}
	tests := map[string]struct {
		header string
		want   time.Time
		ok     bool
	}{
		"valid token":     {jwt(`{"sub":"ada","exp":1767225600}`), time.Unix(1767225600, 0), true},
		"missing header":  {"", time.Time{}, false},
		"not bearer":      {"Basic YWRhOnB3", time.Time{}, false},
		"malformed token": {"Bearer not-a-jwt", time.Time{}, false},
		"bad payload":     {"Bearer header.%%%.signature", time.Time{}, false},
		"no exp":          {jwt(`{"sub":"ada"}`), time.Time{}, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			c := contextWith(nil)
			c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			if test.header != "" {
				c.Request.Header.Set("Authorization", test.header)
			}
			got, ok := TokenExpiry(c)
			assert.Equal(t, test.ok, ok)
			assert.True(t, test.want.Equal(got))
		})
	}
}

func TestName(t *testing.T) {
	assert.Equal(t, "Ada Lovelace", Name(contextWith(&keycloakTokenVerifier.TokenUser{FirstName: "Ada", LastName: "Lovelace", Email: "ada@tum.de"})))
	assert.Equal(t, "ada@tum.de", Name(contextWith(&keycloakTokenVerifier.TokenUser{Email: "ada@tum.de"})))
}
