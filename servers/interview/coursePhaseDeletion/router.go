package coursePhaseDeletion

import (
	"github.com/gin-gonic/gin"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
)

func RegisterRoutes(routerGroup *gin.RouterGroup, service *CoursePhaseDeletionService) {
	promptTypes.RegisterPhaseDeletionModule(routerGroup.Group("", audit.Describe("Deleted the interview phase data")), service)
}
