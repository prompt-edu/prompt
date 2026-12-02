package coursePhaseConfig

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentSchemas"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentType"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig/coursePhaseConfigDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	log "github.com/sirupsen/logrus"
)

var ErrNotStarted = errors.New("assessment has not started yet")
var ErrDeadlinePassed = errors.New("deadline has passed")
var ErrCannotChangeSchemaWithData = errors.New("cannot change assessment schema when assessment or evaluation data exists")
var ErrAssessmentDisabled = errors.New("assessment is disabled for this course phase")
var ErrIndependentAssessmentDisabled = errors.New("independent assessment is disabled for this course phase")
var ErrCannotDisableAssessmentWithData = errors.New("cannot disable assessment while assessment data exists")

type schemaProvider interface {
	CheckPhaseHasAssessmentData(ctx context.Context, phaseID uuid.UUID, schemaID uuid.UUID) (bool, error)
	CheckSchemaAccessibleForCoursePhase(ctx context.Context, coursePhaseID uuid.UUID, schemaID uuid.UUID) (bool, error)
}

type reminderRecipientsResolver func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, evaluationType assessmentType.AssessmentType) (coursePhaseConfigDTO.EvaluationReminderRecipients, error)

type reminderSender func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, evaluationType assessmentType.AssessmentType) (coursePhaseConfigDTO.EvaluationReminderSendReport, error)

type CoursePhaseConfigService struct {
	queries db.Queries
	conn    *pgxpool.Pool
	schemas schemaProvider

	getEvaluationReminderRecipients     reminderRecipientsResolver
	sendEvaluationReminderManualTrigger reminderSender

	// aiAvailable answers whether a phase can use AI right now. Nil while the server has no AI.
	aiAvailable func(context.Context, uuid.UUID) bool
}

// SetAIAvailability lets the config endpoint report whether a phase can use AI. main sets it from
// the AI gateway, which this package cannot import.
func (s *CoursePhaseConfigService) SetAIAvailability(available func(context.Context, uuid.UUID) bool) {
	s.aiAvailable = available
}

func NewCoursePhaseConfigService(queries db.Queries, conn *pgxpool.Pool, schemas schemaProvider) *CoursePhaseConfigService {
	service := &CoursePhaseConfigService{
		queries: queries,
		conn:    conn,
		schemas: schemas,
	}
	service.getEvaluationReminderRecipients = service.GetEvaluationReminderRecipients
	service.sendEvaluationReminderManualTrigger = service.SendEvaluationReminderManualTrigger
	return service
}

func (s *CoursePhaseConfigService) validateSchemaChange(ctx context.Context, coursePhaseID, oldSchemaID, newSchemaID uuid.UUID, schemaType string) error {
	if oldSchemaID == newSchemaID {
		return nil // No change, no validation needed
	}

	hasData, err := s.schemas.CheckPhaseHasAssessmentData(ctx, coursePhaseID, oldSchemaID)
	if err != nil {
		return err
	}

	if hasData {
		log.WithFields(log.Fields{
			"coursePhaseID": coursePhaseID,
			"oldSchemaID":   oldSchemaID,
			"newSchemaID":   newSchemaID,
			"schemaType":    schemaType,
		}).Errorf("Cannot change %s schema - data exists", schemaType)
		return ErrCannotChangeSchemaWithData
	}

	return nil
}

func (s *CoursePhaseConfigService) validateSchemaAccessibility(ctx context.Context, coursePhaseID, schemaID uuid.UUID) error {
	if schemaID == uuid.Nil {
		return nil
	}

	isAccessible, err := s.schemas.CheckSchemaAccessibleForCoursePhase(ctx, coursePhaseID, schemaID)
	if err != nil {
		return err
	}
	if !isAccessible {
		return assessmentSchemas.ErrSchemaNotAccessible
	}

	return nil
}

