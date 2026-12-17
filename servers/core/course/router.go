package course

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/tracing"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/core/course/courseDTO"
	"github.com/prompt-edu/prompt/servers/core/coursePhase"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	"github.com/prompt-edu/prompt/servers/core/utils"
	log "github.com/sirupsen/logrus"
)

// Id Middleware for all routes with a course id
// Role middleware for all without id -> possible additional filtering in subroutes required
// RegisterRoutes mounts the course endpoints on the given router group.
// @Summary Course Endpoints
// @Description Endpoints for managing courses and course graphs
// @Tags courses
// @Security BearerAuth
func RegisterRoutes(router *gin.RouterGroup, service *CourseService, authMiddleware func() gin.HandlerFunc, checkCoursePermission permissionValidation.PermissionCheck) {
	setupCourseRouter(router, service, authMiddleware, permissionValidation.CheckAccessControlByRole, checkAccessControlByIDWrapper(checkCoursePermission))
}

// initializes the handler func with CheckCoursePermissions
func checkAccessControlByIDWrapper(check permissionValidation.PermissionCheck) func(allowedRoles ...string) gin.HandlerFunc {
	return func(allowedRoles ...string) gin.HandlerFunc {
		return permissionValidation.CheckAccessControlByID(check, "uuid", allowedRoles...)
	}
}

func setupCourseRouter(router *gin.RouterGroup, s *CourseService, authMiddleware func() gin.HandlerFunc, permissionRoleMiddleware, permissionIDMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	course := router.Group("/courses", authMiddleware())
	// The management console loads the list for every user; an Org Admin finds the org's courses in it.
	course.GET("/", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor, permissionValidation.CourseStudent, permissionValidation.OrgAdmin, permissionValidation.OrgMember), s.getAllCourses)
	course.GET("/:uuid", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getCourseByID)
	// Org Admins and Members create courses in their org; the handler checks the org.
	course.POST("/", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer, permissionValidation.OrgAdmin, permissionValidation.OrgMember), s.createCourse)
	course.PUT("/:uuid/phase_graph", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.updateCoursePhaseOrder)
	course.GET("/:uuid/phase_graph", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.getCoursePhaseGraph)
	course.GET("/:uuid/participation_data_graph", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.getParticipationDataGraph)
	course.PUT("/:uuid/participation_data_graph", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.updateParticipationDataGraph)
	course.GET("/:uuid/phase_data_graph", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.getPhaseDataGraph)
	course.PUT("/:uuid/phase_data_graph", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.updatePhaseDataGraph)

	course.PUT("/:uuid/archive", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.archiveCourse)

	course.PUT("/:uuid", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.updateCourseData)
	course.PUT("/:uuid/org", audit.Describe("Assigned a course to an org"), permissionIDMiddleware(permissionValidation.PromptAdmin), s.updateCourseOrg)
	course.GET("/self", s.getOwnCourses)

	course.PUT("/:uuid/template", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.updateCourseTemplateStatus)
	course.GET("/:uuid/template", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.checkCourseTemplateStatus)

	course.GET("/template", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.OrgAdmin, permissionValidation.OrgMember), s.getTemplateCourses)

	course.GET("/check-name", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer, permissionValidation.OrgAdmin, permissionValidation.OrgMember), s.checkCourseNameAvailability)

	course.DELETE("/:uuid", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.deleteCourse)
}

// getOwnCourses godoc
// @Summary Get own courses
// @Description Get the course IDs for the current user
// @Tags courses
// @Produce json
// @Success 200 {array} uuid.UUID
// @Router /courses/self [get]
func (s *CourseService) getOwnCourses(c *gin.Context) {
	matriculationNumber := c.GetString("matriculationNumber")
	universityLogin := c.GetString("universityLogin")

	if matriculationNumber == "" || universityLogin == "" {
		// we need to ensure that it is still usable if you do not have a matriculation number or university login
		// i.e. prompt admins might not have a student role
		log.Debug("no matriculation number or university login found")
		c.IndentedJSON(http.StatusOK, []uuid.UUID{})
		return
	}

	courseIDs, err := s.GetOwnCourseIDs(c, matriculationNumber, universityLogin)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, courseIDs)
}

