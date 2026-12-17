package survey

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/audit"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
	log "github.com/sirupsen/logrus"
)

// RegisterRoutes sets up survey endpoints under /survey.
func RegisterRoutes(routerGroup *gin.RouterGroup, service *SurveyService, authMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	surveyRouter := routerGroup.Group("/survey")
	// Endpoints accessible to CourseStudents.
	surveyRouter.GET("/form", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseStudent), service.getSurveyForm)
	surveyRouter.GET("/answers", authMiddleware(promptSDK.CourseStudent), service.getStudentSurveyResponses)
	surveyRouter.POST("/answers", audit.Describe("Submitted survey answers"), authMiddleware(promptSDK.CourseStudent), service.submitSurveyResponses)

	surveyRouter.PUT("/timeframe", audit.Describe("Updated the survey timeframe"), authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.setSurveyTimeframe)
	surveyRouter.GET("/timeframe", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getSurveyTimeframe)
	surveyRouter.GET("/statistics", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer), service.getSurveyStatistics)

}

// getSurveyForm godoc
// @Summary Get survey form
// @Description Get available survey data (teams, skills, deadline and what to answer) for a course phase. 404 when the survey is off.
// @Tags survey
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} surveyDTO.SurveyForm
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/survey/form [get]
// getAvailableSurveyData returns teams and skills if the survey has started.
// Expects coursePhaseID to be provided as a query parameter.
func (s *SurveyService) getSurveyForm(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	surveyData, err := s.GetSurveyForm(c, coursePhaseID)
	if err != nil {
		if errors.Is(err, ErrSurveyNotActive) {
			sdkUtils.HandleError(c, http.StatusNotFound, err)
		} else if err.Error() == "survey has not started yet" {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
		} else if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "survey timeframe not configured"})
		} else {
			sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		}
		return
	}
	c.JSON(http.StatusOK, surveyData)
}

// getStudentSurveyResponses godoc
// @Summary Get student survey responses
// @Description Get the authenticated student's survey answers
// @Tags survey
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} surveyDTO.StudentSurveyResponse
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/survey/answers [get]
// getStudentSurveyResponses returns the student's submitted survey answers.
// Expects courseParticipationID to be provided as a query parameter.
func (s *SurveyService) getStudentSurveyResponses(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationID, ok := c.Get("courseParticipationID")
	if !ok {
		log.Error("Error getting courseParticipationID from context")
		c.JSON(http.StatusBadRequest, gin.H{"error": "courseParticipationID not found in context"})
		return
	}

	responses, err := s.GetStudentSurveyResponses(c, courseParticipationID.(uuid.UUID), coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, responses)
}

// submitSurveyResponses godoc
// @Summary Submit survey responses
// @Description Create or update the authenticated student's survey answers. What they must contain follows the phase's preference mode and skills setting.
// @Tags survey
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param request body surveyDTO.StudentSurveyResponse true "Survey responses"
// @Success 200
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/survey/answers [post]
// submitSurveyResponses accepts and stores (or overwrites) the student's survey answers.
// Expects courseParticipationID and coursePhaseID as query parameters.
func (s *SurveyService) submitSurveyResponses(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	courseParticipationID, ok := c.Get("courseParticipationID")
	if !ok {
		log.Error("Error getting courseParticipationID from context")
		c.JSON(http.StatusBadRequest, gin.H{"error": "courseParticipationID not found in context"})
		return
	}

	var submission surveyDTO.StudentSurveyResponse
	if err := c.BindJSON(&submission); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	// validate the request
	err = s.ValidateStudentResponse(c, coursePhaseID, submission)
	if errors.Is(err, ErrSurveyNotActive) {
		sdkUtils.HandleError(c, http.StatusNotFound, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.SubmitSurveyResponses(c, courseParticipationID.(uuid.UUID), coursePhaseID, submission)
	if err != nil {
		if err.Error() == "survey has not started yet" || err.Error() == "survey deadline has passed" {
			sdkUtils.HandleError(c, http.StatusBadRequest, err)
		} else if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "survey timeframe not configured"})
		} else {
			sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		}
		return
	}
	c.Status(http.StatusOK)
}

// setSurveyTimeframe godoc
// @Summary Set survey timeframe
// @Description Set or update the survey timeframe for a course phase
// @Tags survey
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param request body surveyDTO.SurveyTimeframe true "Survey timeframe"
// @Success 200
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/survey/timeframe [put]
// setSurveyTimeframe allows lecturers to set or update the survey timeframe.
// Expects coursePhaseID as a query parameter and the new timeframe in the JSON body.
func (s *SurveyService) setSurveyTimeframe(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var req surveyDTO.SurveyTimeframe
	if err := c.BindJSON(&req); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.SetSurveyTimeframe(c, coursePhaseID, req.SurveyStart, req.SurveyDeadline)
	if err != nil && err.Error() == "survey start must be before survey deadline" {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusOK)
}

// getSurveyTimeframe godoc
// @Summary Get survey timeframe
// @Description Get the survey timeframe for a course phase
// @Tags survey
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} surveyDTO.SurveyTimeframe
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/survey/timeframe [get]
func (s *SurveyService) getSurveyTimeframe(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	timeframe, err := s.GetSurveyTimeframe(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, timeframe)
}

// getSurveyStatistics godoc
// @Summary Get survey statistics
// @Description Get aggregated team preference and skill distribution statistics for a course phase
// @Tags survey
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} surveyDTO.SurveyStatistics
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/survey/statistics [get]
func (s *SurveyService) getSurveyStatistics(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		log.Error("Error parsing coursePhaseID: ", err)
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	statistics, err := s.GetSurveyStatistics(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, statistics)
}
