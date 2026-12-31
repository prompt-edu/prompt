package evaluations

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentType"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations/evaluationCompletion"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations/evaluationDTO"
	log "github.com/sirupsen/logrus"
)

// RegisterRoutes sets up evaluation endpoints.
// @Summary Evaluation Endpoints
// @Description Manage evaluations for course participations.
// @Tags evaluations
// @Security BearerAuth
func RegisterRoutes(routerGroup *gin.RouterGroup, service *EvaluationService, authMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	evaluationRouter := routerGroup.Group("/evaluation")

	// Admin/Lecturer/Editor endpoints - overview of all evaluations
	evaluationRouter.GET("", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getAllEvaluationsByPhase)
	evaluationRouter.GET("/self/:courseParticipationID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getSelfEvaluationsForParticipantInPhase)
	evaluationRouter.GET("/peer/:courseParticipationID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getPeerEvaluationsForParticipantInPhase)
	evaluationRouter.GET("/tutor/:courseParticipationID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getEvaluationsForTutorInPhase)
	evaluationRouter.GET("/tutor/:courseParticipationID/results", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getTutorEvaluationResults)

	// Student endpoints - access to own evaluations only
	evaluationRouter.GET("/my-evaluations", authMiddleware(promptSDK.CourseStudent), service.getMyEvaluations)
	evaluationRouter.GET("/my-results", authMiddleware(promptSDK.CourseStudent), service.getMyEvaluationResults)
	// The evaluation form posts on every field change, so auditing this route would
	// bury the log and start dropping events. Completion transitions are audited instead.
	evaluationRouter.POST("", audit.Skip(), authMiddleware(promptSDK.CourseStudent), service.createOrUpdateEvaluation)
	evaluationRouter.DELETE("/:evaluationID", authMiddleware(promptSDK.CourseStudent), service.deleteEvaluation)

	// Tutor endpoint - the anonymized tutor evaluation results about the caller
	evaluationRouter.GET("/my-tutor-results", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), service.getMyTutorEvaluationResults)
}

// getAllEvaluationsByPhase godoc
// @Summary List evaluations by course phase
// @Description List evaluations for a course phase.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {array} evaluationDTO.Evaluation
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation [get]
func (s *EvaluationService) getAllEvaluationsByPhase(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	evaluations, err := s.GetEvaluationsByPhase(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, evaluations)
}

// getEvaluationsForTutorInPhase godoc
// @Summary List evaluations for tutor in phase
// @Description List evaluations for a tutor in a course phase.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Tutor course participation ID"
// @Success 200 {array} evaluationDTO.Evaluation
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/tutor/{courseParticipationID} [get]
func (s *EvaluationService) getEvaluationsForTutorInPhase(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	tutorID, err := uuid.Parse(c.Param("courseParticipationID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	evaluations, err := s.GetEvaluationsForTutorInPhase(c, tutorID, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, evaluations)
}

// getTutorEvaluationResults godoc
// @Summary Get anonymized tutor evaluation results
// @Description Get the same anonymized results of the submitted tutor evaluations written about a tutor that the tutor sees about themselves: averages per competency rated by at least two students, the number of evaluators, and the positive or negative feedback texts without authors once at least two students wrote feedback of that type. Lecturers export these, so the files they pass on do not reveal who rated what.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Tutor course participation ID"
// @Success 200 {object} evaluationDTO.TutorEvaluationResults
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/tutor/{courseParticipationID}/results [get]
func (s *EvaluationService) getTutorEvaluationResults(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	tutorID, err := uuid.Parse(c.Param("courseParticipationID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	results, err := s.GetTutorEvaluationResults(c, coursePhaseID, tutorID)
	if err != nil {
		log.WithError(err).Error("could not get tutor evaluation results")
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, results)
}

// getSelfEvaluationsForParticipantInPhase godoc
// @Summary List self evaluations for participant in phase
// @Description List self evaluations for a course participation in a course phase.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Course participation ID"
// @Success 200 {array} evaluationDTO.Evaluation
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/self/{courseParticipationID} [get]
func (s *EvaluationService) getSelfEvaluationsForParticipantInPhase(c *gin.Context) {
	s.getEvaluationsForParticipantInPhaseByType(c, assessmentType.Self)
}

// getPeerEvaluationsForParticipantInPhase godoc
// @Summary List peer evaluations for participant in phase
// @Description List peer evaluations for a course participation in a course phase.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Course participation ID"
// @Success 200 {array} evaluationDTO.Evaluation
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/peer/{courseParticipationID} [get]
func (s *EvaluationService) getPeerEvaluationsForParticipantInPhase(c *gin.Context) {
	s.getEvaluationsForParticipantInPhaseByType(c, assessmentType.Peer)
}

func (s *EvaluationService) getEvaluationsForParticipantInPhaseByType(c *gin.Context, evalType assessmentType.AssessmentType) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	courseParticipationID, err := uuid.Parse(c.Param("courseParticipationID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	evaluations, err := s.GetEvaluationsForParticipantInPhaseByType(c, courseParticipationID, coursePhaseID, evalType)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, evaluations)
}

// getMyEvaluations godoc
// @Summary List my evaluations
// @Description List evaluations authored by the current student.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {array} evaluationDTO.Evaluation
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/my-evaluations [get]
func (s *EvaluationService) getMyEvaluations(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationID, err := keycloakTokenVerifier.GetUserCourseParticipationID(c)
	if err != nil {
		sdkUtils.HandleError(c, keycloakTokenVerifier.GetUserCourseParticipationIDErrorStatus(err), err)
		return
	}

	evaluations, err := s.GetEvaluationsForAuthorInPhase(c, courseParticipationID, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, evaluations)
}

// getMyEvaluationResults godoc
// @Summary Get own evaluation results
// @Description Get released evaluation results for the current student. Only served on phases where the assessment is disabled; assessment-enabled phases expose results through the assessment report instead.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {object} evaluationDTO.StudentEvaluationResults
// @Success 204 {string} string "No Content"
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/my-results [get]
func (s *EvaluationService) getMyEvaluationResults(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	config, err := s.coursePhaseConfig.GetStoredCoursePhaseConfig(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	if config.AssessmentEnabled || !config.ResultsReleased {
		c.Status(http.StatusNoContent)
		return
	}

	courseParticipationID, err := keycloakTokenVerifier.GetUserCourseParticipationID(c)
	if err != nil {
		sdkUtils.HandleError(c, keycloakTokenVerifier.GetUserCourseParticipationIDErrorStatus(err), err)
		return
	}

	results, err := s.GetStudentEvaluationResults(c, coursePhaseID, courseParticipationID, config)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, results)
}

// createOrUpdateEvaluation godoc
// @Summary Create or update evaluation
// @Description Create or update an evaluation for the current student.
// @Tags evaluations
// @Accept json
// @Param coursePhaseID path string true "Course phase ID"
// @Param evaluation body evaluationDTO.CreateOrUpdateEvaluationRequest true "Evaluation payload"
// @Success 201 {string} string "Created"
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation [post]
func (s *EvaluationService) createOrUpdateEvaluation(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var request evaluationDTO.CreateOrUpdateEvaluationRequest
	if err := c.BindJSON(&request); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	statusCode, err := keycloakTokenVerifier.ValidateStudentOwnership(c, request.AuthorCourseParticipationID, "evaluations")
	if err != nil {
		c.JSON(statusCode, gin.H{"error": "Students can only create evaluations as the author"})
		return
	}

	err = s.CreateOrUpdateEvaluation(c, c.GetHeader("Authorization"), coursePhaseID, request)
	if err != nil {
		sdkUtils.HandleError(c, evaluationErrorStatus(err), err)
		return
	}
	c.Status(http.StatusCreated)
}

// deleteEvaluation godoc
// @Summary Delete evaluation
// @Description Delete an evaluation by ID.
// @Tags evaluations
// @Param coursePhaseID path string true "Course phase ID"
// @Param evaluationID path string true "Evaluation ID"
// @Success 200 {string} string "OK"
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/{evaluationID} [delete]
func (s *EvaluationService) deleteEvaluation(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	evaluationID, err := uuid.Parse(c.Param("evaluationID"))
	if err != nil {
		log.Error("Error parsing evaluationID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationID, er := keycloakTokenVerifier.GetUserCourseParticipationID(c)
	if er != nil {
		log.Error("Error getting student courseParticipationID: ", er)
		sdkUtils.HandleError(c, keycloakTokenVerifier.GetUserCourseParticipationIDErrorStatus(er), er)
		return
	}

	err = s.DeleteEvaluation(c, c.GetHeader("Authorization"), evaluationID, coursePhaseID, courseParticipationID)
	if err != nil {
		sdkUtils.HandleError(c, evaluationErrorStatus(err), err)
		return
	}
	c.Status(http.StatusOK)
}

func evaluationErrorStatus(err error) int {
	switch {
	case errors.Is(err, ErrEvaluationNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrNotEvaluationAuthor), errors.Is(err, coursePhaseConfig.ErrNotStarted),
		evaluationCompletion.IsTargetAuthorizationError(err):
		return http.StatusForbidden
	case errors.Is(err, evaluationCompletion.ErrEvaluationAlreadyCompleted):
		return http.StatusConflict
	case errors.Is(err, evaluationCompletion.ErrInvalidEvaluationType),
		errors.Is(err, evaluationCompletion.ErrSelfEvaluationTargetMismatch),
		errors.Is(err, ErrCompetencyNotInEvaluationSchema):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// getMyTutorEvaluationResults godoc
// @Summary Get own tutor evaluation results
// @Description Get the anonymized results of the submitted tutor evaluations written about the caller: averages per competency rated by at least two students, the number of evaluators, and the positive or negative feedback texts without authors once at least two students wrote feedback of that type. Only served once the tutor evaluation is enabled, its deadline has passed, the results are released, and the phase providing the teams lists the caller as a tutor.
// @Tags evaluations
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {object} evaluationDTO.TutorEvaluationResults
// @Success 204 {string} string "No Content"
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Failure 502 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/evaluation/my-tutor-results [get]
func (s *EvaluationService) getMyTutorEvaluationResults(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	config, err := s.coursePhaseConfig.GetStoredCoursePhaseConfig(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	if !config.TutorEvaluationEnabled || !config.ResultsReleased || !tutorEvaluationDeadlinePassed(config.TutorEvaluationDeadline, time.Now()) {
		c.Status(http.StatusNoContent)
		return
	}

	tutorID, found, err := s.resolveOwnTutor(c.Request.Context(), c.GetHeader("Authorization"), coursePhaseID)
	if err != nil {
		log.WithError(err).Error("could not resolve the caller's tutor record")
		sdkUtils.HandleError(c, http.StatusBadGateway, errors.New("could not resolve the caller's tutor record"))
		return
	}
	if !found {
		c.Status(http.StatusNoContent)
		return
	}

	results, err := s.GetTutorEvaluationResults(c, coursePhaseID, tutorID)
	if err != nil {
		log.WithError(err).Error("could not get tutor evaluation results")
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, results)
}

// tutorEvaluationDeadlinePassed holds the tutor results back until the tutor evaluation deadline:
// while it is open, a tutor who reloads after each submission could tell from the shifted averages
// and the new texts what that student wrote. A phase without a deadline counts as open.
func tutorEvaluationDeadlinePassed(deadline time.Time, now time.Time) bool {
	return !deadline.IsZero() && now.After(deadline)
}
