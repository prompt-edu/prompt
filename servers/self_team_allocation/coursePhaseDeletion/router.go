package coursePhaseDeletion

import (
	"github.com/gin-gonic/gin"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
)

func RegisterRoutes(routerGroup *gin.RouterGroup, service *CoursePhaseDeletionService) {
	// The module deletes only its own data, so the derived "Deleted course phase" would mislead.
	promptTypes.RegisterPhaseDeletionModule(routerGroup.Group("", audit.Describe("Deleted the self team allocation phase data")), service)
}
