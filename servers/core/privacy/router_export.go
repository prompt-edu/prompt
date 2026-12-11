package privacy

import (
	"context"
	"fmt"
	"github.com/prompt-edu/prompt-sdk/tracing"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	"github.com/prompt-edu/prompt/servers/core/privacy/service"
	coreutils "github.com/prompt-edu/prompt/servers/core/utils"
	log "github.com/sirupsen/logrus"
)

// @Summary Privacy Endpoints
// @Description Endpoints for managing GDPR data exports and deletion requests
// @Tags privacy
// @Security BearerAuth
func (h *privacyHandler) registerExportRoutes(privacyRouter *gin.RouterGroup, permissionRoleMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	privacyRouter.POST("/data-export", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer, permissionValidation.CourseEditor, permissionValidation.CourseLecturer, permissionValidation.CourseStudent), h.handleNewSubjectDataExport)
	privacyRouter.GET("/data-export", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer, permissionValidation.CourseEditor, permissionValidation.CourseLecturer, permissionValidation.CourseStudent), h.getLatestExport)

	privacyRouter.GET("/data-export/:uuid", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer, permissionValidation.CourseEditor, permissionValidation.CourseLecturer, permissionValidation.CourseStudent), h.getExport)
	privacyRouter.GET("/data-export/:uuid/docs/:docID/download-url", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer, permissionValidation.CourseEditor, permissionValidation.CourseLecturer, permissionValidation.CourseStudent), h.getExportDocDownloadURL)

	// Admin-only routes
	privacyRouter.GET("/admin/data-exports", permissionRoleMiddleware(permissionValidation.PromptAdmin), h.getAllExports)
	privacyRouter.DELETE("/admin/data-exports/:uuid", permissionRoleMiddleware(permissionValidation.PromptAdmin), h.deleteExport)
}

// deleteExport removes an export's files from S3 and marks the export and its
// documents as archived. The DB records are retained for auditing.
//
// @Summary Delete an export's files (admin only)
// @Description Removes the export's files from S3 and marks the export and its documents as archived. DB records are retained for auditing.
// @Tags privacy
// @Param uuid path string true "Export UUID"
// @Success 204
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Security BearerAuth
// @Router /privacy/admin/data-exports/{uuid} [delete]
func (h *privacyHandler) deleteExport(c *gin.Context) {
	exportID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	resetRateLimit := c.Query("reset_rate_limit") == "true"

	exp, err := h.service.GetExportWithDocs(c, exportID)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}
	if exp.Status == db.ExportStatusArchived && !resetRateLimit {
		sdkUtils.HandleError(c, http.StatusBadRequest, fmt.Errorf("export already archived"))
		return
	}

	if err := h.service.ArchiveExport(c, exportID); err != nil {
		log.WithError(err).Error("failed to delete export")
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	if resetRateLimit {
		if err := h.service.ResetExportRateLimit(c, exportID); err != nil {
			log.WithError(err).Error("failed to reset rate limit")
			sdkUtils.HandleError(c, http.StatusInternalServerError, err)
			return
		}
	}

	c.Status(http.StatusNoContent)
}

