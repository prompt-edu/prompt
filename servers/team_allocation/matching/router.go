package matching

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/team_allocation/caller"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	log "github.com/sirupsen/logrus"
)

const heartbeatInterval = 20 * time.Second

// How long a stream stays open when the token's expiry cannot be read
const streamFallbackLifetime = 5 * time.Minute

// Core renews the token only once it expired, so the stream outlives it briefly and the reconnect
// finds the fresh one instead of failing with the old one.
const tokenRenewalGrace = 30 * time.Second

func RegisterRoutes(routerGroup *gin.RouterGroup, service *MatchingService, authMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	router := routerGroup.Group("/matching")
	lecturer := authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer)

	router.GET("/config", lecturer, service.getConfig)
	router.PUT("/config", audit.Describe("Updated the matching configuration"), lecturer, service.updateConfig)
	router.GET("/attributes", lecturer, service.getAttributes)

	router.GET("/constraints", lecturer, service.listConstraints)
	router.POST("/constraints", audit.Describe("Created a matching constraint"), lecturer, service.createConstraint)
	router.PUT("/constraints/:constraintID", audit.Describe("Updated a matching constraint"), lecturer, service.updateConstraint)
	router.DELETE("/constraints/:constraintID", audit.Describe("Deleted a matching constraint"), lecturer, service.deleteConstraint)

	router.GET("/value-lists", lecturer, service.listValueLists)
	router.POST("/value-lists", audit.Describe("Created a matching value list"), lecturer, service.createValueList)
	router.PUT("/value-lists/:valueListID", audit.Describe("Updated a matching value list"), lecturer, service.updateValueList)
	router.DELETE("/value-lists/:valueListID", audit.Describe("Deleted a matching value list"), lecturer, service.deleteValueList)

	router.GET("/workspace", lecturer, service.getWorkspace)
	// Every drag sends ops, so they are not audited one by one. Save and publish are.
	router.POST("/ops", audit.Skip(), lecturer, service.applyOps)
	router.GET("/events", lecturer, service.streamEvents)

	router.POST("/run", audit.Describe("Started a matching run"), lecturer, service.startRun)
	router.GET("/run", lecturer, service.getRun)
	router.DELETE("/run", audit.Describe("Discarded the matching run"), lecturer, service.discardRun)
	router.POST("/run/apply", audit.Describe("Applied the matching proposal"), lecturer, service.applyRun)

	router.POST("/save", audit.Describe("Saved the team allocation"), lecturer, service.save)
	router.GET("/publish/preview", lecturer, service.publishPreview)
	router.POST("/publish", audit.Describe("Published the team allocation"), lecturer, service.publish)
	router.GET("/waitlist", lecturer, service.getWaitlist)
	router.POST("/waitlist/close", audit.Describe("Closed the waitlist"), lecturer, service.closeWaitlist)

	router.GET("/me", authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer, promptSDK.CourseEditor, promptSDK.CourseStudent), service.getMyPlacement)
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
	case errors.Is(err, ErrNotFound):
		sdkUtils.HandleError(c, http.StatusNotFound, err)
	case errors.Is(err, ErrStale):
		c.JSON(http.StatusConflict, conflictResponse{Error: "The proposal is outdated.", Code: conflictStale})
	case errors.Is(err, ErrUnsavedChanges):
		c.JSON(http.StatusConflict, conflictResponse{Error: "Save the draft before publishing.", Code: conflictUnsavedChanges})
	case errors.Is(err, ErrInUse):
		c.JSON(http.StatusConflict, conflictResponse{Error: strings.TrimPrefix(err.Error(), ErrInUse.Error()+": "), Code: conflictInUse})
	case errors.Is(err, ErrRunActive), errors.Is(err, ErrRunNotDone):
		sdkUtils.HandleError(c, http.StatusConflict, err)
	case errors.Is(err, ErrCore):
		// The details name internal URLs and core's answer, so they stay in the log
		log.WithError(err).Error("matching: core request failed")
		c.JSON(http.StatusBadGateway, sdkUtils.ErrorResponse{Error: "PROMPT core did not answer as expected. Please try again."})
	default:
		// Database errors name tables and constraints, so they stay in the log too
		log.WithError(err).Error("matching request failed")
		c.JSON(http.StatusInternalServerError, sdkUtils.ErrorResponse{Error: "Something went wrong. Please try again."})
	}
}