func (s *CoursePhaseConfigService) GetCoursePhaseConfig(ctx context.Context, coursePhaseID uuid.UUID) (coursePhaseConfigDTO.CoursePhaseConfig, error) {
	config, err := s.queries.GetCoursePhaseConfig(ctx, coursePhaseID)
	if err != nil && errors.Is(err, sql.ErrNoRows) {
		tx, err := s.conn.Begin(ctx)
		if err != nil {
			log.WithError(err).Error("Failed to begin transaction for course phase config creation")
			return coursePhaseConfigDTO.CoursePhaseConfig{}, err
		}
		defer promptSDK.DeferDBRollback(tx, ctx)

		qtx := s.queries.WithTx(tx)

		err = qtx.CreateDefaultCoursePhaseConfig(ctx, coursePhaseID)
		if err != nil {
			log.WithError(err).Error("Failed to create or update course phase config")
			return coursePhaseConfigDTO.CoursePhaseConfig{}, err
		}

		err = tx.Commit(ctx)
		if err != nil {
			log.WithError(err).Error("Failed to commit transaction for course phase config creation")
			return coursePhaseConfigDTO.CoursePhaseConfig{}, err
		}

		config, err = s.queries.GetCoursePhaseConfig(ctx, coursePhaseID)
		if err != nil {
			log.Error("could not get course phase config after creating defaults: ", err)
			return coursePhaseConfigDTO.CoursePhaseConfig{}, errors.New("could not get course phase config")
		}
	} else if err != nil {
		log.Error("could not get course phase config: ", err)
		return coursePhaseConfigDTO.CoursePhaseConfig{}, errors.New("could not get course phase config")
	}

	return coursePhaseConfigDTO.MapDBCoursePhaseConfigToDTOCoursePhaseConfig(config), nil
}

// GetStoredCoursePhaseConfig is the read-only counterpart of GetCoursePhaseConfig: it never creates
// a row, so read paths stay reads. An unconfigured phase falls back to the boolean column defaults;
// the timestamps stay zero because no row exists to supply them.
func (s *CoursePhaseConfigService) GetStoredCoursePhaseConfig(ctx context.Context, coursePhaseID uuid.UUID) (coursePhaseConfigDTO.CoursePhaseConfig, error) {
	config, err := s.queries.GetCoursePhaseConfig(ctx, coursePhaseID)
	if errors.Is(err, sql.ErrNoRows) {
		return coursePhaseConfigDTO.CoursePhaseConfig{
			CoursePhaseID:            coursePhaseID,
			AssessmentEnabled:        true,
			EvaluationResultsVisible: true,
			GradeSuggestionVisible:   true,
			ActionItemsVisible:       true,
		}, nil
	}
	if err != nil {
		log.Error("could not get course phase config: ", err)
		return coursePhaseConfigDTO.CoursePhaseConfig{}, errors.New("could not get course phase config")
	}

	return coursePhaseConfigDTO.MapDBCoursePhaseConfigToDTOCoursePhaseConfig(config), nil
}

