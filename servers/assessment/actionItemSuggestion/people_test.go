package actionItemSuggestion

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	directoryPhaseID = uuid.MustParse("5c000000-0000-0000-0000-000000000001")
	teamPhaseID      = uuid.MustParse("5c000000-0000-0000-0000-000000000002")
	courseID         = uuid.MustParse("5c000000-0000-0000-0000-000000000003")
	// otherTutorID leads a team the student is not in and is no participant of either phase.
	otherTutorID = uuid.MustParse("5c000000-0000-0000-0000-000000000004")
	lecturerID   = uuid.MustParse("5c000000-0000-0000-0000-000000000005")
)

// directorySources stands in for core and the team phase. A status other than 200 makes that
// source refuse, as it would for a caller without the lecturer role.
type directorySources struct {
	hasTeams     bool
	tutorsStatus int
	staffStatus  int
}

func startDirectorySources(t *testing.T, sources directorySources) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	t.Setenv("SERVER_CORE_HOST", server.URL)

	participants := map[uuid.UUID][]gin.H{
		directoryPhaseID: {{"courseParticipationID": subjectID, "student": gin.H{"firstName": "Ada", "lastName": "Lovelace", "email": "ada@tum.de", "universityLogin": "ge12ada", "matriculationNumber": "03712345"}}},
		teamPhaseID:      {{"courseParticipationID": teammateID, "student": gin.H{"firstName": "Grace", "lastName": "Hopper", "email": "grace@tum.de", "universityLogin": "ge34gra"}}},
	}
	router.GET("/api/course_phases/:id/participations", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"participations": participants[uuid.MustParse(c.Param("id"))], "resolutions": []gin.H{}})
	})
	router.GET("/api/course_phases/:id/course_phase_data", func(c *gin.Context) {
		resolutions := []promptSDK.Resolution{}
		if sources.hasTeams {
			resolutions = append(resolutions, promptSDK.Resolution{DtoName: "teams", BaseURL: server.URL + "/team-phase/api", EndpointPath: "/team", CoursePhaseID: teamPhaseID})
		}
		c.JSON(http.StatusOK, gin.H{"prevData": gin.H{}, "resolutions": resolutions})
	})
	router.GET("/api/course_phases/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "courseID": courseID})
	})
	router.GET("/api/keycloak/:courseID/group/staff", func(c *gin.Context) {
		if sources.staffStatus != http.StatusOK {
			c.Status(sources.staffStatus)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"lecturers": []gin.H{{"keycloakUserID": lecturerID, "username": "prof.babbage", "email": "babbage@tum.de", "firstName": "Charles", "lastName": "Babbage", "universityLogin": "ge78bab"}},
			"editors":   []gin.H{},
		})
	})
	router.GET("/team-phase/api/course_phase/:id/team", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"teams": []gin.H{
			{"id": uuid.New(), "name": "Ours", "members": []gin.H{{"id": subjectID, "firstName": "Ada", "lastName": "Lovelace"}, {"id": teammateID, "firstName": "Grace", "lastName": "Hopper"}}, "tutors": []gin.H{{"id": tutorID, "firstName": "Ömer", "lastName": "Şahin"}}},
			{"id": uuid.New(), "name": "Theirs", "members": []gin.H{}, "tutors": []gin.H{{"id": otherTutorID, "firstName": "Wei", "lastName": "He"}}},
		}})
	})
	router.GET("/team-phase/api/course_phase/:id/team/tutors", func(c *gin.Context) {
		if sources.tutorsStatus != http.StatusOK {
			c.Status(sources.tutorsStatus)
			return
		}
		c.JSON(http.StatusOK, []gin.H{
			{"id": tutorID, "universityLogin": "ge90oms", "teamID": uuid.New()},
			{"id": otherTutorID, "universityLogin": "ge56wei", "teamID": uuid.New()},
		})
	})
}

func TestFetchPeopleBuildsTheCompleteDirectory(t *testing.T) {
	startDirectorySources(t, directorySources{hasTeams: true, tutorsStatus: http.StatusOK, staffStatus: http.StatusOK})

	people, err := FetchPeople(context.Background(), "Bearer lecturer", directoryPhaseID)
	require.NoError(t, err)

	redactor := NewRedactor(subjectID, people)
	tests := map[string]string{
		"Ada Lovelace and ge12ada":                      "[the student] and [the student]",
		"Grace reached ge34gra and grace@tum.de":        "[another person] reached [another person] and [another person]",
		"Ömer Şahin, login ge90oms":                     "[another person], login [another person]",
		"Wei He from the other team, login GE56WEI":     "[another person] from the other team, login [another person]",
		"Charles Babbage, prof.babbage, babbage@tum.de": "[another person], [another person], [another person]",
		"Babbage's login ge78bab":                       "[another person]'s login [another person]",
	}
	for input, expected := range tests {
		assert.Equal(t, expected, redactor.Redact(input), input)
	}
	assert.Equal(t, "[another person]", redactor.Redact(otherTutorID.String()))
}

func TestFetchPeopleWithoutTeamsStillLoadsTheStaff(t *testing.T) {
	startDirectorySources(t, directorySources{staffStatus: http.StatusOK})

	people, err := FetchPeople(context.Background(), "Bearer lecturer", directoryPhaseID)
	require.NoError(t, err)

	assert.Equal(t, "[another person] and [the student]", NewRedactor(subjectID, people).Redact("Babbage and Ada"))
}

// The tutors and staff routes answer lecturers and admins only. Anyone else gets no directory
// instead of a partial one.
func TestFetchPeopleFailsClosedWhenASourceRefuses(t *testing.T) {
	tests := map[string]directorySources{
		"tutors refused": {hasTeams: true, tutorsStatus: http.StatusForbidden, staffStatus: http.StatusOK},
		"staff refused":  {hasTeams: true, tutorsStatus: http.StatusOK, staffStatus: http.StatusForbidden},
		"tutors missing": {hasTeams: true, tutorsStatus: http.StatusNotFound, staffStatus: http.StatusOK},
	}
	for name, sources := range tests {
		t.Run(name, func(t *testing.T) {
			startDirectorySources(t, sources)

			people, err := FetchPeople(context.Background(), "Bearer editor", directoryPhaseID)

			assert.Error(t, err)
			assert.Nil(t, people)
		})
	}
}