// Conflicts the client handles carry a code, so it does not depend on the message text.
const (
	conflictStale          = "stale"
	conflictUnsavedChanges = "unsaved_changes"
	conflictInUse          = "in_use"
)

type conflictResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func phaseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, fmt.Errorf("invalid coursePhaseID: %w", err))
		return uuid.Nil, false
	}
	return id, true
}

func bind(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return false
	}
	return true
}

// getConfig godoc
// @Summary Get the matching configuration
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.MatchingConfig
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/config [get]
func (s *MatchingService) getConfig(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	config, err := s.GetConfig(c, coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, matchingDTO.MatchingConfigFromDB(config))
}

// updateConfig godoc
// @Summary Update the matching configuration
// @Description Changes that affect the matching make a finished proposal stale.
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param config body matchingDTO.MatchingConfigInput true "Matching configuration"
// @Success 200 {object} matchingDTO.MatchingConfig
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/config [put]
func (s *MatchingService) updateConfig(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	var input matchingDTO.MatchingConfigInput
	if !bind(c, &input) {
		return
	}
	config, err := s.UpdateConfig(c, coursePhaseID, caller.Actor(c), input)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, config)
}

// getAttributes godoc
// @Summary Get the attribute catalog
// @Description The student attributes constraints can use, with the values present in the phase.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {array} matchingDTO.AttributeDef
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/attributes [get]
func (s *MatchingService) getAttributes(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	config, err := s.GetConfig(c, coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	_, attributes, err := s.loadStudents(c, c.GetHeader("Authorization"), coursePhaseID, config)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, attributes)
}

// listConstraints godoc
// @Summary List the matching constraints
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {array} matchingDTO.Constraint
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/constraints [get]
func (s *MatchingService) listConstraints(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	constraints, err := s.ListConstraints(c, coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, constraints)
}

// createConstraint godoc
// @Summary Create a matching constraint
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param constraint body matchingDTO.ConstraintInput true "Constraint"
// @Success 201 {object} matchingDTO.Constraint
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/constraints [post]
func (s *MatchingService) createConstraint(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	var input matchingDTO.ConstraintInput
	if !bind(c, &input) {
		return
	}
	constraint, err := s.CreateConstraint(c, c.GetHeader("Authorization"), coursePhaseID, input)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, constraint)
}