// getAllCourses godoc
// @Summary Get all courses
// @Description Get all courses accessible to the user
// @Tags courses
// @Produce json
// @Success 200 {array} courseDTO.CourseWithPhases
// @Failure 403 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/ [get]
func (s *CourseService) getAllCourses(c *gin.Context) {
	rolesVal, exists := c.Get("userRoles")
	if !exists {
		sdkUtils.HandleError(c, http.StatusForbidden, errors.New("missing user roles"))
		return
	}

	userRoles := rolesVal.(map[string]bool)

	courses, err := s.GetAllCourses(c, userRoles, c.GetTime(keycloakTokenVerifier.CtxTokenIssuedAt))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, courses)
}

// getCourseByID godoc
// @Summary Get course by ID
// @Description Get a course by UUID
// @Tags courses
// @Produce json
// @Param uuid path string true "Course UUID"
// @Success 200 {object} courseDTO.CourseWithPhases
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid} [get]
func (s *CourseService) getCourseByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	course, err := s.GetCourseByID(c, id)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to get course"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, course)
}

// createCourse godoc
// @Summary Create a course
// @Description Create a new course
// @Tags courses
// @Accept json
// @Produce json
// @Param newCourse body courseDTO.CreateCourse true "Course to create"
// @Success 201 {object} courseDTO.Course
// @Failure 400 {object} utils.ErrorResponse
// @Failure 409 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/ [post]
func (s *CourseService) createCourse(c *gin.Context) {
	userID := c.GetString("userID")

	var newCourse courseDTO.CreateCourse
	if err := c.BindJSON(&newCourse); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if err := validateCreateCourse(newCourse); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	// Only the global roles create ungrouped courses; the org roles create courses in their org.
	userRoles, _ := c.Get("userRoles")
	roles, _ := userRoles.(map[string]bool)
	if !AuthorizeNewCourseOrg(c, s.queries, newCourse.OrgID, roles[permissionValidation.PromptAdmin] || roles[permissionValidation.PromptLecturer]) {
		return
	}

	course, err := s.CreateCourse(c, newCourse, userID)
	if err != nil {
		if errors.Is(err, ErrDuplicateCourseIdentifier) {
			sdkUtils.HandleError(c, http.StatusConflict, err)
			return
		}
		if errors.Is(err, ErrUnknownOrg) {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
			return
		}
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to create course"))
		tracing.SetRequestError(c, err)
		return
	}
	c.IndentedJSON(http.StatusCreated, course)
}

// AuthorizeNewCourseOrg checks the org a new course goes into and answers 403 when the caller may not
// create the course there. In an org, the caller needs its Admin or Member role, unless they are a
// PROMPT admin; the check ignores the roles of a deleted org with the same slug. Without an org,
// ungroupedAllowed decides.
func AuthorizeNewCourseOrg(c *gin.Context, queries db.Queries, orgID *uuid.UUID, ungroupedAllowed bool) bool {
	if orgID == nil {
		if !ungroupedAllowed {
			sdkUtils.HandleError(c, http.StatusForbidden, errors.New("choose an org for the course"))
		}
		return ungroupedAllowed
	}

	allowed, err := permissionValidation.NewValidationService(queries).CheckOrgPermission(c, *orgID, permissionValidation.PromptAdmin, permissionValidation.OrgAdmin, permissionValidation.OrgMember)
	if err != nil {
		log.Error("failed to check the org of a new course: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to check the org"))
		return false
	}
	if !allowed {
		sdkUtils.HandleError(c, http.StatusForbidden, errors.New("you cannot create courses in this org"))
	}
	return allowed
}

