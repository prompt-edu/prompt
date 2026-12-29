package actionItemSuggestion

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testDirectoryKey = "assessment-directory-key"

var (
	directoryPhaseID = uuid.MustParse("5c000000-0000-0000-0000-000000000001")
	teamPhaseID      = uuid.MustParse("5c000000-0000-0000-0000-000000000002")
	// otherTutorID leads a team the student is not in and is no participant of either phase.
	otherTutorID = uuid.MustParse("5c000000-0000-0000-0000-000000000004")
	lecturerID   = uuid.MustParse("5c000000-0000-0000-0000-000000000005")
)

// directorySources stands in for core and the team phase. Both directory routes answer 401
// without the assessment server's service key, and a status other than 200 makes that source fail.
type directorySources struct {
	hasTeams        bool
	directoryStatus int
	staffStatus     int
	// directoryCallers collects the Authorization header of every answered directory request.
	directoryCallers *[]string
}

func (sources directorySources) admits(c *gin.Context, status int) bool {
	if c.GetHeader(ai.ServiceHeader) != "assessment" || c.GetHeader(ai.ServiceTokenHeader) != testDirectoryKey {
		c.Status(http.StatusUnauthorized)
		return false
	}
	if status != http.StatusOK {
		c.Status(status)
		return false
	}
	if sources.directoryCallers != nil {
		*sources.directoryCallers = append(*sources.directoryCallers, c.GetHeader("Authorization"))
	}
	return true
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
	router.GET("/api/course_phases/:id/redaction-directory", func(c *gin.Context) {
		if !sources.admits(c, sources.staffStatus) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"lecturers": []gin.H{{"keycloakUserID": lecturerID, "username": "prof.babbage", "email": "babbage@tum.de", "firstName": "Charles", "lastName": "Babbage", "universityLogin": "ge78bab"}},
			"editors":   []gin.H{},
		})
	})
	teams := []gin.H{
		{"id": uuid.New(), "name": "Ours", "members": []gin.H{{"id": subjectID, "firstName": "Ada", "lastName": "Lovelace"}, {"id": teammateID, "firstName": "Grace", "lastName": "Hopper"}}, "tutors": []gin.H{{"id": tutorID, "firstName": "Ömer", "lastName": "Şahin"}}},
		{"id": uuid.New(), "name": "Theirs", "members": []gin.H{}, "tutors": []gin.H{{"id": otherTutorID, "firstName": "Wei", "lastName": "He"}}},
	}
	// The scoped team list a tutor's own token gets: only the team they lead.
	router.GET("/team-phase/api/course_phase/:id/team", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"teams": teams[:1]})
	})
	router.GET("/team-phase/api/course_phase/:id/team/redaction-directory", func(c *gin.Context) {
		if !sources.admits(c, sources.directoryStatus) {
			return
		}
		c.JSON(http.StatusOK, gin.H{"teams": teams, "tutors": []gin.H{
			{"id": tutorID, "universityLogin": "ge90oms", "teamID": uuid.New()},
			{"id": otherTutorID, "universityLogin": "ge56wei", "teamID": uuid.New()},
		}})
	})
}

func TestFetchPeopleBuildsTheCompleteDirectory(t *testing.T) {
	startDirectorySources(t, directorySources{hasTeams: true, directoryStatus: http.StatusOK, staffStatus: http.StatusOK})

	people, err := NewPeopleFetcher(testDirectoryKey)(context.Background(), "Bearer editor", directoryPhaseID)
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

	people, err := NewPeopleFetcher(testDirectoryKey)(context.Background(), "Bearer editor", directoryPhaseID)
	require.NoError(t, err)

	assert.Equal(t, "[another person] and [the student]", NewRedactor(subjectID, people).Redact("Babbage and Ada"))
}

// A directory that misses a source could let a name through, so any source that does not answer
// fails the whole directory, and so does a missing or wrong service key.
func TestFetchPeopleFailsClosedWhenASourceRefuses(t *testing.T) {
	tests := map[string]struct {
		sources directorySources
		key     string
	}{
		"team directory refused": {directorySources{hasTeams: true, directoryStatus: http.StatusForbidden, staffStatus: http.StatusOK}, testDirectoryKey},
		"team directory missing": {directorySources{hasTeams: true, directoryStatus: http.StatusNotFound, staffStatus: http.StatusOK}, testDirectoryKey},
		"staff refused":          {directorySources{hasTeams: true, directoryStatus: http.StatusOK, staffStatus: http.StatusForbidden}, testDirectoryKey},
		"staff down":             {directorySources{directoryStatus: http.StatusOK, staffStatus: http.StatusInternalServerError}, testDirectoryKey},
		"wrong service key":      {directorySources{hasTeams: true, directoryStatus: http.StatusOK, staffStatus: http.StatusOK}, "guessed"},
		"no service key":         {directorySources{directoryStatus: http.StatusOK, staffStatus: http.StatusOK}, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			startDirectorySources(t, test.sources)

			people, err := NewPeopleFetcher(test.key)(context.Background(), "Bearer editor", directoryPhaseID)

			assert.Error(t, err)
			assert.Nil(t, people)
		})
	}
}
