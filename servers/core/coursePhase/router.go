package coursePhase

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/core/bodyLimit"
	"github.com/prompt-edu/prompt/servers/core/coursePhase/coursePhaseDTO"
	"github.com/prompt-edu/prompt/servers/core/meta"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	log "github.com/sirupsen/logrus"
)

// RegisterRoutes mounts the course phase endpoints on the given router group.
// @Summary Course Phase Endpoints
// @Description Endpoints for managing course phases
// @Tags course_phases
// @Security BearerAuth
func RegisterRoutes(router *gin.RouterGroup, service *CoursePhaseService, authMiddleware func() gin.HandlerFunc, checkCoursePhasePermission, checkCoursePermission permissionValidation.PermissionCheck) {
	setupCoursePhaseRouter(router, service, authMiddleware, checkAccessControlByIDWrapper(checkCoursePhasePermission), checkAccessControlByCourseIDWrapper(checkCoursePermission))
}

func checkAccessControlByIDWrapper(check permissionValidation.PermissionCheck) func(allowedRoles ...string) gin.HandlerFunc {
	return func(allowedRoles ...string) gin.HandlerFunc {
		return permissionValidation.CheckAccessControlByID(check, "uuid", allowedRoles...)
	}
}

func checkAccessControlByCourseIDWrapper(check permissionValidation.PermissionCheck) func(allowedRoles ...string) gin.HandlerFunc {
	return func(allowedRoles ...string) gin.HandlerFunc {
		return permissionValidation.CheckAccessControlByID(check, "courseID", allowedRoles...)
	}
}

func setupCoursePhaseRouter(router *gin.RouterGroup, s *CoursePhaseService, authMiddleware func() gin.HandlerFunc, permissionIDMiddleware, permissionCourseIDMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	coursePhase := router.Group("/course_phases", authMiddleware())
	coursePhase.GET("/:uuid", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor, permissionValidation.CourseStudent), s.getCoursePhaseByID)
	coursePhase.GET("/:uuid/course_phase_data", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor, permissionValidation.CourseStudent), s.getPrevPhaseDataByCoursePhaseID)
	coursePhase.GET("/:uuid/participation_status_counts", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getCoursePhaseParticipationStatusCounts)
	coursePhase.GET("/:uuid/exported_application_questions", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getExportedApplicationQuestions)

	// getting the course ID here to do correct rights management
	coursePhase.POST("/course/:courseID", permissionCourseIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), bodyLimit.WithLimit(bodyLimit.LargeMaxBytes), s.createCoursePhase)
	coursePhase.PUT("/:uuid", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), bodyLimit.WithLimit(bodyLimit.LargeMaxBytes), s.updateCoursePhase)
	coursePhase.DELETE("/:uuid", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.deleteCoursePhase)
}

