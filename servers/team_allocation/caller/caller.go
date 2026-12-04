// Package caller tells route handlers who is calling, from the token user the auth middleware set.
package caller

import (
	"strings"

	"github.com/gin-gonic/gin"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

// IsStudentOnly reports whether the caller only has the student role in this phase. Student views
// show the published state, everyone else sees the saved one.
func IsStudentOnly(c *gin.Context) bool {
	user, ok := keycloakTokenVerifier.GetTokenUser(c)
	if !ok {
		// Without a known caller, show only what students may see
		return true
	}
	return !user.Roles[promptSDK.PromptAdmin] && !user.IsLecturer && !user.IsEditor
}

// Actor names the caller for presence and event attribution.
func Actor(c *gin.Context) matchingDTO.Actor {
	user, _ := keycloakTokenVerifier.GetTokenUser(c)
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" {
		name = user.Email
	}
	return matchingDTO.Actor{UserID: user.ID, Name: name}
}

// Name is the display name of the caller, as the draft records it for changes by hand.
func Name(c *gin.Context) string {
	return Actor(c).Name
}
