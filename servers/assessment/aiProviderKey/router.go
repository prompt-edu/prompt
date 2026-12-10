package aiProviderKey

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/assessment/aiProviderKey/aiProviderKeyDTO"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/assessmentCompletion"
	log "github.com/sirupsen/logrus"
)

// RegisterRoutes mounts the Logos key of the course phase. The key is write-only: no route returns
// it, and it never reaches a log or the audit log, which records no request bodies. Course
// lecturers and admins only; a PromptLecturer without a course role is not allowed.
// @Summary AI Provider Key Endpoints
// @Description Set, inspect and remove the Logos key the course phase uses for AI features.
// @Tags ai_provider_key
// @Security BearerAuth
func RegisterRoutes(routerGroup *gin.RouterGroup, service *AIProviderKeyService, authMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	keyRouter := routerGroup.Group("/ai/provider-key")
	lecturersOnly := authMiddleware(promptSDK.PromptAdmin, promptSDK.CourseLecturer)

	keyRouter.GET("", lecturersOnly, service.getStatus)
	keyRouter.PUT("", audit.Describe("Set the Logos key for AI features"), lecturersOnly, service.setKey)
	keyRouter.DELETE("", audit.Describe("Removed the Logos key for AI features"), lecturersOnly, service.deleteKey)
}

// getStatus godoc
// @Summary Get the AI provider key status
// @Description Returns whether the course phase has a Logos key, its last four characters, and who set it when. Never the key itself.
// @Tags ai_provider_key
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {object} aiProviderKeyDTO.ProviderKeyStatus
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/ai/provider-key [get]
func (s *AIProviderKeyService) getStatus(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("invalid course phase ID"))
		return
	}

	status, err := s.GetStatus(c, coursePhaseID)
	if err != nil {
		log.WithError(err).Error("Failed to get the AI provider key status")
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to get the AI provider key status"))
		return
	}
	c.JSON(http.StatusOK, status)
}

// setKey godoc
// @Summary Set the AI provider key
// @Description Stores the Logos key of the course phase encrypted, replacing a previous one.
// @Tags ai_provider_key
// @Accept json
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Param request body aiProviderKeyDTO.SetProviderKeyRequest true "The Logos key"
// @Success 200 {object} aiProviderKeyDTO.ProviderKeyStatus
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/ai/provider-key [put]
func (s *AIProviderKeyService) setKey(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("invalid course phase ID"))
		return
	}

	// The binding error is not passed on: it could quote the request body.
	var request aiProviderKeyDTO.SetProviderKeyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("the request must be a JSON object with the key"))
		return
	}

	tokenUser, ok := keycloakTokenVerifier.GetTokenUser(c)
	if !ok {
		sdkUtils.HandleError(c, http.StatusUnauthorized, errors.New("authenticated user not found in context"))
		return
	}

	status, err := s.SetKey(c, coursePhaseID, request.Key, assessmentCompletion.AuthorName(tokenUser))
	if errors.Is(err, ai.ErrInvalidProviderKey) {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		log.WithError(err).Error("Failed to set the AI provider key")
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to set the AI provider key"))
		return
	}
	c.JSON(http.StatusOK, status)
}

// deleteKey godoc
// @Summary Remove the AI provider key
// @Description Removes the Logos key of the course phase, which turns its AI features off.
// @Tags ai_provider_key
// @Param coursePhaseID path string true "Course phase ID"
// @Success 204
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/ai/provider-key [delete]
func (s *AIProviderKeyService) deleteKey(c *gin.Context) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("invalid course phase ID"))
		return
	}

	if err := s.DeleteKey(c, coursePhaseID); err != nil {
		log.WithError(err).Error("Failed to delete the AI provider key")
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to delete the AI provider key"))
		return
	}
	c.Status(http.StatusNoContent)
}
