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

// FetchPeople is the PeopleFetcher main wires. It loads the complete redaction directory with the
// caller's own token: the participants of the phase and of the phase providing its teams, every
// team member and tutor with the tutors' logins, and the course's lecturers and editors. The
// tutors and staff routes answer lecturers and admins only, which is why the suggestions refuse
// tutors (#2510). Any source that does not answer fails the whole directory.
func FetchPeople(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]Person, error) {
	people, err := fetchParticipants(authHeader, coursePhaseID)
	if err != nil {
		return nil, err
	}

	directory, err := teamScope.FetchTeamDirectory(authHeader, coursePhaseID)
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

	staff, err := fetchCourseStaff(authHeader, coursePhaseID)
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

func fetchCourseStaff(authHeader string, coursePhaseID uuid.UUID) ([]Person, error) {
	var phase struct {
		CourseID uuid.UUID `json:"courseID"`
	}
	if err := fetchCore(authHeader, &phase, "api/course_phases", coursePhaseID.String()); err != nil {
		return nil, fmt.Errorf("could not fetch the course of phase %s: %w", coursePhaseID, err)
	}
	if phase.CourseID == uuid.Nil {
		return nil, fmt.Errorf("phase %s names no course", coursePhaseID)
	}

	var staff struct {
		Lecturers []staffMember `json:"lecturers"`
		Editors   []staffMember `json:"editors"`
	}
	if err := fetchCore(authHeader, &staff, "api/keycloak", phase.CourseID.String(), "group/staff"); err != nil {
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