func (s *CoursePhaseConfigService) CreateOrUpdateCoursePhaseConfig(ctx context.Context, coursePhaseID uuid.UUID, req coursePhaseConfigDTO.CreateOrUpdateCoursePhaseConfigRequest) error {
	existingConfig, err := s.queries.GetCoursePhaseConfig(ctx, coursePhaseID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.WithError(err).Error("Failed to get existing course phase config")
		return err
	}

	configExists := err == nil

	// If config exists, validate schema changes
	if configExists {
		schemasToValidate := []struct {
			old, new   uuid.UUID
			schemaType string
		}{
			{existingConfig.AssessmentSchemaID, req.AssessmentSchemaID, "assessment"},
			{existingConfig.SelfEvaluationSchema, req.SelfEvaluationSchema, "self evaluation"},
			{existingConfig.PeerEvaluationSchema, req.PeerEvaluationSchema, "peer evaluation"},
			{existingConfig.TutorEvaluationSchema, req.TutorEvaluationSchema, "tutor evaluation"},
		}

		for _, schema := range schemasToValidate {
			if err := s.validateSchemaChange(ctx, coursePhaseID, schema.old, schema.new, schema.schemaType); err != nil {
				return err
			}
		}
	}

	schemaIDsToValidate := []uuid.UUID{
		req.AssessmentSchemaID,
		req.SelfEvaluationSchema,
		req.PeerEvaluationSchema,
		req.TutorEvaluationSchema,
	}
	for _, schemaID := range schemaIDsToValidate {
		if err := s.validateSchemaAccessibility(ctx, coursePhaseID, schemaID); err != nil {
			return err
		}
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	gradeSuggestionVisible := pgtype.Bool{}
	if req.GradeSuggestionVisible != nil {
		gradeSuggestionVisible = pgtype.Bool{Bool: *req.GradeSuggestionVisible, Valid: true}
	}

	actionItemsVisible := pgtype.Bool{}
	if req.ActionItemsVisible != nil {
		actionItemsVisible = pgtype.Bool{Bool: *req.ActionItemsVisible, Valid: true}
	}

	gradingSheetVisible := pgtype.Bool{}
	if req.GradingSheetVisible != nil {
		gradingSheetVisible = pgtype.Bool{Bool: *req.GradingSheetVisible, Valid: true}
	}

	// Preserve existing ResultsReleased value on update, default to false for new creates
	resultsReleased := pgtype.Bool{Bool: false, Valid: true}
	if configExists {
		resultsReleased = pgtype.Bool{Bool: existingConfig.ResultsReleased, Valid: true}
	}

	// An omitted AssessmentEnabled must never flip the phase's mode
	assessmentEnabled := true
	if configExists {
		assessmentEnabled = existingConfig.AssessmentEnabled
	}
	if req.AssessmentEnabled != nil {
		assessmentEnabled = *req.AssessmentEnabled
	}

	independentAssessmentEnabled := existingConfig.IndependentAssessmentEnabled
	if req.IndependentAssessmentEnabled != nil {
		independentAssessmentEnabled = *req.IndependentAssessmentEnabled
	}

	tutorDisplayName := existingConfig.TutorDisplayName
	if req.TutorDisplayName != nil {
		trimmed := strings.TrimSpace(*req.TutorDisplayName)
		tutorDisplayName = pgtype.Text{String: trimmed, Valid: trimmed != ""}
	}

	params := db.CreateOrUpdateCoursePhaseConfigParams{
		AssessmentSchemaID:           req.AssessmentSchemaID,
		CoursePhaseID:                coursePhaseID,
		Start:                        pgtype.Timestamptz{Time: req.Start, Valid: !req.Start.IsZero()},
		Deadline:                     pgtype.Timestamptz{Time: req.Deadline, Valid: !req.Deadline.IsZero()},
		SelfEvaluationEnabled:        req.SelfEvaluationEnabled,
		SelfEvaluationSchema:         req.SelfEvaluationSchema,
		SelfEvaluationStart:          pgtype.Timestamptz{Time: req.SelfEvaluationStart, Valid: !req.SelfEvaluationStart.IsZero()},
		SelfEvaluationDeadline:       pgtype.Timestamptz{Time: req.SelfEvaluationDeadline, Valid: !req.SelfEvaluationDeadline.IsZero()},
		PeerEvaluationEnabled:        req.PeerEvaluationEnabled,
		PeerEvaluationSchema:         req.PeerEvaluationSchema,
		PeerEvaluationStart:          pgtype.Timestamptz{Time: req.PeerEvaluationStart, Valid: !req.PeerEvaluationStart.IsZero()},
		PeerEvaluationDeadline:       pgtype.Timestamptz{Time: req.PeerEvaluationDeadline, Valid: !req.PeerEvaluationDeadline.IsZero()},
		TutorEvaluationEnabled:       req.TutorEvaluationEnabled,
		TutorEvaluationSchema:        req.TutorEvaluationSchema,
		TutorEvaluationStart:         pgtype.Timestamptz{Time: req.TutorEvaluationStart, Valid: !req.TutorEvaluationStart.IsZero()},
		TutorEvaluationDeadline:      pgtype.Timestamptz{Time: req.TutorEvaluationDeadline, Valid: !req.TutorEvaluationDeadline.IsZero()},
		EvaluationResultsVisible:     req.EvaluationResultsVisible,
		GradeSuggestionVisible:       gradeSuggestionVisible,
		ActionItemsVisible:           actionItemsVisible,
		ResultsReleased:              resultsReleased,
		GradingSheetVisible:          gradingSheetVisible,
		AssessmentEnabled:            assessmentEnabled,
		TutorDisplayName:             tutorDisplayName,
		IndependentAssessmentEnabled: independentAssessmentEnabled,
	}

	err = qtx.CreateOrUpdateCoursePhaseConfig(ctx, params)
	if err != nil {
		log.WithError(err).Error("Failed to create or update course phase config")
		return err
	}

	// Checked after the write so the snapshot covers writes that committed while this request was in
	// flight. This narrows the race, it does not close it: the UPDATE takes no lock on the assessment
	// tables, so a write committing after the snapshot still lands on a now-disabled phase.
	if !assessmentEnabled {
		hasData, err := qtx.PhaseHasAssessmentData(ctx, coursePhaseID)
		if err != nil {
			log.WithError(err).Error("Failed to check for existing assessment data")
			return err
		}
		if hasData.Bool {
			return ErrCannotDisableAssessmentWithData
		}
	}

	return tx.Commit(ctx)
}

// RequireAssessmentEnabled rejects assessment writes on evaluation-only phases. Without it, a stale
// URL can create assessment rows that then lock the phase's schema.
func (s *CoursePhaseConfigService) RequireAssessmentEnabled() gin.HandlerFunc {
	return s.requireConfig(func(config coursePhaseConfigDTO.CoursePhaseConfig) bool { return config.AssessmentEnabled }, ErrAssessmentDisabled)
}

func (s *CoursePhaseConfigService) RequireIndependentAssessmentEnabled() gin.HandlerFunc {
	return s.requireConfig(func(config coursePhaseConfigDTO.CoursePhaseConfig) bool {
		return config.IndependentAssessmentEnabled
	}, ErrIndependentAssessmentDisabled)
}

func (s *CoursePhaseConfigService) requireConfig(isAllowed func(coursePhaseConfigDTO.CoursePhaseConfig) bool, rejection error) gin.HandlerFunc {
	return func(c *gin.Context) {
		coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Invalid course phase ID"})
			return
		}

		// A guard must not lazily create rows, so this reads instead of calling
		// GetCoursePhaseConfig. An unconfigured phase falls back to the column defaults, leaving the
		// handler to validate the rest of the request itself.
		config, err := s.GetStoredCoursePhaseConfig(c, coursePhaseID)
		if err != nil {
			log.WithError(err).Error("Failed to get course phase config")
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve course phase config"})
			return
		}

		if !isAllowed(config) {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": rejection.Error()})
			return
		}

		c.Next()
	}
}

