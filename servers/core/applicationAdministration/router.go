package applicationAdministration

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prompt-edu/prompt-sdk/tracing"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/core/applicationAdministration/applicationDTO"
	"github.com/prompt-edu/prompt/servers/core/bodyLimit"
	"github.com/prompt-edu/prompt/servers/core/coursePhase/coursePhaseParticipation/coursePhaseParticipationDTO"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	log "github.com/sirupsen/logrus"
)

// RegisterRoutes mounts the application endpoints on the given router group.
// @Summary Application Endpoints
// @Description Endpoints for managing applications and application forms
// @Tags applications
// @Security BearerAuth
func RegisterRoutes(router *gin.RouterGroup, service *ApplicationService, authMiddleware func() gin.HandlerFunc, applicationMiddleware func() gin.HandlerFunc, checkCoursePhasePermission permissionValidation.PermissionCheck) {
	setupApplicationRouter(router, service, authMiddleware, applicationMiddleware, checkAccessControlByIDWrapper(checkCoursePhasePermission))
}

// initializes the handler func with CheckCoursePermissions
func checkAccessControlByIDWrapper(check permissionValidation.PermissionCheck) func(allowedRoles ...string) gin.HandlerFunc {
	return func(allowedRoles ...string) gin.HandlerFunc {
		return permissionValidation.CheckAccessControlByID(check, "coursePhaseID", allowedRoles...)
	}
}

func setupApplicationRouter(router *gin.RouterGroup, s *ApplicationService, authMiddleware func() gin.HandlerFunc, applicationMiddleware func() gin.HandlerFunc, permissionIDMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	application := router.Group("/applications", authMiddleware())

	// Application Form Endpoints
	application.GET("/:coursePhaseID/form", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getApplicationForm)
	application.PUT("/:coursePhaseID/form", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), bodyLimit.WithLimit(bodyLimit.LargeMaxBytes), s.updateApplicationForm)
	application.GET("/:coursePhaseID/score", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.getAdditionalScores)
	application.POST("/:coursePhaseID/score", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.uploadAdditionalScore)
	application.PUT("/:coursePhaseID/assessment", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.updateApplicationsStatus)

	application.POST("/:coursePhaseID", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.postApplicationManual)
	application.POST("/:coursePhaseID/import", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), bodyLimit.WithLimit(bodyLimit.LargeMaxBytes), s.postApplicationImport)
	application.DELETE("/:coursePhaseID", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.deleteApplications)
	application.GET("/:coursePhaseID/files/:fileId/download-url", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getApplicationFileDownloadURL)

	application.GET("/:coursePhaseID/:courseParticipationID", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getApplicationByCPID)
	application.PUT("/:coursePhaseID/:courseParticipationID/assessment", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer), s.updateApplicationAssessment)

	application.GET("/:coursePhaseID/participations", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getAllApplicationParticipations)
	application.GET("/:coursePhaseID/exported-answers", permissionIDMiddleware(permissionValidation.PromptAdmin, permissionValidation.CourseLecturer, permissionValidation.CourseEditor), s.getExportedApplicationAnswers)

	// Apply Endpoints - No Authentication needed
	apply := router.Group("/apply")
	apply.GET("", s.getAllOpenApplications)
	apply.GET("/:coursePhaseID", s.getApplicationFormWithCourseDetails)
	apply.POST("/:coursePhaseID", s.postApplicationExtern)
	apply.POST("/:coursePhaseID/files/presign", s.presignApplicationUploadExternal)
	apply.POST("/:coursePhaseID/files/complete", s.completeApplicationUploadExternal)

	applyAuthenticated := router.Group("/apply/authenticated", applicationMiddleware())
	applyAuthenticated.GET("/:coursePhaseID", s.getApplicationAuthenticated)
	applyAuthenticated.POST("/:coursePhaseID", s.postApplicationAuthenticated)
	applyAuthenticated.POST("/:coursePhaseID/files/presign", s.presignApplicationUploadAuthenticated)
	applyAuthenticated.POST("/:coursePhaseID/files/complete", s.completeApplicationUploadAuthenticated)
	applyAuthenticated.DELETE("/:coursePhaseID/files/:fileId", s.deleteApplicationFileAuthenticated)

}