// updateCourseOrg godoc
// @Summary Assign a course to an org
// @Description Assign the course to an org, or remove it from its org with a null orgID. Only PROMPT admins can do this, so nobody claims a course for their org. The Admins of a course's org are Lecturer-equivalent on it.
// @Tags courses
// @Accept json
// @Param uuid path string true "Course UUID"
// @Param body body courseDTO.UpdateCourseOrg true "The org, or null"
// @Success 204
// @Failure 400 {object} utils.ErrorResponse
// @Failure 403 {object} utils.ErrorResponse
// @Failure 404 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Security BearerAuth
// @Router /courses/{uuid}/org [put]
func (s *CourseService) updateCourseOrg(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var input courseDTO.UpdateCourseOrg
	if err := c.ShouldBindJSON(&input); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	updated, err := s.UpdateCourseOrg(c, courseID, input.OrgID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		sdkUtils.HandleError(c, http.StatusNotFound, errors.New("course not found"))
		return
	case errors.Is(err, ErrUnknownOrg):
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	case err != nil:
		log.Error("failed to update the org of a course: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to update the org of the course"))
		return
	}

	previousOrgID := courseDTO.OrgIDFromDBModel(updated.PreviousOrgID)
	if (previousOrgID == nil && input.OrgID == nil) || (previousOrgID != nil && input.OrgID != nil && *previousOrgID == *input.OrgID) {
		// The course already belonged to the org, so nothing changed.
		audit.Suppress(c)
	} else {
		recordCourseOrgAudit(c, courseID, updated.Name, input.OrgID, previousOrgID)
	}
	c.Status(http.StatusNoContent)
}

// recordCourseOrgAudit names the course and its org after and before the change; orgID is nil when
// the course left its org, previousOrgID when it joined one.
func recordCourseOrgAudit(c *gin.Context, courseID uuid.UUID, courseName string, orgID, previousOrgID *uuid.UUID) {
	metadata := map[string]any{}
	if orgID != nil {
		metadata["orgID"] = orgID.String()
	}
	if previousOrgID != nil {
		metadata["previousOrgID"] = previousOrgID.String()
	}
	audit.Record(c, audit.Event{EntityType: "course", EntityID: courseID.String(), EntityName: courseName, CourseID: courseID.String(), Metadata: metadata})
}

// checkCourseNameAvailability godoc
// @Summary Check course name availability
// @Description Check if a course name is already taken for a given semester tag
// @Tags courses
// @Produce json
// @Param name query string true "Course name"
// @Param semesterTag query string true "Semester tag"
// @Success 200 {object} map[string]bool
// @Failure 400 {object} utils.ErrorResponse
// @Failure 403 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/check-name [get]
func (s *CourseService) checkCourseNameAvailability(c *gin.Context) {
	name := c.Query("name")
	semesterTag := c.Query("semesterTag")
	if name == "" || semesterTag == "" {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("name and semesterTag are required"))
		return
	}

	// An org role admits the caller only for a live org: the roles of a deleted or recreated org grant nothing
	userRoles, _ := c.Value(keycloakTokenVerifier.CtxUserRoles).(map[string]bool)
	if !userRoles[permissionValidation.PromptAdmin] && !userRoles[permissionValidation.PromptLecturer] {
		ownOrgs, err := permissionValidation.OwnOrgs(c, s.queries, userRoles, c.GetTime(keycloakTokenVerifier.CtxTokenIssuedAt))
		if err != nil {
			log.Error(err)
			sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to check course name availability"))
			return
		}
		if len(ownOrgs) == 0 {
			sdkUtils.HandleError(c, http.StatusForbidden, errors.New("access denied"))
			return
		}
	}

	exists, err := s.CheckCourseNameExists(c, name, semesterTag)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to check course name availability"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, gin.H{"exists": exists})
}

// getCoursePhaseGraph godoc
// @Summary Get course phase graph
// @Description Get the phase graph for a course
// @Tags courses
// @Produce json
// @Param uuid path string true "Course UUID"
// @Success 200 {array} courseDTO.CoursePhaseGraph
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/phase_graph [get]
func (s *CourseService) getCoursePhaseGraph(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	graph, err := s.GetCoursePhaseGraph(c, courseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, graph)
}

