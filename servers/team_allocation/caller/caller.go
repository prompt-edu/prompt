// Package caller tells route handlers who is calling, from the token user the auth middleware set.
package caller

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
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

// OwnParticipation is the caller's course participation, which the auth middleware sets for students.
func OwnParticipation(c *gin.Context) uuid.UUID {
	user, _ := keycloakTokenVerifier.GetTokenUser(c)
	return user.CourseParticipationID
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

// TokenExpiry reads the exp claim of the caller's bearer token. The token user carries no expiry,
// and the auth middleware has already verified the signature, so decoding the payload is enough.
func TokenExpiry(c *gin.Context) (time.Time, bool) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok {
		return time.Time{}, false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp float64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp <= 0 {
		return time.Time{}, false
	}
	return time.Unix(int64(claims.Exp), 0), true
}