// handleNewSubjectDataExport exports all student related data from core and all microservices.
//
// @Summary Export all student related data
// @Description Get an export of all student data from core and all microservices
// @Tags privacy
// @Produce json
// @Success 200 {object} privacyDTO.PrivacyExport
// @Failure 400 {object} utils.ErrorResponse
// @Failure 409 {object} utils.ErrorResponse "A valid export already exists for this user"
// @Failure 429 {object} utils.ErrorResponse "User is rate-limited from requesting another export"
// @Failure 500 {object} utils.ErrorResponse
// @Security BearerAuth
// @Router /privacy/data-export [post]
func (h *privacyHandler) handleNewSubjectDataExport(c *gin.Context) {
	userID, err := coreutils.GetUserUUIDFromContext(c)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if valErr := h.service.ValidateNoValidExportExists(c, userID); valErr != nil {
		sdkUtils.HandleError(c, http.StatusConflict, valErr)
		return
	}
	if valErr := h.service.ValidateNotRateLimited(c, userID); valErr != nil {
		sdkUtils.HandleError(c, http.StatusTooManyRequests, valErr)
		return
	}

	export, err := h.service.PrepareDataExport(c)
	if err != nil {
		log.Error("student data export failed: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, export.Record)

	authHeader := c.GetHeader("Authorization")
	background := tracing.Detach(c)
	go func() {
		ctx, cancel := context.WithTimeout(background, service.ExportRunTimeout)
		defer cancel()
		h.service.RunDataExport(ctx, authHeader, export)
	}()
}

// getLatestExport returns the most recent export for the requesting user if one exists
// or 204 No Content if none.
//
// @Summary Get the current user's latest export
// @Description Returns {status: "exists", export: ...} when a valid export exists, {status: "rate_limited", retry_after: ...} when rate limited, or 204 when no export exists
// @Tags privacy
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Success 204 "No recent export"
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Security BearerAuth
// @Router /privacy/data-export [get]
func (h *privacyHandler) getLatestExport(c *gin.Context) {
	userID, err := coreutils.GetUserUUIDFromContext(c)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	availability, exp, err := h.service.GetExportAvailability(c, userID)
	if err != nil {
		log.Error("get latest export failed: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	switch availability {
	case service.ExportExistsAndValid:
		c.JSON(http.StatusOK, gin.H{"status": "exists", "export": exp})
	case service.ExportRateLimited:
		c.JSON(http.StatusOK, gin.H{"status": "rate_limited", "retry_after": service.RateLimitEndForExport(*exp)})
	default:
		c.Status(http.StatusNoContent)
	}
}

// getExportDocDownloadURL returns a presigned download URL for a single document belonging to an export.
// It validates that the export belongs to the requester, that the document belongs to the export,
// and that the export is still valid before generating the URL.
//
// @Summary Get download URL for an export document
// @Description Returns a short-lived presigned URL to download a specific export document after validating ownership and validity
// @Tags privacy
// @Produce json
// @Param uuid path string true "Export UUID"
// @Param docID path string true "Export Document UUID"
// @Success 200 {object} map[string]string
// @Failure 400 {object} utils.ErrorResponse
// @Failure 403 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Security BearerAuth
// @Router /privacy/data-export/{uuid}/docs/{docID}/download-url [get]
func (h *privacyHandler) getExportDocDownloadURL(c *gin.Context) {
	exportID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	docID, err := uuid.Parse(c.Param("docID"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	if valErr := h.service.ValidateExportBelongsToRequester(c, exportID); valErr != nil {
		sdkUtils.HandleError(c, http.StatusForbidden, valErr)
		return
	}

	if valErr := h.service.ValidateExportDocBelongsToExport(c, docID, exportID); valErr != nil {
		sdkUtils.HandleError(c, http.StatusForbidden, valErr)
		return
	}

	if valErr := h.service.ValidateExportValid(c, exportID); valErr != nil {
		sdkUtils.HandleError(c, http.StatusForbidden, valErr)
		return
	}

	downloadURL, err := h.service.GetDownloadURLForDoc(c, docID)
	if err != nil {
		log.Error("get export doc download URL failed: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"downloadUrl": downloadURL})
}

// getAllExports returns all export records for admin monitoring (no documents included).
//
// @Summary List all data exports (admin only)
// @Tags privacy
// @Produce json
// @Success 200 {array} privacyDTO.AdminPrivacyExport
// @Failure 500 {object} utils.ErrorResponse
// @Security BearerAuth
// @Router /privacy/admin/data-exports [get]
func (h *privacyHandler) getAllExports(c *gin.Context) {
	exports, err := h.service.GetAllExports(c)
	if err != nil {
		log.Error("get all exports failed: ", err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, exports)
}

// getExport returns export status and ids for documents related to an export
//
// @Summary Get all Ids and status of export and export docs
// @Description Get the current status and all ids of the export record and all export docs. needed so client knows what docs exist to be able to download them
// @Tags privacy
// @Produce json
// @Param uuid path string true "Export UUID"
// @Success 200 {object} privacyDTO.PrivacyExport
// @Failure 400 {object} utils.ErrorResponse
// @Failure 403 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Security BearerAuth
// @Router /privacy/data-export/{uuid} [get]
func (h *privacyHandler) getExport(c *gin.Context) {
	exportID, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	valErr := h.service.ValidateExportBelongsToRequester(c, exportID)
	if valErr != nil {
		sdkUtils.HandleError(c, http.StatusForbidden, valErr)
		return
	}

	if valErr := h.service.ValidateExportValid(c, exportID); valErr != nil {
		sdkUtils.HandleError(c, http.StatusForbidden, valErr)
		return
	}

	expWithDocs, expErr := h.service.GetExportWithDocs(c, exportID)
	if expErr != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, expErr)
		return
	}

	c.JSON(200, expWithDocs)
}