// getApplicationForm godoc
// @Summary Get application form
// @Description Get the application form for a course phase
// @Tags applications
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} applicationDTO.Form
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/form [get]
func (s *ApplicationService) getApplicationForm(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	applicationForm, err := s.GetApplicationForm(c, coursePhaseId)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get application form"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, applicationForm)

}

// updateApplicationForm godoc
// @Summary Update application form
// @Description Update the application form for a course phase
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param updatedApplicationForm body applicationDTO.UpdateForm true "Updated application form"
// @Success 200 {object} map[string]string
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/form [put]
func (s *ApplicationService) updateApplicationForm(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var updatedApplicationForm applicationDTO.UpdateForm
	if err := c.BindJSON(&updatedApplicationForm); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.validateUpdateForm(c, coursePhaseId, updatedApplicationForm)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateApplicationForm(c, coursePhaseId, updatedApplicationForm)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not update application form"))
		tracing.SetRequestError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "application form updated"})
}

// getAllOpenApplications godoc
// @Summary Get all open applications
// @Description Get all open application phases
// @Tags applications
// @Produce json
// @Success 200 {array} applicationDTO.OpenApplication
// @Failure 500 {object} utils.ErrorResponse
// @Router /apply [get]
func (s *ApplicationService) getAllOpenApplications(c *gin.Context) {
	openApplications, err := s.GetOpenApplicationPhases(c)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get open applications"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, openApplications)
}

// getApplicationFormWithCourseDetails godoc
// @Summary Get application form with course details
// @Description Get the application form and course details for a course phase
// @Tags applications
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} applicationDTO.FormWithDetails
// @Failure 400 {object} utils.ErrorResponse
// @Failure 404 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /apply/{coursePhaseID} [get]
func (s *ApplicationService) getApplicationFormWithCourseDetails(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	applicationForm, err := s.GetApplicationFormWithDetails(c, coursePhaseId)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			sdkUtils.HandleError(c, http.StatusNotFound, errors.New("application not found"))
			return
		}
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get application form"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, applicationForm)
}

// getApplicationAuthenticated godoc
// @Summary Get authenticated application form
// @Description Get the application form for an authenticated user
// @Tags applications
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} applicationDTO.Application
// @Failure 400 {object} utils.ErrorResponse
// @Failure 401 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /apply/authenticated/{coursePhaseID} [get]
func (s *ApplicationService) getApplicationAuthenticated(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	importMode, err := s.IsImportModePhase(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get application form"))
		tracing.SetRequestError(c, err)
		return
	}
	if importMode {
		sdkUtils.HandleError(c, http.StatusNotFound, errors.New("application not available"))
		return
	}

	matriculationNumber := c.GetString("matriculationNumber")

	universityLogin := c.GetString("universityLogin")
	if universityLogin == "" {
		sdkUtils.HandleError(c, http.StatusUnauthorized, errors.New("no university login found"))
		return
	}

	firstName := c.GetString("firstName")
	lastName := c.GetString("lastName")
	userEmail := c.GetString("userEmail")

	applicationForm, err := s.GetApplicationAuthenticatedByMatriculationNumberAndUniversityLogin(c, coursePhaseID, matriculationNumber, universityLogin)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get application form"))
		tracing.SetRequestError(c, err)
		return
	}

	if applicationForm.Student != nil && userEmail != "" {
		storedEmail := applicationForm.Student.Email
		applicationForm.Student.Email = userEmail
		if firstName != "" && lastName != "" {
			applicationForm.Student.FirstName = firstName
			applicationForm.Student.LastName = lastName
		}
		if err := s.SyncStudentDetailsFromToken(c, *applicationForm.Student); err != nil {
			applicationForm.Student.Email = storedEmail
			log.Warn("could not sync student details from token: ", err)
		}
	}

	c.IndentedJSON(http.StatusOK, applicationForm)

}