// getParticipationDataGraph godoc
// @Summary Get participation data graph
// @Description Get the participation data graph for a course
// @Tags courses
// @Produce json
// @Param uuid path string true "Course UUID"
// @Success 200 {array} courseDTO.MetaDataGraphItem
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/participation_data_graph [get]
func (s *CourseService) getParticipationDataGraph(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	graph, err := s.GetParticipationDataGraph(c, courseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, graph)
}

// getPhaseDataGraph godoc
// @Summary Get phase data graph
// @Description Get the phase data graph for a course
// @Tags courses
// @Produce json
// @Param uuid path string true "Course UUID"
// @Success 200 {array} courseDTO.MetaDataGraphItem
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/phase_data_graph [get]
func (s *CourseService) getPhaseDataGraph(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	graph, err := s.GetPhaseDataGraph(c, courseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, graph)
}

// updateCoursePhaseOrder godoc
// @Summary Update course phase order
// @Description Update the phase order for a course
// @Tags courses
// @Accept json
// @Produce json
// @Param uuid path string true "Course UUID"
// @Param graphUpdate body courseDTO.UpdateCoursePhaseGraph true "Phase graph update"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/phase_graph [put]
func (s *CourseService) updateCoursePhaseOrder(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var graphUpdate courseDTO.UpdateCoursePhaseGraph
	if err := c.BindJSON(&graphUpdate); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateCoursePhaseOrder(c, courseID, graphUpdate)
	if errors.Is(err, ErrPhaseNotInCourse) {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to update course phase order"))
		tracing.SetRequestError(c, err)
		return
	}

	c.Status(http.StatusOK)
}

// updateParticipationDataGraph godoc
// @Summary Update participation data graph
// @Description Update the participation data graph for a course
// @Tags courses
// @Accept json
// @Produce json
// @Param uuid path string true "Course UUID"
// @Param newGraph body []courseDTO.MetaDataGraphItem true "Participation data graph update"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/participation_data_graph [put]
func (s *CourseService) updateParticipationDataGraph(c *gin.Context) {
	newGraph, courseID, err := s.parseAndValidateMetaDataGraph(c)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateParticipationDataGraph(c, courseID, newGraph)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to update meta data order"))
		tracing.SetRequestError(c, err)
		return
	}

	c.Status(http.StatusOK)
}

// updatePhaseDataGraph godoc
// @Summary Update phase data graph
// @Description Update the phase data graph for a course
// @Tags courses
// @Accept json
// @Produce json
// @Param uuid path string true "Course UUID"
// @Param newGraph body []courseDTO.MetaDataGraphItem true "Phase data graph update"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/phase_data_graph [put]
func (s *CourseService) updatePhaseDataGraph(c *gin.Context) {
	newGraph, courseID, err := s.parseAndValidateMetaDataGraph(c)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdatePhaseDataGraph(c, courseID, newGraph)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to update meta data order"))
		tracing.SetRequestError(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (s *CourseService) parseAndValidateMetaDataGraph(c *gin.Context) ([]courseDTO.MetaDataGraphItem, uuid.UUID, error) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		return nil, uuid.UUID{}, err
	}

	var newGraph []courseDTO.MetaDataGraphItem
	if err := c.BindJSON(&newGraph); err != nil {
		return nil, uuid.UUID{}, err
	}

	if err := s.validateMetaDataGraph(c, courseID, newGraph); err != nil {
		return nil, uuid.UUID{}, err
	}

	return newGraph, courseID, nil
}

// archiveCourse godoc
// @Summary Archive or unarchive a course
// @Description Set archived=true (with archived_on=NOW()) or archived=false (with archived_on=NULL)
// @Tags courses
// @Accept json
// @Produce json
// @Param uuid path string true "Course UUID"
// @Param update body courseDTO.CourseArchiveStatus true "Archive status update"
// @Success 200 {object} courseDTO.Course "Updated course"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/archive [put]
func (s *CourseService) archiveCourse(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var update courseDTO.CourseArchiveStatus
	if err := c.BindJSON(&update); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	updatedCourse, err := s.UpdateCourseArchiveStatus(c, courseID, update.Archived)
	if err != nil {
		utils.RespondWithDBError(c, err)
		return
	}

	c.JSON(http.StatusOK, updatedCourse)
}