// updateConstraint godoc
// @Summary Update a matching constraint
// @Description The origin of a constraint never changes.
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param constraintID path string true "Constraint UUID"
// @Param constraint body matchingDTO.ConstraintInput true "Constraint"
// @Success 200 {object} matchingDTO.Constraint
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/constraints/{constraintID} [put]
func (s *MatchingService) updateConstraint(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	constraintID, err := uuid.Parse(c.Param("constraintID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	var input matchingDTO.ConstraintInput
	if !bind(c, &input) {
		return
	}
	constraint, err := s.UpdateConstraint(c, c.GetHeader("Authorization"), coursePhaseID, constraintID, input)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, constraint)
}

// deleteConstraint godoc
// @Summary Delete a matching constraint
// @Tags matching
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param constraintID path string true "Constraint UUID"
// @Success 204
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/constraints/{constraintID} [delete]
func (s *MatchingService) deleteConstraint(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	constraintID, err := uuid.Parse(c.Param("constraintID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if err := s.DeleteConstraint(c, coursePhaseID, constraintID); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// listValueLists godoc
// @Summary List the matching value lists
// @Description Named lists of values, like countries, that inList constraints refer to.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {array} matchingDTO.ValueList
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/value-lists [get]
func (s *MatchingService) listValueLists(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	lists, err := s.ListValueLists(c, coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, lists)
}

// createValueList godoc
// @Summary Create a matching value list
// @Description The values are two-letter ISO 3166 country codes. Names are unique per phase, ignoring case.
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param valueList body matchingDTO.ValueListInput true "Value list"
// @Success 201 {object} matchingDTO.ValueList
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/value-lists [post]
func (s *MatchingService) createValueList(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	var input matchingDTO.ValueListInput
	if !bind(c, &input) {
		return
	}
	list, err := s.CreateValueList(c, coursePhaseID, input)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, list)
}

// updateValueList godoc
// @Summary Update a matching value list
// @Description New values apply to every constraint that uses the list and make a proposal stale.
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param valueListID path string true "Value list UUID"
// @Param valueList body matchingDTO.ValueListInput true "Value list"
// @Success 200 {object} matchingDTO.ValueList
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/value-lists/{valueListID} [put]
func (s *MatchingService) updateValueList(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	listID, err := uuid.Parse(c.Param("valueListID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	var input matchingDTO.ValueListInput
	if !bind(c, &input) {
		return
	}
	list, err := s.UpdateValueList(c, coursePhaseID, listID, input)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// deleteValueList godoc
// @Summary Delete a matching value list
// @Description A list that a constraint uses cannot be deleted: 409 with code in_use and a message naming the projects.
// @Tags matching
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param valueListID path string true "Value list UUID"
// @Success 204
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 409 {object} conflictResponse "code in_use"
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/value-lists/{valueListID} [delete]
func (s *MatchingService) deleteValueList(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	listID, err := uuid.Parse(c.Param("valueListID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if err := s.DeleteValueList(c, coursePhaseID, listID); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// getWorkspace godoc
// @Summary Get the matching workspace
// @Description Config, teams, constraints, students, the draft, the latest run and who is editing.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.Workspace
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/workspace [get]
func (s *MatchingService) getWorkspace(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	workspace, err := s.GetWorkspace(c, c.GetHeader("Authorization"), coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, workspace)
}

// applyOps godoc
// @Summary Change the matching draft
// @Description Applies the ops in one transaction under one new workspace version.
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param ops body matchingDTO.OpsRequest true "Ops"
// @Success 200 {object} matchingDTO.OpsResponse
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/ops [post]
func (s *MatchingService) applyOps(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	var request matchingDTO.OpsRequest
	if !bind(c, &request) {
		return
	}
	response, err := s.ApplyOps(c, c.GetHeader("Authorization"), coursePhaseID, caller.Actor(c), request.Ops)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, response)
}

// streamEvents godoc
// @Summary Stream matching events
// @Description Server-sent events: hello, ops, workspace, presence, run, saved and published.
// @Tags matching
// @Produce text/event-stream
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {string} string "event stream"
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/events [get]
func (s *MatchingService) streamEvents(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	// Subscribed before the version is read, so no event between the two is lost: the client sees
	// any later change either as an event or in the hello version.
	connectionID, events, unsubscribe := s.hub.subscribe(coursePhaseID, caller.Actor(c))
	defer unsubscribe()
	workspace, err := s.getWorkspaceRow(c, coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	write := func(name string, data any) bool {
		payload, err := json.Marshal(data)
		if err != nil {
			log.WithError(err).Warn("could not encode a matching event")
			return true
		}
		if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", name, payload); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}
	if !write("hello", map[string]any{"version": workspace.Version, "clientId": connectionID}) {
		return
	}

	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	// Auth runs only when the stream opens, so end it with the token. The client reconnects with a
	// fresh one, and the middleware checks the role again.
	expiry, ok := caller.TokenExpiry(c)
	if !ok {
		expiry = time.Now().Add(streamFallbackLifetime)
	}
	tokenExpired := time.NewTimer(time.Until(expiry) + tokenRenewalGrace)
	defer tokenExpired.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-tokenExpired.C:
			return
		case event := <-events:
			if !write(event.name, event.data) {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}

// startRun godoc
// @Summary Start a matching run
// @Description Solves the current draft in the background. Progress and the result arrive as run events.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 202 {object} matchingDTO.RunStatus
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 409 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/run [post]
func (s *MatchingService) startRun(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	status, err := s.StartRun(c, c.GetHeader("Authorization"), coursePhaseID, caller.Actor(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, status)
}

// getRun godoc
// @Summary Get the latest matching run
// @Description Returns null when the phase has no run since the service started.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.RunStatus
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/run [get]
func (s *MatchingService) getRun(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	status, err := s.GetRun(c, coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

// discardRun godoc
// @Summary Cancel or discard the matching run
// @Description Cancels a running run, or discards the proposal of a finished one.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.RunStatus
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/run [delete]
func (s *MatchingService) discardRun(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	status, err := s.DiscardRun(coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

// applyRun godoc
// @Summary Apply the matching proposal
// @Description Students changed by hand since the run started keep their place.
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param request body matchingDTO.ApplyRunRequest true "Run to apply"
// @Success 200 {object} matchingDTO.ApplyResult
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 404 {object} sdkUtils.ErrorResponse
// @Failure 409 {object} conflictResponse "code stale, or the run has no proposal"
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/run/apply [post]
func (s *MatchingService) applyRun(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	var request matchingDTO.ApplyRunRequest
	if !bind(c, &request) {
		return
	}
	result, err := s.ApplyRun(c, coursePhaseID, caller.Actor(c), request)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// save godoc
// @Summary Save the matching draft
// @Description Copies the draft into the allocations and the waitlist. Students do not see it before publishing.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.SaveResult
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/save [post]
func (s *MatchingService) save(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	result, err := s.Save(c, c.GetHeader("Authorization"), coursePhaseID, caller.Actor(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// publishPreview godoc
// @Summary Preview a publish
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.PublishPreview
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/publish/preview [get]
func (s *MatchingService) publishPreview(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	preview, err := s.PublishPreview(c, c.GetHeader("Authorization"), coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

// publish godoc
// @Summary Publish the saved team allocation
// @Description Students see the saved state, students whose placement changed get a mail and students in a team pass the phase.
// @Tags matching
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Param request body matchingDTO.PublishRequest true "Publish options"
// @Success 200 {object} matchingDTO.PublishResult
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 409 {object} conflictResponse "code unsaved_changes"
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/publish [post]
func (s *MatchingService) publish(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	var request matchingDTO.PublishRequest
	if !bind(c, &request) {
		return
	}
	result, err := s.Publish(c, c.GetHeader("Authorization"), coursePhaseID, caller.Actor(c), request.SendMail)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// getWaitlist godoc
// @Summary Get the saved waitlist
// @Description The saved waitlist of the phase's participants, ordered by position.
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {array} matchingDTO.WaitlistEntry
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/waitlist [get]
func (s *MatchingService) getWaitlist(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	waitlist, err := s.GetWaitlist(c, c.GetHeader("Authorization"), coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, waitlist)
}

// closeWaitlist godoc
// @Summary Close the waitlist
// @Description Every student on the saved waitlist gets the pass status "failed".
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.WaitlistCloseResult
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 502 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/waitlist/close [post]
func (s *MatchingService) closeWaitlist(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	result, err := s.CloseWaitlist(c, c.GetHeader("Authorization"), coursePhaseID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// getMyPlacement godoc
// @Summary Get the caller's published placement
// @Tags matching
// @Produce json
// @Param coursePhaseID path string true "Course Phase UUID"
// @Success 200 {object} matchingDTO.MyPlacement
// @Failure 400 {object} sdkUtils.ErrorResponse
// @Failure 500 {object} sdkUtils.ErrorResponse
// @Security ApiKeyAuth
// @Router /course_phase/{coursePhaseID}/matching/me [get]
func (s *MatchingService) getMyPlacement(c *gin.Context) {
	coursePhaseID, ok := phaseID(c)
	if !ok {
		return
	}
	user, _ := keycloakTokenVerifier.GetTokenUser(c)
	placement, err := s.GetMyPlacement(c, coursePhaseID, user.CourseParticipationID)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, placement)
}