// postApplicationManual godoc
// @Summary Manually post an application
// @Description Post an application for a student (manual, authenticated)
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param application body applicationDTO.PostApplication true "Application to post"
// @Success 201 {object} map[string]interface{}
// @Failure 400 {object} utils.ErrorResponse
// @Failure 405 {object} utils.ErrorResponse
// @Failure 409 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID} [post]
func (s *ApplicationService) postApplicationManual(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	var application applicationDTO.PostApplication
	if err := c.BindJSON(&application); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.validateApplicationManualAdd(c, coursePhaseId, application)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationID, err := s.PostApplicationAuthenticatedStudent(c, coursePhaseId, anyUploaderInPhase(), application)
	if err != nil {
		if errors.Is(err, ErrAlreadyApplied) {
			sdkUtils.HandleError(c, http.StatusMethodNotAllowed, errors.New("already applied"))
			return
		} else if errors.Is(err, ErrFileNotInApplication) {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
			return
		} else if errors.Is(err, ErrEmailAlreadyInUse) {
			sdkUtils.HandleError(c, http.StatusConflict, errors.New("email already in use"))
			return
		}

		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not post application"))
		tracing.SetRequestError(c, err)
		return
	}

	confirmationMailSent, err := s.mailer.SendApplicationConfirmationMail(c, coursePhaseId, courseParticipationID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not send confirmation mail"))
		tracing.SetRequestError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "application posted", "confirmationMailSent": confirmationMailSent})
}

// postApplicationExtern godoc
// @Summary Post an application (external)
// @Description Post an application for a student (external, unauthenticated)
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param application body applicationDTO.PostApplication true "Application to post"
// @Success 201 {object} map[string]interface{}
// @Failure 400 {object} utils.ErrorResponse
// @Failure 405 {object} utils.ErrorResponse
// @Failure 409 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /apply/{coursePhaseID} [post]
func (s *ApplicationService) postApplicationExtern(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var application applicationDTO.PostApplication
	if err := c.BindJSON(&application); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.validateApplication(c, coursePhaseId, application, false)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationID, err := s.PostApplicationExtern(c, coursePhaseId, application)
	if err != nil {
		if errors.Is(err, ErrAlreadyApplied) {
			sdkUtils.HandleError(c, http.StatusMethodNotAllowed, errors.New("already applied"))
			return
		} else if errors.Is(err, ErrStudentDetailsDoNotMatch) {
			sdkUtils.HandleError(c, http.StatusConflict, errors.New("student exists but details do not match"))
			return
		} else if errors.Is(err, ErrFileNotInApplication) {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
			return
		}

		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not post application"))
		tracing.SetRequestError(c, err)
		return
	}

	confirmationMailSent, err := s.mailer.SendApplicationConfirmationMail(c, coursePhaseId, courseParticipationID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not send confirmation mail"))
		tracing.SetRequestError(c, err)
		return
	}

	// return if mailing is configured.
	c.JSON(http.StatusCreated, gin.H{"message": "application posted", "confirmationMailSent": confirmationMailSent})
}

