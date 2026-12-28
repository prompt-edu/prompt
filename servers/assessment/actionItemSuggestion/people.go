package actionItemSuggestion

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/assessment/teamScope"
)

// staffMember mirrors core's course staff entry.
type staffMember struct {
	KeycloakUserID  string `json:"keycloakUserID"`
	Username        string `json:"username"`
	Email           string `json:"email"`
	FirstName       string `json:"firstName"`
	LastName        string `json:"lastName"`
	UniversityLogin string `json:"universityLogin"`
}

// NewPeopleFetcher returns the PeopleFetcher main wires. It loads the complete redaction directory
// with the caller's own token: the participants of the phase and of the phase providing its teams,
// and, together with the service key, every team member and tutor with the tutors' logins and the
// course's lecturers and editors. Any source that does not answer fails the whole directory.
func NewPeopleFetcher(serviceKey string) PeopleFetcher {
	return func(_ context.Context, authHeader string, coursePhaseID uuid.UUID) ([]Person, error) {
		return fetchPeople(authHeader, serviceKey, coursePhaseID)
	}
}

func fetchPeople(authHeader, serviceKey string, coursePhaseID uuid.UUID) ([]Person, error) {
	people, err := fetchParticipants(authHeader, coursePhaseID)
	if err != nil {
		return nil, err
	}

	directory, err := teamScope.FetchTeamDirectory(authHeader, serviceKey, coursePhaseID)
	if err != nil {
		return nil, err
	}
	if directory.Found {
		teamPhasePeople, err := fetchParticipants(authHeader, directory.TeamPhaseID)
		if err != nil {
			return nil, err
		}
		people = append(people, teamPhasePeople...)
		for _, team := range directory.Teams {
			people = appendTeamPeople(people, team.Members)
			people = appendTeamPeople(people, team.Tutors)
		}
		for _, tutor := range directory.Tutors {
			people = append(people, Person{ID: tutor.ID, UniversityLogin: tutor.UniversityLogin})
		}
	}

	staff, err := fetchCourseStaff(authHeader, serviceKey, coursePhaseID)
	if err != nil {
		return nil, err
	}
	return append(people, staff...), nil
}

func fetchParticipants(authHeader string, coursePhaseID uuid.UUID) ([]Person, error) {
	var response promptSDK.CoursePhaseParticipationsWithResolutions
	if err := fetchCore(authHeader, &response, "api/course_phases", coursePhaseID.String(), "participations"); err != nil {
		return nil, fmt.Errorf("could not fetch the participants of phase %s: %w", coursePhaseID, err)
	}

	people := make([]Person, 0, len(response.Participations))
	for _, participation := range response.Participations {
		student := participation.Student
		people = append(people, Person{
			ID:                  participation.CourseParticipationID,
			FirstName:           student.FirstName,
			LastName:            student.LastName,
			Email:               student.Email,
			UniversityLogin:     student.UniversityLogin,
			MatriculationNumber: student.MatriculationNumber,
		})
	}
	return people, nil
}

func fetchCourseStaff(authHeader, serviceKey string, coursePhaseID uuid.UUID) ([]Person, error) {
	staffURL, err := url.JoinPath(sdkUtils.GetCoreUrl(), "api/course_phases", coursePhaseID.String(), "redaction-directory")
	if err != nil {
		return nil, err
	}
	var staff struct {
		Lecturers []staffMember `json:"lecturers"`
		Editors   []staffMember `json:"editors"`
	}
	if err := teamScope.GetWithServiceKey(staffURL, authHeader, serviceKey, &staff); err != nil {
		return nil, fmt.Errorf("could not fetch the course staff: %w", err)
	}

	people := make([]Person, 0, len(staff.Lecturers)+len(staff.Editors))
	for _, member := range append(staff.Lecturers, staff.Editors...) {
		// A Keycloak id that is no UUID stays out of the terms; everything else still counts.
		id, _ := uuid.Parse(member.KeycloakUserID)
		people = append(people, Person{
			ID:              id,
			FirstName:       member.FirstName,
			LastName:        member.LastName,
			Email:           member.Email,
			UniversityLogin: member.UniversityLogin,
			Username:        member.Username,
		})
	}
	return people, nil
}

func fetchCore(authHeader string, target any, segments ...string) error {
	requestURL, err := url.JoinPath(sdkUtils.GetCoreUrl(), segments...)
	if err != nil {
		return err
	}
	body, err := promptSDK.FetchJSON(requestURL, authHeader)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, target)
}

func appendTeamPeople(people []Person, persons []promptTypes.Person) []Person {
	for _, person := range persons {
		people = append(people, Person{
			ID:              person.ID,
			FirstName:       person.FirstName,
			LastName:        person.LastName,
			Email:           person.Email,
			UniversityLogin: person.UniversityLogin,
		})
	}
	return people
}
