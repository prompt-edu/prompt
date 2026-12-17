package assessmentSchemas

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentSchemas/assessmentSchemaDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
)

type AssessmentSchemaService struct {
	queries db.Queries
	conn    *pgxpool.Pool
}

var ErrSchemaNotAccessible = errors.New("assessment schema is not accessible for this course phase")
var ErrSchemaNotFound = errors.New("assessment schema not found")

func NewAssessmentSchemaService(queries db.Queries, conn *pgxpool.Pool) *AssessmentSchemaService {
	return &AssessmentSchemaService{
		queries: queries,
		conn:    conn,
	}
}

func (s *AssessmentSchemaService) CreateAssessmentSchema(ctx context.Context, req assessmentSchemaDTO.CreateAssessmentSchemaRequest) (assessmentSchemaDTO.AssessmentSchema, error) {
	return s.insertAssessmentSchema(ctx, pgtype.UUID{Valid: false}, req)
}

func (s *AssessmentSchemaService) CreateAssessmentSchemaForCoursePhase(
	ctx context.Context,
	coursePhaseID uuid.UUID,
	req assessmentSchemaDTO.CreateAssessmentSchemaRequest,
) (assessmentSchemaDTO.AssessmentSchema, error) {
	return s.insertAssessmentSchema(ctx, pgtype.UUID{Bytes: coursePhaseID, Valid: true}, req)
}

func (s *AssessmentSchemaService) insertAssessmentSchema(
	ctx context.Context,
	sourcePhaseID pgtype.UUID,
	req assessmentSchemaDTO.CreateAssessmentSchemaRequest,
) (assessmentSchemaDTO.AssessmentSchema, error) {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, fmt.Errorf("failed to begin assessment schema creation: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	schemaID := uuid.New()

	var description pgtype.Text
	if req.Description != "" {
		description = pgtype.Text{String: req.Description, Valid: true}
	}

	err = qtx.CreateAssessmentSchema(ctx, db.CreateAssessmentSchemaParams{
		ID:            schemaID,
		Name:          req.Name,
		Description:   description,
		SourcePhaseID: sourcePhaseID,
	})
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, fmt.Errorf("failed to create assessment schema: %w", err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, fmt.Errorf("failed to commit assessment schema creation: %w", err)
	}

	// Fetch the created schema
	schema, err := s.GetAssessmentSchema(ctx, schemaID)
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, err
	}

	return schema, nil
}

func (s *AssessmentSchemaService) GetAssessmentSchema(ctx context.Context, schemaID uuid.UUID) (assessmentSchemaDTO.AssessmentSchema, error) {
	schema, err := s.queries.GetAssessmentSchema(ctx, schemaID)
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, fmt.Errorf("failed to get assessment schema: %w", err)
	}

	return assessmentSchemaDTO.MapDBAssessmentSchemaToDTOAssessmentSchema(schema), nil
}

func (s *AssessmentSchemaService) ListAssessmentSchemas(ctx context.Context) ([]assessmentSchemaDTO.AssessmentSchema, error) {
	schemas, err := s.queries.ListAssessmentSchemas(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list assessment schemas: %w", err)
	}

	result := make([]assessmentSchemaDTO.AssessmentSchema, len(schemas))
	for i, schema := range schemas {
		result[i] = assessmentSchemaDTO.MapDBAssessmentSchemaToDTOAssessmentSchema(schema)
	}

	return result, nil
}

func (s *AssessmentSchemaService) ListAssessmentSchemasForCoursePhase(
	ctx context.Context,
	coursePhaseID uuid.UUID,
) ([]assessmentSchemaDTO.AssessmentSchema, error) {
	schemas, err := s.queries.ListAssessmentSchemasForCoursePhase(
		ctx,
		pgtype.UUID{Bytes: coursePhaseID, Valid: true},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to list accessible assessment schemas: %w", err)
	}

	result := make([]assessmentSchemaDTO.AssessmentSchema, len(schemas))
	for i, schema := range schemas {
		result[i] = assessmentSchemaDTO.MapDBAssessmentSchemaToDTOAssessmentSchema(schema)
		owned := schema.SourcePhaseID.Valid && schema.SourcePhaseID.Bytes == coursePhaseID
		result[i].IsOwnedByCurrentPhase = &owned
	}

	return result, nil
}

