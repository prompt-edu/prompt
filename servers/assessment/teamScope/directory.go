package teamScope

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
)

// directoryServiceName is the name the assessment server's key is listed under in
// REDACTION_DIRECTORY_KEYS.
const directoryServiceName = "assessment"

// Tutor is one team a tutor leads, with the login the team phase stores for them.
type Tutor struct {
	ID              uuid.UUID `json:"id"`
	UniversityLogin string    `json:"universityLogin"`
}

// TeamDirectory is everyone the phase providing the teams knows: every team with its members and
// tutors, and every tutor's login. Found is false when the course phase has no teams input.
type TeamDirectory struct {
	Found       bool               `json:"-"`
	TeamPhaseID uuid.UUID          `json:"-"`
	Teams       []promptTypes.Team `json:"teams"`
	Tutors      []Tutor            `json:"tutors"`
}

// FetchTeamDirectory reads the redaction directory of the phase providing the teams. That route
// is not scoped to the caller's teams and answers the caller's token only together with the
// service key. Any answer other than 200 fails instead of returning a partial directory.
func FetchTeamDirectory(authHeader, serviceKey string, coursePhaseID uuid.UUID) (TeamDirectory, error) {
	resolution, found, err := findTeamsResolution(authHeader, coursePhaseID)
	if err != nil || !found {
		return TeamDirectory{}, err
	}
	targetURL, err := resolutionURL(resolution, "redaction-directory")
	if err != nil {
		return TeamDirectory{}, err
	}

	directory := TeamDirectory{Found: true, TeamPhaseID: resolution.CoursePhaseID}
	if err := GetWithServiceKey(targetURL, authHeader, serviceKey, &directory); err != nil {
		return TeamDirectory{}, fmt.Errorf("could not fetch the team directory: %w", err)
	}
	return directory, nil
}

// GetWithServiceKey reads a route that needs the assessment server's redaction directory key on
// top of the caller's token.
func GetWithServiceKey(targetURL, authHeader, serviceKey string, target any) error {
	header := http.Header{}
	header.Set("Authorization", authHeader)
	header.Set(ai.ServiceHeader, directoryServiceName)
	header.Set(ai.ServiceTokenHeader, serviceKey)
	status, body, err := getWithHeader(targetURL, header)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("received status %d", status)
	}
	return json.Unmarshal(body, target)
}