func (s *CoursePhaseConfigService) IsAssessmentDeadlinePassed(ctx context.Context, coursePhaseID uuid.UUID) (bool, error) {
	deadlinePassed, err := s.queries.IsAssessmentDeadlinePassed(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not check if assessment deadline has passed: ", err)
		return false, errors.New("could not check if assessment deadline has passed")
	}
	return deadlinePassed, nil
}

func (s *CoursePhaseConfigService) IsSelfEvaluationDeadlinePassed(ctx context.Context, coursePhaseID uuid.UUID) (bool, error) {
	deadlinePassed, err := s.queries.IsSelfEvaluationDeadlinePassed(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not check if self evaluation deadline has passed: ", err)
		return false, errors.New("could not check if self evaluation deadline has passed")
	}
	return deadlinePassed, nil
}

func (s *CoursePhaseConfigService) IsPeerEvaluationDeadlinePassed(ctx context.Context, coursePhaseID uuid.UUID) (bool, error) {
	deadlinePassed, err := s.queries.IsPeerEvaluationDeadlinePassed(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not check if peer evaluation deadline has passed: ", err)
		return false, errors.New("could not check if peer evaluation deadline has passed")
	}
	return deadlinePassed, nil
}

func (s *CoursePhaseConfigService) IsTutorEvaluationDeadlinePassed(ctx context.Context, coursePhaseID uuid.UUID) (bool, error) {
	deadlinePassed, err := s.queries.IsTutorEvaluationDeadlinePassed(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not check if tutor evaluation deadline has passed: ", err)
		return false, errors.New("could not check if tutor evaluation deadline has passed")
	}
	return deadlinePassed, nil
}

func (s *CoursePhaseConfigService) ReleaseResults(ctx context.Context, coursePhaseID uuid.UUID) error {
	return s.setResultsReleased(ctx, coursePhaseID, true)
}

func (s *CoursePhaseConfigService) UnreleaseResults(ctx context.Context, coursePhaseID uuid.UUID) error {
	return s.setResultsReleased(ctx, coursePhaseID, false)
}