// updateCourseData godoc
// @Summary Update course data
// @Description Update the data for a course
// @Tags courses
// @Accept json
// @Produce json
// @Param uuid path string true "Course UUID"
// @Param update body courseDTO.UpdateCourseData true "Course data update"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid} [put]
func (s *CourseService) updateCourseData(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var update courseDTO.UpdateCourseData
	if err := c.BindJSON(&update); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = validateUpdateCourseData(update)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateCourseData(c, courseID, update)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to update course data"))
		tracing.SetRequestError(c, err)
		return
	}

	c.Status(http.StatusOK)
}

// deleteCourse godoc
// @Summary Delete a course
// @Description Delete a course by UUID
// @Tags courses
// @Produce json
// @Param uuid path string true "Course UUID"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 404 {object} utils.ErrorResponse
// @Failure 409 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Failure 502 {object} utils.ErrorResponse
// @Router /courses/{uuid} [delete]
func (s *CourseService) deleteCourse(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.DeleteCourse(c, c.GetHeader("Authorization"), courseID)
	if errors.Is(err, pgx.ErrNoRows) {
		sdkUtils.HandleError(c, http.StatusNotFound, errors.New("course not found"))
		return
	}
	if errors.Is(err, ErrCourseChangedDuringDeletion) {
		sdkUtils.HandleError(c, http.StatusConflict, err)
		return
	}
	if errors.Is(err, coursePhase.ErrModuleDeletionFailed) {
		sdkUtils.HandleError(c, http.StatusBadGateway, errors.New("failed to delete the course phase data held by the phase modules"))
		tracing.SetRequestError(c, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to delete course"))
		tracing.SetRequestError(c, err)
		return
	}

	c.Status(http.StatusOK)
}

// updateCourseTemplateStatus godoc
// @Summary Update course template status
// @Description Update whether a course is marked as a template
// @Tags courses
// @Accept json
// @Produce json
// @Param uuid path string true "Course UUID"
// @Param update body courseDTO.CourseTemplateStatus true "Template status update"
// @Success 200 {string} string "OK"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/template [put]
func (s *CourseService) updateCourseTemplateStatus(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var update courseDTO.CourseTemplateStatus
	if err := c.BindJSON(&update); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateCourseTemplateStatus(c, courseID, update.IsTemplate)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to update course template status"))
		tracing.SetRequestError(c, err)
		return
	}

	c.Status(http.StatusOK)
}

// getTemplateCourses godoc
// @Summary Get template courses
// @Description Get all courses marked as templates accessible to the user
// @Tags courses
// @Produce json
// @Success 200 {array} courseDTO.Course
// @Failure 403 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/template [get]
func (s *CourseService) getTemplateCourses(c *gin.Context) {
	rolesVal, exists := c.Get("userRoles")
	if !exists {
		sdkUtils.HandleError(c, http.StatusForbidden, errors.New("missing user roles"))
		return
	}

	userRoles := rolesVal.(map[string]bool)

	courses, err := s.GetTemplateCourses(c, userRoles, c.GetTime(keycloakTokenVerifier.CtxTokenIssuedAt))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, courses)
}

// checkCourseTemplateStatus godoc
// @Summary Check course template status
// @Description Get the template status of a course
// @Tags courses
// @Produce json
// @Param uuid path string true "Course UUID"
// @Success 200 {object} courseDTO.CourseTemplateStatus
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /courses/{uuid}/template [get]
func (s *CourseService) checkCourseTemplateStatus(c *gin.Context) {
	courseID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	isTemplate, err := s.CheckCourseTemplateStatus(c, courseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to check if course is template"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, courseDTO.CourseTemplateStatus{
		IsTemplate: isTemplate,
	})
}
