package coursePhaseConfig

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig/coursePhaseConfigDTO"
	log "github.com/sirupsen/logrus"
)

var ErrParticipantNotInPhase = errors.New("course participation is not part of this course phase")
var ErrParticipantLookup = errors.New("could not verify course participation")

// participationIDsResponse mirrors only the ids of core's participations payload. The
// resolutions it also returns are not followed, so an unrelated phase cannot fail a write.
type participationIDsResponse struct {
	Participations []struct {
		CourseParticipationID uuid.UUID `json:"courseParticipationID"`
	} `json:"participations"`
}

// ParticipantChecker reports whether a course participation belongs to a course phase.
// CheckParticipantInPhase is the implementation the services use; tests pass a stub.
type ParticipantChecker func(ctx context.Context, authHeader string, coursePhaseID, courseParticipationID uuid.UUID) error

// CheckParticipantInPhase returns ErrParticipantNotInPhase when core does not list the
// course participation as a participant of the course phase.
func CheckParticipantInPhase(ctx context.Context, authHeader string, coursePhaseID, courseParticipationID uuid.UUID) error {
	requestURL, err := url.JoinPath(sdkUtils.GetCoreUrl(), "api/course_phases", coursePhaseID.String(), "participations")
	if err != nil {
		log.Error("could not build course phase participations url: ", err)
		return ErrParticipantLookup
	}
	data, err := promptSDK.FetchJSON(ctx, requestURL, authHeader)
	if err != nil {
		log.Error("could not fetch course phase participations: ", err)
		return ErrParticipantLookup
	}

	var response participationIDsResponse
	if err := json.Unmarshal(data, &response); err != nil {
		log.Error("could not parse course phase participations: ", err)
		return ErrParticipantLookup
	}
	for _, participation := range response.Participations {
		if participation.CourseParticipationID == courseParticipationID {
			return nil
		}
	}
	return ErrParticipantNotInPhase
}

func GetParticipationsForCoursePhase(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]coursePhaseConfigDTO.AssessmentParticipationWithStudent, error) {
	coreURL := sdkUtils.GetCoreUrl()
	participations, err := promptSDK.FetchAndMergeParticipationsWithResolutions(ctx, coreURL, authHeader, coursePhaseID)
	if err != nil {
		log.Error("could not fetch course phase participations with students: ", err)
		return nil, errors.New("could not fetch course phase participations with students")
	}

	return coursePhaseConfigDTO.GetAssessmentStudentsFromParticipations(participations), nil
}

func GetParticipationForStudent(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, courseParticipationID uuid.UUID) (coursePhaseConfigDTO.AssessmentParticipationWithStudent, error) {
	coreURL := sdkUtils.GetCoreUrl()
	participation, err := promptSDK.FetchAndMergeCourseParticipationWithResolution(ctx, coreURL, authHeader, coursePhaseID, courseParticipationID)
	if err != nil {
		log.Error("could not fetch course phase participation with student: ", err)
		return coursePhaseConfigDTO.AssessmentParticipationWithStudent{}, errors.New("could not fetch course phase participation with student")
	}

	return coursePhaseConfigDTO.GetAssessmentStudentFromParticipation(participation), nil
}

// parsePersons parses team members from a raw interface slice
func parsePersons(personsRaw interface{}) []promptTypes.Person {
	persons := make([]promptTypes.Person, 0)

	if personsRaw == nil {
		return persons
	}

	personsSlice, isSlice := personsRaw.([]interface{})
	if !isSlice {
		log.Warn("Skipping persons: not a valid slice")
		return persons
	}
	for _, personData := range personsSlice {
		memberMap, isMap := personData.(map[string]interface{})
		if !isMap {
			log.Warn("Skipping person: not a valid map")
			continue
		}

		idStr, isString := memberMap["id"].(string)
		if !isString {
			log.Warn("Skipping person: missing or non-string 'id' field")
			continue
		}
		id, err := uuid.Parse(idStr)
		if err != nil {
			log.Warnf("Skipping person: invalid UUID format for 'id': %v", err)
			continue
		}

		firstName, _ := memberMap["firstName"].(string)
		lastName, _ := memberMap["lastName"].(string)

		member := promptTypes.Person{
			ID:        id,
			FirstName: firstName,
			LastName:  lastName,
		}
		persons = append(persons, member)
	}

	return persons
}

// parseTeam parses individual team data from a map interface
func parseTeam(teamData interface{}, index int) (promptTypes.Team, bool) {
	teamMap, isMap := teamData.(map[string]interface{})
	if !isMap {
		log.Warnf("Skipping team at index %d: not a valid map", index)
		return promptTypes.Team{}, false
	}

	// Parse team ID
	teamIDRaw, idExists := teamMap["id"]
	if !idExists {
		log.Warnf("Skipping team at index %d: missing 'id' field", index)
		return promptTypes.Team{}, false
	}
	teamIDStr, isString := teamIDRaw.(string)
	if !isString {
		log.Warnf("Skipping team at index %d: 'id' field is not a string", index)
		return promptTypes.Team{}, false
	}
	teamID, err := uuid.Parse(teamIDStr)
	if err != nil {
		log.Warnf("Skipping team at index %d: invalid UUID format for 'id': %v", index, err)
		return promptTypes.Team{}, false
	}

	// Parse team name
	teamNameRaw, nameExists := teamMap["name"]
	if !nameExists {
		log.Warnf("Skipping team at index %d: missing 'name' field", index)
		return promptTypes.Team{}, false
	}
	teamName, isNameString := teamNameRaw.(string)
	if !isNameString {
		log.Warnf("Skipping team at index %d: 'name' field is not a string", index)
		return promptTypes.Team{}, false
	}

	// Parse team members
	membersRaw, membersExists := teamMap["members"]
	var members []promptTypes.Person
	if membersExists {
		members = parsePersons(membersRaw)
	} else {
		members = make([]promptTypes.Person, 0)
	}

	// Parse team tutors
	tutorsRaw, tutorsExists := teamMap["tutors"]
	var tutors []promptTypes.Person
	if tutorsExists {
		tutors = parsePersons(tutorsRaw)
	} else {
		tutors = make([]promptTypes.Person, 0)
	}

	team := promptTypes.Team{
		ID:      teamID,
		Name:    teamName,
		Members: members,
		Tutors:  tutors,
	}

	return team, true
}

// parseTeams parses the teams slice from the course phase resolution
func parseTeams(teamsRaw interface{}) ([]promptTypes.Team, error) {
	teams := make([]promptTypes.Team, 0)

	if teamsRaw == nil {
		log.Warn("No 'teams' field found in course phase resolution")
		return teams, nil
	}

	teamsSlice, isSlice := teamsRaw.([]interface{})
	if !isSlice {
		log.Error("'teams' field is not a slice")
		return nil, errors.New("invalid teams data structure")
	}

	for i, teamData := range teamsSlice {
		if team, ok := parseTeam(teamData, i); ok {
			teams = append(teams, team)
		}
	}

	return teams, nil
}

func GetTeamsForCoursePhase(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]promptTypes.Team, error) {
	coreURL := sdkUtils.GetCoreUrl()
	cpWithResoultion, err := promptSDK.FetchAndMergeCoursePhaseWithResolution(ctx, coreURL, authHeader, coursePhaseID)
	if err != nil {
		log.Error("could not fetch course phase with resolution: ", err)
		return nil, errors.New("could not fetch course phase with resolution")
	}

	teamsRaw, teamsExists := cpWithResoultion["teams"]
	if !teamsExists {
		return make([]promptTypes.Team, 0), nil
	}

	return parseTeams(teamsRaw)
}
