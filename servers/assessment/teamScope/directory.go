package teamScope

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
)

// Tutor is one team a tutor leads, as the team phase lists it to lecturers.
type Tutor struct {
	ID              uuid.UUID `json:"id"`
	UniversityLogin string    `json:"universityLogin"`
}

// TeamDirectory is everyone the phase providing the teams knows: every team with its members and
// tutors, and every tutor's login. Found is false when the course phase has no teams input.
type TeamDirectory struct {
	Found       bool
	TeamPhaseID uuid.UUID
	Teams       []promptTypes.Team
	Tutors      []Tutor
}

// FetchTeamDirectory reads every team and every tutor of the phase providing the teams with the
// caller's own token. The tutors route answers lecturers and admins only, so for anyone else this
// fails instead of returning a partial directory, and so does any answer other than 200.
func FetchTeamDirectory(authHeader string, coursePhaseID uuid.UUID) (TeamDirectory, error) {
	resolution, found, err := findTeamsResolution(authHeader, coursePhaseID)
	if err != nil || !found {
		return TeamDirectory{}, err
	}

	var teams struct {
		Teams []promptTypes.Team `json:"teams"`
	}
	if err := getJSON(authHeader, resolution, &teams); err != nil {
		return TeamDirectory{}, fmt.Errorf("could not fetch the teams: %w", err)
	}
	var tutors []Tutor
	if err := getJSON(authHeader, resolution, &tutors, "tutors"); err != nil {
		return TeamDirectory{}, fmt.Errorf("could not fetch the tutors: %w", err)
	}

	return TeamDirectory{Found: true, TeamPhaseID: resolution.CoursePhaseID, Teams: teams.Teams, Tutors: tutors}, nil
}

func getJSON(authHeader string, resolution promptSDK.Resolution, target any, extraSegments ...string) error {
	targetURL, err := resolutionURL(resolution, extraSegments...)
	if err != nil {
		return err
	}
	status, body, err := getAsCaller(targetURL, authHeader)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("received status %d", status)
	}
	return json.Unmarshal(body, target)
}
