package teams

import (
	"errors"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	"github.com/prompt-edu/prompt-sdk/tutorscope"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/team_allocation/caller"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/team/teamDTO"
	log "github.com/sirupsen/logrus"
)

func RegisterRoutes(routerGroup *gin.RouterGroup, service *TeamsService, authMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	teamRouter := routerGroup.Group("/team")
	scopingMW := tutorscope.TeamsMiddleware(tutorscope.NewPgxTeamsResolver(service.conn))

	teamRouter.GET("", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor, promptSDK.CourseStudent), scopingMW, service.getAllTeams)
	teamRouter.POST("", audit.Describe("Created teams"), authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.createTeams)
	teamRouter.POST("/import", audit.Describe("Imported teams"), authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.importTeams)
	teamRouter.PUT("/:teamID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.updateTeam)
	teamRouter.DELETE("/:teamID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.deleteTeam)

	teamRouter.POST("/student-names", audit.Describe("Added student names to team allocations"), authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.addStudentNamesToTeams)

	// Lecturers only, since it carries the tutors' logins: GET /team also serves students and tutors.
	teamRouter.GET("/tutors", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getTutorAssignments)
	teamRouter.POST("/tutors", audit.Describe("Imported tutors"), authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.importTutors)
	teamRouter.GET("/tutors/me", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), service.getMyTutor)
	teamRouter.POST("/:teamID/tutors", audit.Describe("Added a tutor to a team"), authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.addTutorToTeam)
	teamRouter.DELETE("/:teamID/tutors/:tutorID", audit.Describe("Removed a tutor from a team"), authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.removeTutorFromTeam)

	// required for inter-phase communication protocol
	teamRouter.GET("/:teamID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor, promptSDK.CourseStudent), scopingMW, service.getTeamByID)
}

// getAllTeams godoc
// @Summary Get all teams
// @Description Get all teams for a course phase
// @Tags team
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Description Students see only their own team, with the members of the last publish. Everyone else sees every team with the saved members.
// @Success 200 {object} map[string][]teamDTO.Team
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team [get]
func (s *TeamsService) getAllTeams(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	studentOnly := caller.IsStudentOnly(c)
	teams, err := s.GetAllTeams(c, coursePhaseID, studentOnly)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	if studentOnly {
		// The other teams' members are not a student's to see
		teams = teamsWithMember(teams, caller.OwnParticipation(c))
	}

	if tutorTeamIDs, scoped := tutorscope.TeamIDs(c); scoped {
		teams = filterTeamsByID(teams, tutorTeamIDs)
	}

	c.JSON(http.StatusOK, gin.H{"teams": teams})
}

func teamsWithMember(teams []teamDTO.Team, courseParticipationID uuid.UUID) []teamDTO.Team {
	result := make([]teamDTO.Team, 0, 1)
	for _, t := range teams {
		if slices.ContainsFunc(t.Members, func(member promptTypes.Person) bool { return member.ID == courseParticipationID }) {
			result = append(result, t)
		}
	}
	return result
}

func filterTeamsByID(teams []teamDTO.Team, teamIDs []uuid.UUID) []teamDTO.Team {
	result := make([]teamDTO.Team, 0, len(teamIDs))
	for _, t := range teams {
		if slices.Contains(teamIDs, t.ID) {
			result = append(result, t)
		}
	}
	return result
}

// getTeamByID godoc
// @Summary Get team by ID
// @Description Get a specific team by its ID. Students only get it once the allocation is published.
// @Tags team
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param teamID path string true "Team UUID"
// @Success 200 {object} teamDTO.Team
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/{teamID} [get]
func (s *TeamsService) getTeamByID(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	teamID, err := uuid.Parse(c.Param("teamID"))
	if err != nil {
		log.Error("Error parsing teamID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if tutorTeamIDs, scoped := tutorscope.TeamIDs(c); scoped && !slices.Contains(tutorTeamIDs, teamID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "access restricted to assigned teams"})
		return
	}

	if caller.IsStudentOnly(c) {
		published, err := s.matching.IsPublished(c, coursePhaseID)
		if err != nil {
			sdkUtils.HandleError(c, http.StatusInternalServerError, err)
			return
		}
		if !published {
			c.JSON(http.StatusNotFound, gin.H{"error": "the teams are not published yet"})
			return
		}
	}

	team, err := s.GetTeamByID(c, coursePhaseID, teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			sdkUtils.HandleError(c, http.StatusNotFound, err)
		} else {
			sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		}
		return
	}
	c.JSON(http.StatusOK, team)
}

// createTeams godoc
// @Summary Create new teams
// @Description Create one or more new teams for a course phase, optionally all with the same hard size bounds and description
// @Tags team
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param request body teamDTO.CreateTeamsRequest true "Team names to create and their sizes"
// @Success 201
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team [post]
func (s *TeamsService) createTeams(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var request teamDTO.CreateTeamsRequest
	if err := c.BindJSON(&request); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.CreateNewTeams(c, request.TeamNames, coursePhaseID, request.MinSize, request.MaxSize, request.Description)
	if errors.Is(err, ErrInvalidTeamSize) || errors.Is(err, ErrDescriptionTooLong) || errors.Is(err, ErrInvalidTeamName) || errors.Is(err, ErrTooManyTeams) {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusCreated)
}

// updateTeam godoc
// @Summary Update team
// @Description Replace a team's name and hard size bounds, and its description when given. A missing size clears it.
// @Tags team
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param teamID path string true "Team UUID"
// @Param request body teamDTO.UpdateTeamRequest true "New team name and sizes"
// @Success 200
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/{teamID} [put]
func (s *TeamsService) updateTeam(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	teamID, err := uuid.Parse(c.Param("teamID"))
	if err != nil {
		log.Error("Error parsing teamID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var request teamDTO.UpdateTeamRequest
	if err := c.BindJSON(&request); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateTeam(c, coursePhaseID, teamID, request.NewTeamName, request.MinSize, request.MaxSize, request.Description)
	if errors.Is(err, ErrInvalidTeamSize) || errors.Is(err, ErrDescriptionTooLong) || errors.Is(err, ErrInvalidTeamName) {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusOK)
}

// deleteTeam godoc
// @Summary Delete team
// @Description Delete a team by its ID. A team with saved or published members cannot be deleted (409).
// @Tags team
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param teamID path string true "Team UUID"
// @Success 200
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 409 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/{teamID} [delete]
func (s *TeamsService) deleteTeam(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	teamID, err := uuid.Parse(c.Param("teamID"))
	if err != nil {
		log.Error("Error parsing teamID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.DeleteTeam(c, coursePhaseID, teamID)
	if errors.Is(err, ErrTeamHasMembers) {
		sdkUtils.HandleError(c, http.StatusConflict, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusOK)
}

// addStudentNamesToTeams godoc
// @Summary Add student names to allocations
// @Description Add student first and last names to team allocations
// @Tags team
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param request body teamDTO.StudentNameUpdateRequest true "Student names per participation ID"
// @Success 200
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/student-names [post]
func (s *TeamsService) addStudentNamesToTeams(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var req teamDTO.StudentNameUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if err := s.AddStudentNamesToAllocations(c, coursePhaseID, req); err != nil {
		log.Error("Error adding student names to allocations: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.Status(http.StatusOK)
}

// getTutorAssignments godoc
// @Summary List tutor assignments
// @Description List every team each tutor of the course phase leads, one entry per tutor and team, with the tutor's id and university login (empty for a tutor stored without one).
// @Tags team
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {array} teamDTO.TutorAssignment
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/tutors [get]
func (s *TeamsService) getTutorAssignments(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	assignments, err := s.GetTutorAssignments(c, coursePhaseID)
	if err != nil {
		log.Error("Error getting tutor assignments: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, assignments)
}

// importTutors godoc
// @Summary Import tutors
// @Description Set the teams of each listed tutor. A tutor is identified by their university login, which is required: their previous assignments in the phase are replaced, and an existing tutor keeps their id.
// @Tags team
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param request body []teamDTO.Tutor true "Tutors to import"
// @Success 201
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/tutors [post]
func (s *TeamsService) importTutors(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var tutors []teamDTO.Tutor
	if err := c.BindJSON(&tutors); err != nil {
		log.Error("Error binding tutors: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if err := s.ImportTutors(c, coursePhaseID, tutors); err != nil {
		if errors.Is(err, ErrMissingLogin) || errors.Is(err, ErrMissingTutorID) || errors.Is(err, ErrDuplicateLogin) ||
			errors.Is(err, ErrDuplicateTutorID) ||
			errors.Is(err, ErrNoTeams) || errors.Is(err, ErrInvalidTeamForPhase) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		log.Error("Error importing tutors: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.Status(http.StatusCreated)
}

// addTutorToTeam godoc
// @Summary Add a tutor to a team
// @Description Add one tutor to one team of the course phase. The tutor is identified by their university login, which is required: a tutor who already exists in the phase keeps their id and leads the team in addition to their other teams. Answers 200 instead of 201 when the tutor already leads the team.
// @Tags team
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param teamID path string true "Team UUID"
// @Param request body teamDTO.TeamTutor true "Tutor to add"
// @Success 200 {object} promptTypes.Person
// @Success 201 {object} promptTypes.Person
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/{teamID}/tutors [post]
func (s *TeamsService) addTutorToTeam(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	teamID, err := uuid.Parse(c.Param("teamID"))
	if err != nil {
		log.Error("Error parsing teamID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var tutor teamDTO.TeamTutor
	if err := c.BindJSON(&tutor); err != nil {
		log.Error("Error binding tutor: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	stored, added, err := s.AddTutorToTeam(c, coursePhaseID, teamID, tutor)
	if err != nil {
		if errors.Is(err, ErrMissingLogin) || errors.Is(err, ErrMissingTutorID) || errors.Is(err, ErrInvalidTeamForPhase) ||
			errors.Is(err, ErrTutorIDOnTeam) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		log.Error("Error adding tutor to team: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	if !added {
		c.JSON(http.StatusOK, stored)
		return
	}
	c.JSON(http.StatusCreated, stored)
}

// removeTutorFromTeam godoc
// @Summary Remove a tutor from a team
// @Description Remove one tutor from one team of the course phase. A tutor removed from their last team is no longer a tutor of the phase, and the id kept for their login is dropped: a later add can store them under another id, which no longer matches their tutor evaluations. Confirm with the user before removing a tutor's last team, and move a tutor by adding the new team before removing the old one.
// @Tags team
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param teamID path string true "Team UUID"
// @Param tutorID path string true "Tutor UUID"
// @Success 200
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/{teamID}/tutors/{tutorID} [delete]
func (s *TeamsService) removeTutorFromTeam(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	teamID, err := uuid.Parse(c.Param("teamID"))
	if err != nil {
		log.Error("Error parsing teamID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	tutorID, err := uuid.Parse(c.Param("tutorID"))
	if err != nil {
		log.Error("Error parsing tutorID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if err := s.RemoveTutorFromTeam(c, coursePhaseID, teamID, tutorID); err != nil {
		if errors.Is(err, ErrInvalidTeamForPhase) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrTutorNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "the tutor does not lead this team"})
			return
		}
		log.Error("Error removing tutor from team: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.Status(http.StatusOK)
}

// getMyTutor godoc
// @Summary Get the caller's tutor record
// @Description Get the tutor that the caller's university login belongs to in this course phase, so other phases can match the caller to a team's tutors
// @Tags team
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} promptTypes.Person
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 401 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/tutors/me [get]
func (s *TeamsService) getMyTutor(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	tokenUser, ok := keycloakTokenVerifier.GetTokenUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authenticated user not found in context"})
		return
	}

	tutor, err := s.GetTutorByUniversityLogin(c, coursePhaseID, tutorscope.NormalizeLogin(tokenUser.UniversityLogin))
	if err != nil {
		if errors.Is(err, ErrTutorNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "the caller is not a tutor in this course phase"})
			return
		}
		log.Error("Error getting the caller's tutor record: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, tutor)
}

// importTeams godoc
// @Summary Import teams from a CSV
// @Description The format is documented in docs/user/team_allocation_projects.md: a name column, optional description, min_size and max_size, and constraint columns like gender, ~study_program, question:<title>, skill:<name>, skills or country_list, each with an optional "<column> count". Projects are matched by name, ignoring case. An import replaces the constraints an earlier import set for a project, constraints added by hand stay. Any row error writes nothing; errors and warnings carry their line.
// @Tags team
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param dryRun query bool false "Only validate"
// @Param request body teamDTO.TeamImportRequest true "CSV content"
// @Success 200 {object} teamDTO.TeamImportResult
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 403 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/import [post]
func (s *TeamsService) importTeams(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	dryRun := c.Query("dryRun") == "true"
	var request teamDTO.TeamImportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	result, err := s.ImportTeams(c, c.GetHeader("Authorization"), coursePhaseID, request.CSV, dryRun)
	if err != nil {
		// The details name internal URLs or database tables, so they stay in the log
		log.Error("Error importing teams: ", err)
		if errors.Is(err, matching.ErrCore) {
			c.JSON(http.StatusBadGateway, sdkUtils.ErrorResponse{Error: "PROMPT core did not answer as expected. Please try again."})
			return
		}
		c.JSON(http.StatusInternalServerError, sdkUtils.ErrorResponse{Error: "Could not import the teams. Please try again."})
		return
	}
	c.JSON(http.StatusOK, result)
}
