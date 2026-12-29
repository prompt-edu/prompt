package teams

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt-sdk/serviceAuth"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/self_team_allocation/team/teamDTO"
	log "github.com/sirupsen/logrus"
)

// RegisterRedactionDirectoryRoute mounts the directory behind a service key on top of the caller's
// role: it lists every tutor's login without tutor scoping, which a course editor must not read directly.
func RegisterRedactionDirectoryRoute(routerGroup *gin.RouterGroup, service *TeamsService, authMiddleware func(allowedRoles ...string) gin.HandlerFunc, serviceKeys serviceAuth.Keys) {
	routerGroup.GET("/team/redaction-directory",
		serviceAuth.Middleware(serviceKeys, ai.ServiceHeader, ai.ServiceTokenHeader),
		authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor),
		service.getRedactionDirectory)
}

// getRedactionDirectory godoc
// @Summary Get the redaction directory
// @Description Server to server only: every team with its members and tutors, and every tutor's university login, so the assessment server can redact feedback before it reaches a model. Needs a service key from REDACTION_DIRECTORY_KEYS on top of the caller's token.
// @Tags team
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param X-Prompt-Service header string true "Calling service"
// @Param X-Prompt-Service-Token header string true "Service key"
// @Success 200 {object} teamDTO.RedactionDirectory
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/team/redaction-directory [get]
func (s *TeamsService) getRedactionDirectory(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	teams, err := s.GetAllTeams(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	tutors, err := s.GetTutorAssignments(c, coursePhaseID)
	if err != nil {
		log.Error("Error getting tutor assignments: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, teamDTO.RedactionDirectory{Teams: teams, Tutors: tutors})
}
