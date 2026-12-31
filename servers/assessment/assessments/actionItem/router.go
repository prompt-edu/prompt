package actionItem

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/actionItem/actionItemDTO"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/assessmentCompletion"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig"
	"github.com/prompt-edu/prompt/servers/assessment/teamScope"
)

// RegisterRoutes sets up action item endpoints.
// @Summary Action Item Endpoints
// @Description Manage action items for assessments.
// @Tags action_items
// @Security BearerAuth
type assessmentGuard interface {
	RequireAssessmentEnabled() gin.HandlerFunc
}

func RegisterRoutes(routerGroup *gin.RouterGroup, service *ActionItemService, guard assessmentGuard, authMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	actionItemRouter := routerGroup.Group("student-assessment/action-item")

	// course phase communication
	actionItemRouter.GET("/action", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), teamScope.Resolve(), service.getAllActionItemsForCoursePhaseCommunication)
	actionItemRouter.GET("/action/course-participation/:courseParticipationID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), teamScope.RequireParticipant(), service.getStudentActionItemsForCoursePhaseCommunication)

	// action item management
	actionItemRouter.GET("/course-participation/:courseParticipationID", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), teamScope.RequireParticipant(), service.getActionItemsForStudent)
	actionItemRouter.GET("/course-participation/:courseParticipationID/previous", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), teamScope.RequireParticipant(), service.getPreviousAssessmentActionItems)
	actionItemRouter.POST("", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), teamScope.RequireBodyParticipants(), guard.RequireAssessmentEnabled(), service.createActionItem)
	actionItemRouter.PUT("/:id", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), teamScope.RequireBodyParticipants(), guard.RequireAssessmentEnabled(), service.updateActionItem)
	actionItemRouter.DELETE("/:id", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor), teamScope.Resolve(), guard.RequireAssessmentEnabled(), service.deleteActionItem)

	// student access to own action items
	actionItemRouter.GET("/my-action-items", authMiddleware(promptSDK.CourseStudent), service.getMyActionItems)
}

// getAllActionItemsForCoursePhaseCommunication godoc
// @Summary List action items for course phase communication
// @Description List all action items for a course phase.
// @Tags action_items
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {array} actionItemDTO.ActionItem
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item/action [get]
func (s *ActionItemService) getAllActionItemsForCoursePhaseCommunication(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	actionItems, err := s.GetAllActionItemsForCoursePhaseCommunication(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, teamScope.Filter(c, actionItems, func(a actionItemDTO.ActionItemWithParticipation) uuid.UUID {
		return a.CourseParticipationID
	}))
}

// getStudentActionItemsForCoursePhaseCommunication godoc
// @Summary List action items for a student (communication)
// @Description List action items for a course participation in a course phase.
// @Tags action_items
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Course participation ID"
// @Success 200 {array} actionItemDTO.ActionItem
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item/action/course-participation/{courseParticipationID} [get]
func (s *ActionItemService) getStudentActionItemsForCoursePhaseCommunication(c *gin.Context) {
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

	actionItems, err := s.GetStudentActionItemsForCoursePhaseCommunication(c, courseParticipationID, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, actionItems)
}