// postApplicationAuthenticated godoc
// @Summary Post an application (authenticated)
// @Description Post an application for a student (authenticated)
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param application body applicationDTO.PostApplication true "Application to post"
// @Success 201 {object} map[string]interface{}
// @Failure 400 {object} utils.ErrorResponse
// @Failure 401 {object} utils.ErrorResponse
// @Failure 409 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /apply/authenticated/{coursePhaseID} [post]
func (s *ApplicationService) postApplicationAuthenticated(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	userEmail := c.GetString("userEmail")
	matriculationNumber := c.GetString("matriculationNumber")
	universityLogin := c.GetString("universityLogin")
	firstName := c.GetString("firstName")
	lastName := c.GetString("lastName")
	userID, ok := getUserID(c)
	if !ok {
		sdkUtils.HandleError(c, http.StatusUnauthorized, errors.New("no user id found"))
		return
	}
	if userEmail == "" {
		sdkUtils.HandleError(c, http.StatusUnauthorized, errors.New("no user email found"))
		return
	}

	var application applicationDTO.PostApplication
	if err := c.BindJSON(&application); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.validateApplication(c, coursePhaseId, application, true)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if application.Student.MatriculationNumber != matriculationNumber ||
		application.Student.UniversityLogin != universityLogin {
		sdkUtils.HandleError(c, http.StatusUnauthorized, errors.New("credentials do not match payload"))
		return
	}

	userUUID, err := uuid.Parse(userID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusUnauthorized, err)
		return
	}
	if err := s.ValidateProfilePictureRequirement(c, coursePhaseId, userUUID); err != nil {
		if errors.Is(err, ErrProfilePictureRequired) {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
			return
		}
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not check the profile picture"))
		tracing.SetRequestError(c, err)
		return
	}
	if err := s.SyncProfilePictureUniversityLogin(c, userUUID, universityLogin); err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not link the profile picture"))
		tracing.SetRequestError(c, err)
		return
	}

	application.Student.Email = userEmail
	if firstName != "" && lastName != "" {
		application.Student.FirstName = firstName
		application.Student.LastName = lastName
	}

	courseParticipationID, err := s.PostApplicationAuthenticatedStudent(c, coursePhaseId, uploadedBy(userID), application)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyInUse) {
			sdkUtils.HandleError(c, http.StatusConflict, errors.New("email already in use"))
			return
		} else if errors.Is(err, ErrFileNotInApplication) {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
			return
		}
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not post application"))
		tracing.SetRequestError(c, err)
		return
	}

	confirmationMailSent, err := s.mailer.SendApplicationConfirmationMail(c, coursePhaseId, courseParticipationID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not send confirmation mail"))
		tracing.SetRequestError(c, err)
		return
	}

	// return if mailing is configured.
	c.JSON(http.StatusCreated, gin.H{"message": "application posted", "confirmationMailSent": confirmationMailSent})
}

// getApplicationByCPID godoc
// @Summary Get application by course phase and participation ID
// @Description Get an application by course phase ID and course participation ID
// @Tags applications
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param courseParticipationID path string true "Course Participation UUID"
// @Success 200 {object} applicationDTO.Application
// @Failure 400 {object} utils.ErrorResponse
// @Failure 404 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/{courseParticipationID} [get]
func (s *ApplicationService) getApplicationByCPID(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationID, err := uuid.Parse(c.Param("courseParticipationID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	application, err := s.GetApplicationByCPID(c, coursePhaseId, courseParticipationID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			sdkUtils.HandleError(c, http.StatusNotFound, errors.New("application not found"))
			return
		}
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get application"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, application)
}

// getAllApplicationParticipations godoc
// @Summary Get all application participations
// @Description Get all participations for a course phase
// @Tags applications
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {array} applicationDTO.ApplicationParticipation
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/participations [get]
func (s *ApplicationService) getAllApplicationParticipations(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	applications, err := s.GetAllApplicationParticipations(c, coursePhaseId)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get applications"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, applications)
}

// getExportedApplicationAnswers godoc
// @Summary Get exported application answers
// @Description Get the answers to exported application questions (accessible for other phases) for all participants of a course phase
// @Tags applications
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} applicationDTO.ExportedApplicationAnswersResponse
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/exported-answers [get]
func (s *ApplicationService) getExportedApplicationAnswers(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	exportedAnswers, err := s.GetExportedApplicationAnswers(c, coursePhaseId)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get exported application answers"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, exportedAnswers)
}

// updateApplicationAssessment godoc
// @Summary Update application assessment
// @Description Update the assessment for an application
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param courseParticipationID path string true "Course Participation UUID"
// @Param assessment body applicationDTO.PutAssessment true "Assessment to update"
// @Success 200 {object} map[string]string
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/{courseParticipationID}/assessment [put]
func (s *ApplicationService) updateApplicationAssessment(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationId, err := uuid.Parse(c.Param("courseParticipationID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var assessment applicationDTO.PutAssessment
	if err := c.BindJSON(&assessment); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.validateUpdateAssessment(c, coursePhaseId, courseParticipationId, assessment)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UpdateApplicationAssessment(c, coursePhaseId, courseParticipationId, assessment)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not update application assessment"))
		tracing.SetRequestError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "application assessment updated"})
}