// createCoursePhase godoc
// @Summary Create a course phase
// @Description Create a new course phase for a course
// @Tags course_phases
// @Accept json
// @Produce json
// @Param courseID path string true "Course UUID"
// @Param newCoursePhase body coursePhaseDTO.CreateCoursePhase true "Course phase to create"
// @Success 201 {object} coursePhaseDTO.CoursePhase
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /course_phases/course/{courseID} [post]
func (s *CoursePhaseService) createCoursePhase(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("courseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var newCoursePhase coursePhaseDTO.CreateCoursePhase
	if err := c.BindJSON(&newCoursePhase); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if err := validateCreateCoursePhase(newCoursePhase); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	coursePhase, err := s.CreateCoursePhase(c, courseID, newCoursePhase)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.IndentedJSON(http.StatusCreated, coursePhase)

}

// getCoursePhaseByID godoc
// @Summary Get course phase by ID
// @Description Get a course phase by UUID
// @Tags course_phases
// @Produce json
// @Param uuid path string true "Course Phase UUID"
// @Success 200 {object} coursePhaseDTO.CoursePhase
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /course_phases/{uuid} [get]
func (s *CoursePhaseService) getCoursePhaseByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	coursePhase, err := s.GetCoursePhaseByID(c, id)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	// shadow the restricted data for students
	courseTokenIdentifier := c.GetString("courseTokenIdentifier")

	userRoles, exists := c.Get("userRoles")
	if !exists {
		log.Error("userRoles not found in context")
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	userRolesMap, ok := userRoles.(map[string]bool)
	if !ok {
		log.Error("invalid roles format in context")
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	if !hasRestrictedDataAccess(userRolesMap, courseTokenIdentifier, c.GetBool(permissionValidation.CtxCourseOrgAdmin)) {
		// Hide restricted data for unauthorized users.
		coursePhase.RestrictedData = meta.MetaData{}
	}

	c.IndentedJSON(http.StatusOK, coursePhase)
}

// updateCoursePhase godoc
// @Summary Update a course phase
// @Description Update an existing course phase
// @Tags course_phases
// @Accept json
// @Produce json
// @Param updatedCoursePhase body coursePhaseDTO.UpdateCoursePhase true "Course phase to update"
// @Param uuid path string true "Course Phase UUID"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 404 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /course_phases/{uuid} [put]
func (s *CoursePhaseService) updateCoursePhase(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var updatedCoursePhase coursePhaseDTO.UpdateCoursePhase
	if err := c.BindJSON(&updatedCoursePhase); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if err := validateUpdateCoursePhase(updatedCoursePhase); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateCoursePhase(c, id, updatedCoursePhase)
	if errors.Is(err, ErrCoursePhaseNotFound) {
		sdkUtils.HandleError(c, http.StatusNotFound, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.Status(http.StatusOK)
}

// deleteCoursePhase godoc
// @Summary Delete a course phase
// @Description Delete a course phase by UUID
// @Tags course_phases
// @Produce json
// @Param uuid path string true "Course Phase UUID"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Failure 502 {object} utils.ErrorResponse
// @Router /course_phases/{uuid} [delete]
func (s *CoursePhaseService) deleteCoursePhase(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.DeleteCoursePhase(c, c.GetHeader("Authorization"), id)
	if errors.Is(err, ErrModuleDeletionFailed) {
		log.Error("Failed to delete course phase module data: ", err)
		sdkUtils.HandleError(c, http.StatusBadGateway, errors.New("failed to delete the course phase data held by the phase modules"))
		return
	}
	if err != nil {
		log.Error(err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to delete course phase"))
		return
	}

	c.Status(http.StatusOK)
}

// getPrevPhaseDataByCoursePhaseID godoc
// @Summary Get previous phase data by course phase ID
// @Description Get data from previous phases for a given course phase
// @Tags course_phases
// @Produce json
// @Param uuid path string true "Course Phase UUID"
// @Success 200 {object} coursePhaseDTO.PrevCoursePhaseData
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /course_phases/{uuid}/course_phase_data [get]
func (s *CoursePhaseService) getPrevPhaseDataByCoursePhaseID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	coursePhaseData, err := s.GetPrevPhaseDataByCoursePhaseID(c, id)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, coursePhaseData)
}

// courseOrgAdmin: the Admins of the course's org are Lecturer-equivalent on it.
func hasRestrictedDataAccess(userRolesMap map[string]bool, courseTokenIdentifier string, courseOrgAdmin bool) bool {
	return courseOrgAdmin || userRolesMap[permissionValidation.PromptAdmin] ||
		userRolesMap[fmt.Sprintf("%s-%s", courseTokenIdentifier, permissionValidation.CourseLecturer)] ||
		userRolesMap[fmt.Sprintf("%s-%s", courseTokenIdentifier, permissionValidation.CourseEditor)]
}

// getCoursePhaseParticipationStatusCounts godoc
// @Summary Get course phase participation status counts
// @Description Get counts of participation statuses for a course phase
// @Tags course_phases
// @Produce json
// @Param uuid path string true "Course Phase UUID"
// @Success 200 {object} map[string]int "Status counts"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /course_phases/{uuid}/participation_status_counts [get]
func (s *CoursePhaseService) getCoursePhaseParticipationStatusCounts(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	countsMap, err := s.GetCoursePhaseParticipationStatusCounts(c, id)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, countsMap)
}

// getExportedApplicationQuestions godoc
// @Summary Get the application questions exported to a course phase
// @Description List the application questions whose answers reach this course phase in prevData.applicationAnswers, with id, title and type. applicationCoursePhaseID is null when no Application phase passes its answers to this phase.
// @Tags course_phases
// @Produce json
// @Param uuid path string true "Course Phase UUID"
// @Success 200 {object} coursePhaseDTO.ExportedApplicationQuestions
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /course_phases/{uuid}/exported_application_questions [get]
func (s *CoursePhaseService) getExportedApplicationQuestions(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	exportedQuestions, err := s.GetExportedApplicationQuestions(c, id)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, exportedQuestions)
}
