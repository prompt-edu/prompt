package actionItemSuggestion

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt-sdk/audit"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/assessment/teamScope"
	log "github.com/sirupsen/logrus"
)

const (
	// FeedbackItemsHeader lists the feedback item ids of [F1] to [Fn], comma-separated, so the client
	// can link the citations in the streamed answer.
	FeedbackItemsHeader = "X-Assessment-Feedback-Item-IDs"
	// maxErrorBytes caps an error answer of the AI server passed on to the client.
	maxErrorBytes = 64 << 10
	streamBuffer  = 4 << 10
)

// RegisterRoutes mounts the suggestion stream and the oversight events. The AI server keeps its own
// records of every call, so these routes stay out of core's audit log.
// @Summary Action Item Suggestion Endpoints
// @Description Stream AI suggestions for a student's action items and report what the reviewer did with them.
// @Tags action_item_suggestions
// @Security BearerAuth
func RegisterRoutes(routerGroup *gin.RouterGroup, service *ActionItemSuggestionService, authMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	aiRouter := routerGroup.Group("/ai", audit.Skip())
	reviewers := authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor)

	aiRouter.POST("/action-item-suggestions/course-participation/:courseParticipationID", reviewers, refuseTutors, teamScope.RequireParticipant(), service.streamSuggestions)
	aiRouter.POST("/calls/:callID/events", reviewers, service.postEvent)
}

// refuseTutors stops course editors before anything is loaded or sent: the redaction directory
// needs routes only lecturers and admins may read, and an incomplete one could let a name through.
// The team scope check stays behind it for when tutors get a complete directory (#2510).
func refuseTutors(c *gin.Context) {
	if !teamScope.LecturerOrAdmin(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, sdkUtils.ErrorResponse{Error: ErrNotForTutors.Error()})
	}
}

// streamSuggestions godoc
// @Summary Stream action item suggestions
// @Description Condenses the student's self and peer feedback items into action item suggestions and streams the model's answer as OpenAI server-sent events. Only once the assessment is complete, and only for lecturers and admins.
// @Tags action_item_suggestions
// @Produce text/event-stream
// @Param coursePhaseID path string true "Course phase ID"
// @Param courseParticipationID path string true "Course participation ID"
// @Success 200 {string} string "OpenAI chat completion chunks"
// @Header 200 {string} X-Prompt-AI-Call-ID "The id of the recorded AI call. Keep it to report oversight events on the call."
// @Header 200 {string} X-Assessment-Feedback-Item-IDs "The feedback item ids the citations [F1] to [Fn] refer to, comma-separated and in that order."
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string "Also for course editors, who cannot request suggestions yet"
// @Failure 409 {object} map[string]string
// @Failure 502 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/ai/action-item-suggestions/course-participation/{courseParticipationID} [post]
func (s *ActionItemSuggestionService) streamSuggestions(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("invalid course phase ID"))
		return
	}
	courseParticipationID, err := uuid.Parse(c.Param("courseParticipationID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("invalid course participation ID"))
		return
	}

	authHeader := c.GetHeader("Authorization")
	prepared, err := s.Prepare(c.Request.Context(), authHeader, coursePhaseID, courseParticipationID)
	switch {
	case errors.Is(err, ErrNotAvailable), errors.Is(err, ErrAssessmentNotCompleted), errors.Is(err, ErrNoFeedback):
		sdkUtils.HandleError(c, http.StatusConflict, err)
		return
	case errors.Is(err, ErrPeopleUnavailable):
		log.WithError(err).Error("Failed to load the participants for an action item suggestion")
		sdkUtils.HandleError(c, http.StatusBadGateway, ErrPeopleUnavailable)
		return
	case err != nil:
		log.WithError(err).Error("Failed to prepare an action item suggestion")
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to prepare the suggestion"))
		return
	}

	response, err := s.gateway.Client().ChatCompletion(c.Request.Context(), coursePhaseID, authHeader, prepared.Call, prepared.Body)
	if err != nil {
		log.WithError(err).Error("Failed to reach the AI server")
		sdkUtils.HandleError(c, http.StatusBadGateway, errors.New("the AI server is not reachable"))
		return
	}
	defer func() { _ = response.Body.Close() }()

	// The AI server's refusals (403, 409, 503, ...) are passed on as they are.
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBytes))
		c.Data(response.StatusCode, response.Header.Get("Content-Type"), body)
		return
	}

	itemIDs := make([]string, len(prepared.Sources))
	for i, source := range prepared.Sources {
		itemIDs[i] = source.ItemID.String()
	}
	header := c.Writer.Header()
	header.Set("Content-Type", response.Header.Get("Content-Type"))
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Accel-Buffering", "no")
	header.Set(ai.CallIDHeader, response.Header.Get(ai.CallIDHeader))
	header.Set(FeedbackItemsHeader, strings.Join(itemIDs, ","))
	// The SDK's CORS middleware only exposes Content-Length; the client needs both headers above.
	header.Set("Access-Control-Expose-Headers", strings.Join([]string{"Content-Length", ai.CallIDHeader, FeedbackItemsHeader}, ", "))
	c.Status(http.StatusOK)

	buffer := make([]byte, streamBuffer)
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if _, writeErr := c.Writer.Write(buffer[:n]); writeErr != nil {
				return
			}
			c.Writer.Flush()
		}
		if readErr != nil {
			// A reviewer who closes the request cancels its context; only the AI server breaking off
			// the stream is worth a warning.
			if !errors.Is(readErr, io.EOF) && !errors.Is(readErr, context.Canceled) && c.Request.Context().Err() == nil {
				log.WithError(readErr).Warn("The AI server's stream ended early")
			}
			return
		}
	}
}

// postEvent godoc
// @Summary Report an oversight event
// @Description Reports that the reviewer was shown, accepted, edited or rejected a suggestion. The AI server records it on the call.
// @Tags action_item_suggestions
// @Accept json
// @Param coursePhaseID path string true "Course phase ID"
// @Param callID path string true "AI call ID"
// @Param event body ai.EventRequest true "The event"
// @Success 201
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 502 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/ai/calls/{callID}/events [post]
func (s *ActionItemSuggestionService) postEvent(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("invalid course phase ID"))
		return
	}
	callID, err := uuid.Parse(c.Param("callID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("invalid call ID"))
		return
	}
	var event ai.EventRequest
	if err := c.ShouldBindJSON(&event); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, ai.ErrInvalidEvent)
		return
	}

	err = s.gateway.Client().PostEvent(c.Request.Context(), coursePhaseID, callID, c.GetHeader("Authorization"), event)
	switch {
	case errors.Is(err, ai.ErrInvalidEvent):
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
	case errors.Is(err, ai.ErrCallNotFound):
		sdkUtils.HandleError(c, http.StatusNotFound, err)
	case err != nil:
		log.WithError(err).Error("Failed to post an oversight event")
		sdkUtils.HandleError(c, http.StatusBadGateway, errors.New("the event could not be recorded"))
	default:
		c.Status(http.StatusCreated)
	}
}
