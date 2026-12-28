package main

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/audit"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	"github.com/prompt-edu/prompt/servers/assessment/actionItemSuggestion"
	"github.com/prompt-edu/prompt/servers/assessment/aiGateway"
	"github.com/prompt-edu/prompt/servers/assessment/aiProviderKey"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentSchemas"
	"github.com/prompt-edu/prompt/servers/assessment/assessments"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/actionItem"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/assessmentCompletion"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/categoryAssessment"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/scoreLevel"
	"github.com/prompt-edu/prompt/servers/assessment/bodyLimit"
	"github.com/prompt-edu/prompt/servers/assessment/categories"
	"github.com/prompt-edu/prompt/servers/assessment/competencies"
	"github.com/prompt-edu/prompt/servers/assessment/copy"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseDeletion"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations/evaluationCompletion"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations/feedbackItem"
	"github.com/prompt-edu/prompt/servers/assessment/privacy"
	"github.com/prompt-edu/prompt/servers/assessment/schemaModification"
	"github.com/prompt-edu/prompt/servers/assessment/teamScope"
	"github.com/prompt-edu/prompt/servers/assessment/utils"
	log "github.com/sirupsen/logrus"
)

// helloAssessment godoc
// @Summary Assessment service health check
// @Description Returns a simple hello message from the assessment service.
// @Tags health
// @Produce json
// @Param coursePhaseID path string true "Course phase ID"
// @Success 200 {object} map[string]string
// @Router /course_phase/{coursePhaseID}/hello [get]
func helloAssessment(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Hello from assessment service",
	})
}

// @title           PROMPT Assessment API
// @version         1.0
// @description     This is the assessment server of PROMPT.

// @host      localhost:8085
// @BasePath  /assessment/api

// @externalDocs.description  PROMPT Documentation
// @externalDocs.url          https://prompt-edu.github.io/prompt/
func main() {
	err := promptSDK.Bootstrap(promptSDK.ServiceOptions{
		ServiceName:    "assessment",
		BasePath:       "/assessment/api",
		DBEnvPrefix:    "ASSESSMENT",
		DefaultDBPort:  "5435",
		SentryDSNEnv:   "SENTRY_DSN_ASSESSMENT",
		DefaultAddress: "localhost:8085",
		Capabilities: map[string]bool{
			promptTypes.CapabilityPrivacyExport:   true,
			promptTypes.CapabilityPrivacyDeletion: true,
			promptTypes.CapabilityPhaseCopy:       true,
			promptTypes.CapabilityPhaseConfig:     true,
			promptTypes.CapabilityPhaseDeletion:   true,
		},
		RegisterRoutes: registerRoutes,
	})
	if err != nil {
		log.Fatalf("Assessment server stopped: %v", err)
	}
}