func (s *AssessmentSchemaService) CheckSchemaAccessibleForCoursePhase(
	ctx context.Context,
	coursePhaseID uuid.UUID,
	schemaID uuid.UUID,
) (bool, error) {
	isAccessible, err := s.queries.CheckSchemaAccessibleForCoursePhase(
		ctx,
		db.CheckSchemaAccessibleForCoursePhaseParams{
			CoursePhaseID: pgtype.UUID{Bytes: coursePhaseID, Valid: true},
			SchemaID:      schemaID,
		},
	)
	if err != nil {
		return false, fmt.Errorf("failed to check schema accessibility: %w", err)
	}

	return isAccessible, nil
}

func (s *AssessmentSchemaService) GetAssessmentSchemaForCoursePhase(
	ctx context.Context,
	coursePhaseID uuid.UUID,
	schemaID uuid.UUID,
) (assessmentSchemaDTO.AssessmentSchema, error) {
	isAccessible, err := s.CheckSchemaAccessibleForCoursePhase(ctx, coursePhaseID, schemaID)
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, err
	}
	if !isAccessible {
		return assessmentSchemaDTO.AssessmentSchema{}, ErrSchemaNotAccessible
	}

	return s.GetAssessmentSchema(ctx, schemaID)
}

func (s *AssessmentSchemaService) UpdateAssessmentSchema(ctx context.Context, coursePhaseID uuid.UUID, schemaID uuid.UUID, req assessmentSchemaDTO.UpdateAssessmentSchemaRequest, isAdmin bool) error {
	if !isAdmin {
		isOwner, err := s.CheckSchemaOwnership(ctx, schemaID, coursePhaseID)
		if err != nil {
			return err
		}
		if !isOwner {
			return ErrSchemaNotAccessible
		}
	}

	var description pgtype.Text
	if req.Description != "" {
		description = pgtype.Text{String: req.Description, Valid: true}
	}

	rows, err := s.queries.UpdateAssessmentSchema(ctx, db.UpdateAssessmentSchemaParams{
		ID:          schemaID,
		Name:        req.Name,
		Description: description,
	})
	if err != nil {
		return fmt.Errorf("failed to update assessment schema: %w", err)
	}
	if rows == 0 {
		return ErrSchemaNotFound
	}

	return nil
}

func (s *AssessmentSchemaService) DeleteAssessmentSchema(ctx context.Context, schemaID uuid.UUID) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin assessment schema deletion: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	err = qtx.DeleteAssessmentSchema(ctx, schemaID)
	if err != nil {
		return fmt.Errorf("failed to delete assessment schema: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit assessment schema deletion: %w", err)
	}
	return nil
}

func (s *AssessmentSchemaService) GetCoursePhasesByAssessmentSchema(ctx context.Context, assessmentSchemaID uuid.UUID) ([]uuid.UUID, error) {
	coursePhaseIDs, err := s.queries.GetCoursePhasesByAssessmentSchema(ctx, assessmentSchemaID)
	if err != nil {
		return nil, fmt.Errorf("failed to get course phases by assessment schema: %w", err)
	}

	return coursePhaseIDs, nil
}

func (s *AssessmentSchemaService) CheckSchemaUsageInOtherPhases(ctx context.Context, schemaID uuid.UUID, currentCoursePhaseID uuid.UUID) (bool, error) {
	used, err := s.queries.CheckAssessmentSchemaUsageInOtherPhases(ctx, db.CheckAssessmentSchemaUsageInOtherPhasesParams{
		AssessmentSchemaID: schemaID,
		CoursePhaseID:      currentCoursePhaseID,
	})
	if err != nil {
		return false, fmt.Errorf("failed to check schema usage in other phases: %w", err)
	}

	return used, nil
}

func (s *AssessmentSchemaService) CopyAssessmentSchema(
	ctx context.Context,
	coursePhaseID uuid.UUID,
	sourceSchemaID uuid.UUID,
	courseIdentifierPrefix string,
) (assessmentSchemaDTO.AssessmentSchema, error) {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, fmt.Errorf("failed to begin assessment schema copy: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	copiedSchema, err := qtx.CopyAssessmentSchema(ctx, db.CopyAssessmentSchemaParams{
		CoursePhaseID:          pgtype.UUID{Bytes: coursePhaseID, Valid: true},
		SourceSchemaID:         sourceSchemaID,
		CourseIdentifierPrefix: pgtype.Text{String: courseIdentifierPrefix, Valid: true},
	})
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, fmt.Errorf("failed to copy assessment schema: %w", err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return assessmentSchemaDTO.AssessmentSchema{}, fmt.Errorf("failed to commit assessment schema copy: %w", err)
	}

	schema := assessmentSchemaDTO.MapDBAssessmentSchemaToDTOAssessmentSchema(db.AssessmentSchema(copiedSchema))

	return schema, nil
}