func (s *CoursePhaseConfigService) setResultsReleased(ctx context.Context, coursePhaseID uuid.UUID, released bool) error {
	config, err := s.queries.GetCoursePhaseConfig(ctx, coursePhaseID)
	if err != nil {
		log.WithError(err).Error("Failed to get course phase config")
		return errors.New("failed to get course phase config")
	}

	if config.ResultsReleased == released {
		log.WithFields(log.Fields{
			"coursePhaseID": coursePhaseID,
			"released":      released,
		}).Info("Results release state already matches requested state")
		return nil
	}

	err = s.queries.UpdateCoursePhaseConfigResultsReleased(
		ctx,
		db.UpdateCoursePhaseConfigResultsReleasedParams{
			CoursePhaseID:   coursePhaseID,
			ResultsReleased: released,
		},
	)
	if err != nil {
		log.WithError(err).Error("Failed to update results release state")
		return err
	}

	log.WithFields(log.Fields{
		"coursePhaseID": coursePhaseID,
		"released":      released,
	}).Info("Results release state updated successfully")
	return nil
}

func (s *CoursePhaseConfigService) UpdateCoursePhaseConfigAssessmentSchema(ctx context.Context, coursePhaseID uuid.UUID, oldSchemaID uuid.UUID, newSchemaID uuid.UUID) error {
	hasData, err := s.schemas.CheckPhaseHasAssessmentData(ctx, coursePhaseID, oldSchemaID)
	if err != nil {
		return err
	}
	if hasData {
		log.WithFields(log.Fields{
			"coursePhaseID": coursePhaseID,
			"oldSchemaID":   oldSchemaID,
			"newSchemaID":   newSchemaID,
		}).Error("Cannot change schema - assessment or evaluation data exists")
		return ErrCannotChangeSchemaWithData
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	// Get current config to determine which schema field to update
	config, err := qtx.GetCoursePhaseConfig(ctx, coursePhaseID)
	if err != nil {
		log.WithError(err).Error("Failed to get course phase config")
		return errors.New("failed to get course phase config")
	}
	updatedAny := false

	if oldSchemaID == config.AssessmentSchemaID {
		err = qtx.UpdateCoursePhaseConfigAssessmentSchema(ctx, db.UpdateCoursePhaseConfigAssessmentSchemaParams{
			CoursePhaseID:      coursePhaseID,
			AssessmentSchemaID: newSchemaID,
		})
		if err != nil {
			log.WithError(err).Error("Failed to update assessment schema reference")
			return err
		}
		updatedAny = true
	}

	if oldSchemaID == config.SelfEvaluationSchema {
		err = qtx.UpdateCoursePhaseConfigSelfEvaluationSchema(ctx, db.UpdateCoursePhaseConfigSelfEvaluationSchemaParams{
			CoursePhaseID:        coursePhaseID,
			SelfEvaluationSchema: newSchemaID,
		})
		if err != nil {
			log.WithError(err).Error("Failed to update self evaluation schema reference")
			return err
		}
		updatedAny = true
	}

	if oldSchemaID == config.PeerEvaluationSchema {
		err = qtx.UpdateCoursePhaseConfigPeerEvaluationSchema(ctx, db.UpdateCoursePhaseConfigPeerEvaluationSchemaParams{
			CoursePhaseID:        coursePhaseID,
			PeerEvaluationSchema: newSchemaID,
		})
		if err != nil {
			log.WithError(err).Error("Failed to update peer evaluation schema reference")
			return err
		}
		updatedAny = true
	}

	if oldSchemaID == config.TutorEvaluationSchema {
		err = qtx.UpdateCoursePhaseConfigTutorEvaluationSchema(ctx, db.UpdateCoursePhaseConfigTutorEvaluationSchemaParams{
			CoursePhaseID:         coursePhaseID,
			TutorEvaluationSchema: newSchemaID,
		})
		if err != nil {
			log.WithError(err).Error("Failed to update tutor evaluation schema reference")
			return err
		}
		updatedAny = true
	}

	if !updatedAny {
		log.WithFields(log.Fields{
			"oldSchemaID":   oldSchemaID,
			"coursePhaseID": coursePhaseID,
		}).Error("Old schema ID does not match any schema field in course phase config")
		return errors.New("old schema ID does not match any schema field in course phase config")
	}

	return tx.Commit(ctx)
}