// createActionItem godoc
// @Summary Create action item
// @Description Create a new action item. The author is taken from the authenticated JWT.
// @Tags action_items
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param actionItem body actionItemDTO.CreateActionItemRequest true "Action item payload"
// @Success 201 {object} map[string]string
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Failure 502 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item [post]
func (s *ActionItemService) createActionItem(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var req actionItemDTO.CreateActionItemRequest
	if err := c.BindJSON(&req); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	author, ok := tokenAuthor(c)
	if !ok {
		return
	}
	req.Author = author

	err = s.CreateActionItem(c, c.GetHeader("Authorization"), coursePhaseID, req)
	if err != nil {
		sdkUtils.HandleError(c, actionItemErrorStatus(err), err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Action item created successfully"})
}

// updateActionItem godoc
// @Summary Update action item
// @Description Update an action item. The author is taken from the authenticated JWT.
// @Tags action_items
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param id path string true "Action item ID"
// @Param actionItem body actionItemDTO.UpdateActionItemRequest true "Action item payload"
// @Success 200 {object} map[string]string
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item/{id} [put]
func (s *ActionItemService) updateActionItem(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	actionItemID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var req actionItemDTO.UpdateActionItemRequest
	if err := c.BindJSON(&req); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	// Ensure the ID from URL matches the one in the request
	req.ID = actionItemID

	author, ok := tokenAuthor(c)
	if !ok {
		return
	}
	req.Author = author

	err = s.UpdateActionItem(c, coursePhaseID, req)
	if err != nil {
		sdkUtils.HandleError(c, actionItemErrorStatus(err), err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Action item updated successfully"})
}

// deleteActionItem godoc
// @Summary Delete action item
// @Description Delete an action item.
// @Tags action_items
// @Param coursePhaseID path string true "Course phase ID"
// @Param id path string true "Action item ID"
// @Success 200 {string} string "OK"
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item/{id} [delete]
func (s *ActionItemService) deleteActionItem(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	actionItemID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	err = s.DeleteActionItem(c, coursePhaseID, actionItemID, teamScope.Get(c))
	if err != nil {
		sdkUtils.HandleError(c, actionItemErrorStatus(err), err)
		return
	}
	c.Status(http.StatusOK)
}

// getActionItemsForStudent godoc
// @Summary List action items for student
// @Description List action items for a course participation in the course phase.
// @Tags action_items
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Course participation ID"
// @Success 200 {array} actionItemDTO.ActionItem
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item/course-participation/{courseParticipationID} [get]
func (s *ActionItemService) getActionItemsForStudent(c *gin.Context) {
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

	actionItems, err := s.ListActionItemsForStudentInPhase(c, courseParticipationID, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, actionItems)
}

// getPreviousAssessmentActionItems godoc
// @Summary Get action items of the previous assessment
// @Description Get the action items of the student's finalized assessment in the nearest earlier phase of the course. Answers 204 when there is no earlier finalized assessment.
// @Tags action_items
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Course participation ID"
// @Success 200 {object} actionItemDTO.PreviousAssessment
// @Success 204 {string} string "No Content"
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Failure 502 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item/course-participation/{courseParticipationID}/previous [get]
func (s *ActionItemService) getPreviousAssessmentActionItems(c *gin.Context) {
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

	previous, found, err := s.GetPreviousAssessment(c, c.GetHeader("Authorization"), courseParticipationID, coursePhaseID)
	if errors.Is(err, ErrPhaseOrderLookup) {
		sdkUtils.HandleError(c, http.StatusBadGateway, err)
		return
	}
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	if !found {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, previous)
}

// getMyActionItems godoc
// @Summary List my action items
// @Description List action items for the current student.
// @Tags action_items
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {array} actionItemDTO.ActionItem
// @Success 204 {string} string "No Content"
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/student-assessment/action-item/my-action-items [get]
func (s *ActionItemService) getMyActionItems(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	config, err := s.coursePhaseConfig.GetCoursePhaseConfig(c, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	if !config.ActionItemsVisible {
		sdkUtils.HandleError(c, http.StatusForbidden, fmt.Errorf("action items are not visible to students"))
		return
	}

	if !config.ResultsReleased {
		c.JSON(http.StatusOK, make([]actionItemDTO.ActionItem, 0))
		return
	}

	courseParticipationID, err := keycloakTokenVerifier.GetUserCourseParticipationID(c)
	if err != nil {
		sdkUtils.HandleError(c, keycloakTokenVerifier.GetUserCourseParticipationIDErrorStatus(err), err)
		return
	}

	exists, err := s.assessmentCompletion.CheckAssessmentCompletionExists(c, courseParticipationID, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	if exists {
		completion, err := s.assessmentCompletion.GetAssessmentCompletion(c, courseParticipationID, coursePhaseID)
		if err != nil {
			sdkUtils.HandleError(c, http.StatusInternalServerError, err)
			return
		}
		if !completion.Completed {
			c.Status(http.StatusNoContent)
			return
		}
	}

	actionItems, err := s.ListActionItemsForStudentInPhase(c, courseParticipationID, coursePhaseID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, actionItems)
}

// tokenAuthor returns the display name of the authenticated user. The server is
// the source of truth for author identity; anything the client supplied is ignored.
func tokenAuthor(c *gin.Context) (string, bool) {
	tokenUser, ok := keycloakTokenVerifier.GetTokenUser(c)
	if !ok {
		sdkUtils.HandleError(c, http.StatusUnauthorized, errors.New("authenticated user not found in context"))
		return "", false
	}
	return assessmentCompletion.AuthorName(tokenUser), true
}

func actionItemErrorStatus(err error) int {
	switch {
	case errors.Is(err, ErrActionItemNotFound):
		return http.StatusNotFound
	case errors.Is(err, coursePhaseConfig.ErrParticipantNotInPhase):
		return http.StatusBadRequest
	case errors.Is(err, coursePhaseConfig.ErrParticipantLookup):
		return http.StatusBadGateway
	case errors.Is(err, teamScope.ErrOutsideScope):
		return http.StatusForbidden
	case errors.Is(err, assessmentCompletion.ErrAssessmentCompleted), errors.Is(err, coursePhaseConfig.ErrNotStarted):
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}