func registerRoutes(api, coursePhaseApi *gin.RouterGroup, conn *pgxpool.Pool) error {
	// Bootstrap creates coursePhaseApi before calling back, and Gin snapshots a group's chain when
	// a subgroup is created, so the cap goes on both groups. Routes that need more raise it with
	// bodyLimit.WithLimit.
	api.Use(bodyLimit.Middleware(bodyLimit.DefaultMaxBytes))
	coursePhaseApi.Use(bodyLimit.Middleware(bodyLimit.DefaultMaxBytes))

	query := db.New(conn)

	coursePhaseApi.GET("/hello", helloAssessment)

	assessmentSchemaService := assessmentSchemas.NewAssessmentSchemaService(*query, conn)
	coursePhaseConfigService := coursePhaseConfig.NewCoursePhaseConfigService(*query, conn, assessmentSchemaService)
	schemaModificationService := schemaModification.NewSchemaModificationService(assessmentSchemaService, coursePhaseConfigService, *query)

	competencyService := competencies.NewCompetencyService(*query, conn, assessmentSchemaService, schemaModificationService)
	categoryService := categories.NewCategoryService(*query, conn, assessmentSchemaService, schemaModificationService, coursePhaseConfigService)

	evaluationCompletionService := evaluationCompletion.NewEvaluationCompletionService(*query, conn, coursePhaseConfig.GetTeamsForCoursePhase, coursePhaseConfigService)
	evaluationService := evaluations.NewEvaluationService(*query, conn, evaluationCompletionService, coursePhaseConfigService, teamScope.ResolveOwnTutorID)
	feedbackItemService := feedbackItem.NewFeedbackItemService(*query, conn, evaluationCompletionService)

	assessmentCompletionService := assessmentCompletion.NewAssessmentCompletionService(*query, conn, coursePhaseConfigService, coursePhaseConfig.CheckParticipantInPhase)
	categoryAssessmentService := categoryAssessment.NewCategoryAssessmentService(*query, conn, assessmentCompletionService, coursePhaseConfig.CheckParticipantInPhase)
	actionItemService := actionItem.NewActionItemService(*query, assessmentCompletionService, coursePhaseConfigService, coursePhaseConfig.CheckParticipantInPhase)
	scoreLevelService := scoreLevel.NewScoreLevelService(*query)
	assessmentService := assessments.NewAssessmentService(*query, conn, assessmentCompletionService, categoryAssessmentService, actionItemService, scoreLevelService, evaluationService, coursePhaseConfigService, coursePhaseConfig.CheckParticipantInPhase)

	competencies.RegisterRoutes(coursePhaseApi, competencyService, promptSDK.AuthenticationMiddleware)
	categories.RegisterRoutes(coursePhaseApi, categoryService, promptSDK.AuthenticationMiddleware)

	coursePhaseConfig.RegisterRoutes(coursePhaseApi, coursePhaseConfigService, promptSDK.AuthenticationMiddleware)
	assessmentSchemas.RegisterRoutes(coursePhaseApi, assessmentSchemaService, promptSDK.AuthenticationMiddleware)

	assessments.RegisterRoutes(coursePhaseApi, assessmentService, coursePhaseConfigService, promptSDK.AuthenticationMiddleware)
	assessmentCompletion.RegisterRoutes(coursePhaseApi, assessmentCompletionService, coursePhaseConfigService, promptSDK.AuthenticationMiddleware)
	categoryAssessment.RegisterRoutes(coursePhaseApi, categoryAssessmentService, coursePhaseConfigService, promptSDK.AuthenticationMiddleware)
	actionItem.RegisterRoutes(coursePhaseApi, actionItemService, coursePhaseConfigService, promptSDK.AuthenticationMiddleware)
	scoreLevel.RegisterRoutes(coursePhaseApi, scoreLevelService, promptSDK.AuthenticationMiddleware)
	evaluations.RegisterRoutes(coursePhaseApi, evaluationService, promptSDK.AuthenticationMiddleware)
	evaluationCompletion.RegisterRoutes(coursePhaseApi, evaluationCompletionService, promptSDK.AuthenticationMiddleware)
	feedbackItem.RegisterRoutes(coursePhaseApi, feedbackItemService, promptSDK.AuthenticationMiddleware)

	// With AI off the key routes do not exist and no encryption key is needed. With AI on, a
	// missing or invalid encryption key stops the server instead of failing every key request.
	if utils.AIEnabled() {
		box, err := aiProviderKey.NewBox()
		if err != nil {
			return fmt.Errorf("AI is enabled, but the provider key encryption is not configured: %w", err)
		}
		aiProviderKey.RegisterRoutes(coursePhaseApi, aiProviderKey.NewAIProviderKeyService(*query, box), promptSDK.AuthenticationMiddleware)

		// Without a client (no SERVER_AI_HOST, AI_SERVICE_KEY or ASSESSMENT_AI_MODEL) or without the
		// key the redaction needs, the phase can still store its key, but reports AI as unavailable
		// and offers no AI feature.
		if gateway := aiGateway.NewFromEnv(*query, box); gateway != nil {
			if directoryKey := promptSDK.GetEnv("REDACTION_DIRECTORY_KEY", ""); directoryKey == "" {
				log.Warn("ai: AI_ENABLED is true, but REDACTION_DIRECTORY_KEY is not set, so the assessment server has no AI")
			} else {
				coursePhaseConfigService.SetAIAvailability(gateway.Available)
				actionItemSuggestion.RegisterRoutes(coursePhaseApi, actionItemSuggestion.NewActionItemSuggestionService(*query, gateway, actionItemSuggestion.NewPeopleFetcher(directoryKey)), promptSDK.AuthenticationMiddleware)
			}
		}
	}

	copyService := copy.NewCopyService(*query, conn)
	privacyService := privacy.NewPrivacyService(*query, conn)
	coursePhaseDeletionService := coursePhaseDeletion.NewCoursePhaseDeletionService(*query, conn)

	// The SDK registrar owns the POST /copy route itself and has no per-route
	// slot for the audit label, so it is attached through a group. An empty
	// relative path leaves the registered route path unchanged.
	copy.RegisterRoutes(api.Group("", audit.Describe(copy.AuditCopyAction)), copyService)
	privacy.RegisterRoutes(api, privacyService)
	coursePhaseDeletion.RegisterRoutes(coursePhaseApi, coursePhaseDeletionService)
	return nil
}
