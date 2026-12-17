package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prompt-edu/prompt-sdk/tracing"
	"github.com/prompt-edu/prompt/servers/core/auth/service"
	"github.com/prompt-edu/prompt/servers/core/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
)

type authHandler struct {
	service *service.AuthService
}

// RegisterRoutes mounts the auth endpoints on the given router group.
// @Summary Auth Endpoints
// @Description Endpoints for authentication and participation
// @Tags auth
// @Security BearerAuth
func RegisterRoutes(router *gin.RouterGroup, authService *service.AuthService, authMiddleware func() gin.HandlerFunc, checkCoursePhasePermission permissionValidation.PermissionCheck) {
	setupAuthRouter(router, authService, authMiddleware, checkAccessControlByCourseIDWrapper(checkCoursePhasePermission))
}

func checkAccessControlByCourseIDWrapper(check permissionValidation.PermissionCheck) func(allowedRoles ...string) gin.HandlerFunc {
	return func(allowedRoles ...string) gin.HandlerFunc {
		return permissionValidation.CheckAccessControlByID(check, "coursePhaseID", allowedRoles...)
	}
}

func setupAuthRouter(router *gin.RouterGroup, authService *service.AuthService, authMiddleware func() gin.HandlerFunc, permissionIDMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	handler := &authHandler{service: authService}

	auth := router.Group("/auth", authMiddleware())

	coursePhaseauth := auth.Group("/course_phase/:coursePhaseID")
	// this endpoint could also be exposed without any authentication
	coursePhaseauth.GET("/roles", handler.getCoursePhaseAuthRoles)
	// returns a 401 if the user is not a student of the course
	coursePhaseauth.GET("is_student", permissionIDMiddleware(permissionValidation.CourseStudent), handler.getCoursePhaseParticipation)

	auth.GET("/subject_identifiers", handler.getSubjectIdentifiers)
}

// getCoursePhaseAuthRoles godoc
// @Summary Get course phase roles
// @Description Get the role mapping for a course phase
// @Tags auth
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} authDTO.GetCourseRoles
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /auth/course_phase/{coursePhaseID}/roles [get]
func (h *authHandler) getCoursePhaseAuthRoles(c *gin.Context) {
	// Get the course phase ID from the URL
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		c.IndentedJSON(http.StatusBadRequest, gin.H{"error": "invalid course phase ID"})
		return
	}

	// Without a token issue time, the zero time grants no org roles.
	roleMapping, err := h.service.GetCourseRoles(c, coursePhaseID, c.GetTime(keycloakTokenVerifier.CtxTokenIssuedAt))
	if err != nil {
		tracing.SetRequestError(c, err)
		c.IndentedJSON(http.StatusInternalServerError, gin.H{"error": "failed to get course roles"})
		return
	}

	c.JSON(http.StatusOK, roleMapping)
}

// getCoursePhaseParticipation godoc
// @Summary Get course phase participation
// @Description Check if the user is a student of the course phase
// @Tags auth
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} authDTO.GetCoursePhaseParticipation
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /auth/course_phase/{coursePhaseID}/is_student [get]
func (h *authHandler) getCoursePhaseParticipation(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		c.IndentedJSON(http.StatusBadRequest, gin.H{"error": "invalid course phase ID"})
		return
	}

	matriculationNumber := c.GetString("matriculationNumber")
	universityLogin := c.GetString("universityLogin")

	if matriculationNumber == "" || universityLogin == "" {
		c.IndentedJSON(http.StatusBadRequest, gin.H{"error": "missing matriculation number or university login"})
		return
	}

	participation, err := h.service.GetCoursePhaseParticipation(c, coursePhaseID, matriculationNumber, universityLogin)
	if err != nil {
		tracing.SetRequestError(c, err)
		c.IndentedJSON(http.StatusInternalServerError, gin.H{"error": "failed to get course phase participation"})
		return
	}

	c.JSON(http.StatusOK, participation)
}

// getSubjectIdentifiers godoc
// @Summary Get subject identifiers
// @Description For the user with the passed auth token, get the subject identifiers: userID, studentID, courseParticipationIDs
// @Tags auth
// @Produce json
// @Success 200 {object} keycloakCoreRequests.SubjectIdentifiers
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /auth/subject_identifiers [get]
func (h *authHandler) getSubjectIdentifiers(c *gin.Context) {

	subjectIdentifiers, err := h.service.GetSubjectIdentifiers(c)
	if err != nil {
		c.IndentedJSON(http.StatusBadRequest, gin.H{"error": "failed to get subject identifiers"})
		return
	}

	c.JSON(http.StatusOK, subjectIdentifiers)
}