func (s *AssessmentSchemaService) CheckSchemaOwnership(ctx context.Context, schemaID uuid.UUID, coursePhaseID uuid.UUID) (bool, error) {
	isOwner, err := s.queries.CheckSchemaOwnership(ctx, db.CheckSchemaOwnershipParams{
		ID:            schemaID,
		SourcePhaseID: pgtype.UUID{Bytes: coursePhaseID, Valid: true},
	})
	if err != nil {
		return false, fmt.Errorf("failed to check schema ownership: %w", err)
	}

	return isOwner, nil
}

func (s *AssessmentSchemaService) GetConsumerPhases(ctx context.Context, schemaID uuid.UUID, ownerPhaseID uuid.UUID) ([]uuid.UUID, error) {
	phases, err := s.queries.GetConsumerPhases(ctx, db.GetConsumerPhasesParams{
		AssessmentSchemaID: schemaID,
		CoursePhaseID:      ownerPhaseID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get consumer phases: %w", err)
	}

	return phases, nil
}

func (s *AssessmentSchemaService) CheckPhaseHasAssessmentData(ctx context.Context, phaseID uuid.UUID, schemaID uuid.UUID) (bool, error) {
	hasData, err := s.queries.CheckPhaseHasAssessmentData(ctx, db.CheckPhaseHasAssessmentDataParams{
		CoursePhaseID:      phaseID,
		AssessmentSchemaID: schemaID,
	})
	if err != nil {
		return false, fmt.Errorf("failed to check if phase has assessment data: %w", err)
	}

	return hasData.Bool, nil
}

func (s *AssessmentSchemaService) UpdateAssessmentAndEvaluationCompetencies(ctx context.Context, coursePhaseID uuid.UUID, oldCompetencyID uuid.UUID, newCompetencyID uuid.UUID) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin competency update: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	err = qtx.UpdateAssessmentCompetencies(ctx, db.UpdateAssessmentCompetenciesParams{
		CoursePhaseID:  coursePhaseID,
		CompetencyID:   oldCompetencyID,
		CompetencyID_2: newCompetencyID,
	})
	if err != nil {
		return fmt.Errorf("failed to update assessment competencies: %w", err)
	}

	err = qtx.UpdateIndependentAssessmentCompetencies(ctx, db.UpdateIndependentAssessmentCompetenciesParams{
		CoursePhaseID:  coursePhaseID,
		CompetencyID:   oldCompetencyID,
		CompetencyID_2: newCompetencyID,
	})
	if err != nil {
		return fmt.Errorf("failed to update independent assessment competencies: %w", err)
	}

	err = qtx.UpdateEvaluationCompetencies(ctx, db.UpdateEvaluationCompetenciesParams{
		CoursePhaseID:  coursePhaseID,
		CompetencyID:   oldCompetencyID,
		CompetencyID_2: newCompetencyID,
	})
	if err != nil {
		return fmt.Errorf("failed to update evaluation competencies: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit competency update: %w", err)
	}
	return nil
}

// UpdateCategoryAssessmentCategory remaps category_assessment rows in coursePhaseID
// from oldCategoryID to newCategoryID. Called during a schema clone so that
// per-category student comments survive the remap.
func (s *AssessmentSchemaService) UpdateCategoryAssessmentCategory(ctx context.Context, coursePhaseID uuid.UUID, oldCategoryID uuid.UUID, newCategoryID uuid.UUID) error {
	err := s.queries.UpdateCategoryAssessmentCategories(ctx, db.UpdateCategoryAssessmentCategoriesParams{
		CoursePhaseID: coursePhaseID,
		CategoryID:    oldCategoryID,
		CategoryID_2:  newCategoryID,
	})
	if err != nil {
		return fmt.Errorf("failed to update category_assessment categories: %w", err)
	}
	return nil
}