// uploadAdditionalScore godoc
// @Summary Upload additional score
// @Description Upload an additional score for a course phase
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param additionalScore body applicationDTO.AdditionalScoreUpload true "Additional score to upload"
// @Success 200 {object} map[string]string
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/score [post]
func (s *ApplicationService) uploadAdditionalScore(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var additionalScore applicationDTO.AdditionalScoreUpload
	if err := c.BindJSON(&additionalScore); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = validateAdditionalScore(additionalScore)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.UploadAdditionalScore(c, coursePhaseId, additionalScore)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not upload additional score"))
		tracing.SetRequestError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "additional score uploaded"})
}

// getAdditionalScores godoc
// @Summary Get additional scores
// @Description Get additional scores for a course phase
// @Tags applications
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {array} applicationDTO.AdditionalScore
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/score [get]
func (s *ApplicationService) getAdditionalScores(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	additionalScore, err := s.GetAdditionalScores(c, coursePhaseId)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not get additional score"))
		tracing.SetRequestError(c, err)
		return
	}

	c.IndentedJSON(http.StatusOK, additionalScore)
}

// updateApplicationsStatus godoc
// @Summary Update applications status
// @Description Batch update the status of multiple applications
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param status body coursePhaseParticipationDTO.UpdateCoursePhaseParticipationStatus true "Status update"
// @Success 200 {object} map[string]string
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/assessment [put]
func (s *ApplicationService) updateApplicationsStatus(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var status coursePhaseParticipationDTO.UpdateCoursePhaseParticipationStatus
	if err := c.BindJSON(&status); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	participationIDs, err := s.participations.BatchUpdatePassStatus(c, coursePhaseId, status.CourseParticipationIDs, status.PassStatus)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not update application status"))
		tracing.SetRequestError(c, err)
		return
	}
	log.Info("Updated ", len(participationIDs), " participations")

	c.JSON(http.StatusOK, gin.H{"message": "application status updated"})
}

// deleteApplications godoc
// @Summary Delete applications
// @Description Delete applications for a course phase
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param courseParticipationIDs body []string true "Course Participation UUIDs to delete"
// @Success 200 {object} map[string]string
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID} [delete]
func (s *ApplicationService) deleteApplications(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var courseParticipationIDs []uuid.UUID
	if err := c.BindJSON(&courseParticipationIDs); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.DeleteApplications(c, coursePhaseId, courseParticipationIDs)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not delete applications"))
		tracing.SetRequestError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "applications deleted"})
}

// postApplicationImport godoc
// @Summary Import applications from CSV
// @Description Batch import students into an import-mode application phase
// @Tags applications
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param import body applicationDTO.ImportApplicationRequest true "Students to import"
// @Success 201 {object} applicationDTO.ImportResult
// @Failure 400 {object} utils.ErrorResponse
// @Failure 409 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /applications/{coursePhaseID}/import [post]
func (s *ApplicationService) postApplicationImport(c *gin.Context) {
	coursePhaseId, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var req applicationDTO.ImportApplicationRequest
	if err := c.BindJSON(&req); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.validateApplicationImport(c, coursePhaseId, req)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	result, err := s.PostApplicationImport(c, coursePhaseId, req)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyInUse) {
			sdkUtils.HandleError(c, http.StatusConflict, errors.New("email already in use"))
			return
		}
		if errors.Is(err, ErrImportAnswerTooLong) {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
			return
		}
		if errors.Is(err, ErrUniversityLoginConflict) {
			sdkUtils.HandleError(c, http.StatusConflict, err)
			// The response names the login so the importer can fix the row. The log does not.
			tracing.SetRequestError(c, ErrUniversityLoginConflict)
			return
		}
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("could not import applications"))
		tracing.SetRequestError(c, err)
		return
	}

	c.JSON(http.StatusCreated, result)
}
