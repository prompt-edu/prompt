package keycloakRealmManager

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/prompt-edu/prompt-sdk/serviceAuth"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	log "github.com/sirupsen/logrus"
)

// The header names prompt-sdk's ai package gives phase services for their service key.
const (
	serviceHeader      = "X-Prompt-Service"
	serviceTokenHeader = "X-Prompt-Service-Token"
)

// RegisterRedactionDirectoryRoute mounts the course staff behind a service key on top of the caller's
// role: a course editor may not read the staff directly, only a phase service on their behalf.
func RegisterRedactionDirectoryRoute(routerGroup *gin.RouterGroup, service *KeycloakRealmService, authMiddleware func() gin.HandlerFunc, checkCoursePhasePermission permissionValidation.PermissionCheck, serviceKeys serviceAuth.Keys) {
	routerGroup.GET("/course_phases/:uuid/redaction-directory",
		serviceAuth.Middleware(serviceKeys, serviceHeader, serviceTokenHeader),
		authMiddleware(),
		permissionValidation.CheckAccessControlByID(checkCoursePhasePermission, "uuid", permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor),
		service.getRedactionDirectory)
}

// getRedactionDirectory godoc
// @Summary Get the course staff of a course phase for redaction
// @Description Server to server only: the lecturers and editors of the phase's course with names, emails and logins, so a phase service can redact text before it reaches a model. Needs a service key from REDACTION_DIRECTORY_KEYS on top of the caller's token.
// @Tags keycloak
// @Produce json
// @Param uuid path string true "Course Phase UUID"
// @Param X-Prompt-Service header string true "Calling service"
// @Param X-Prompt-Service-Token header string true "Service key"
// @Success 200 {object} keycloakRealmDTO.CourseStaff
// @Failure 400 {object} utils.ErrorResponse
// @Failure 401 {object} utils.ErrorResponse
// @Failure 403 {object} utils.ErrorResponse
// @Failure 404 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /course_phases/{uuid}/redaction-directory [get]
func (s *KeycloakRealmService) getRedactionDirectory(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	coursePhase, err := s.queries.GetCoursePhase(c, coursePhaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		sdkUtils.HandleError(c, http.StatusNotFound, errors.New("course phase not found"))
		return
	}
	if err != nil {
		log.Error("Failed to get the course phase of a redaction directory: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to get the course phase"))
		return
	}

	staff, err := s.GetCompleteCourseStaff(c, coursePhase.CourseID)
	if err != nil {
		log.Error("Failed to get the course staff of a redaction directory: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to get the course staff"))
		return
	}

	c.JSON(http.StatusOK, staff)
}
