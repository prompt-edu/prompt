package evaluations

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentType"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/scoreLevel/scoreLevelDTO"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig/coursePhaseConfigDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations/evaluationDTO"
	log "github.com/sirupsen/logrus"
)

var ErrEvaluationNotFound = errors.New("evaluation not found")
var ErrNotEvaluationAuthor = errors.New("you are not the author of this evaluation")
var ErrCompetencyNotInEvaluationSchema = errors.New("competency is not part of this evaluation's schema")

type evaluationCompletionProvider interface {
	CheckEvaluationIsEditable(ctx context.Context, qtx *db.Queries, authHeader string, courseParticipationID, coursePhaseID, authorCourseParticipationID uuid.UUID, evaluationType assessmentType.AssessmentType) error
}

type coursePhaseConfigProvider interface {
	GetStoredCoursePhaseConfig(ctx context.Context, coursePhaseID uuid.UUID) (coursePhaseConfigDTO.CoursePhaseConfig, error)
}

// OwnTutorResolver returns the tutor id the caller has in the phase providing the teams, and
// whether the caller is a tutor there at all.
type OwnTutorResolver func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (tutorID uuid.UUID, found bool, err error)

type EvaluationService struct {
	queries              db.Queries
	conn                 *pgxpool.Pool
	evaluationCompletion evaluationCompletionProvider
	coursePhaseConfig    coursePhaseConfigProvider
	resolveOwnTutor      OwnTutorResolver
}

func NewEvaluationService(queries db.Queries, conn *pgxpool.Pool, evaluationCompletion evaluationCompletionProvider, coursePhaseConfig coursePhaseConfigProvider, resolveOwnTutor OwnTutorResolver) *EvaluationService {
	return &EvaluationService{
		queries:              queries,
		conn:                 conn,
		evaluationCompletion: evaluationCompletion,
		coursePhaseConfig:    coursePhaseConfig,
		resolveOwnTutor:      resolveOwnTutor,
	}
}

func (s *EvaluationService) CreateOrUpdateEvaluation(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, req evaluationDTO.CreateOrUpdateEvaluationRequest) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		log.Error("could not begin evaluation creation/update transaction: ", err)
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	err = s.evaluationCompletion.CheckEvaluationIsEditable(ctx, qtx, authHeader, req.CourseParticipationID, coursePhaseID, req.AuthorCourseParticipationID, req.Type)
	if err != nil {
		return err
	}

	if err := checkCompetencyInEvaluationSchema(ctx, qtx, req.CompetencyID, coursePhaseID, req.Type); err != nil {
		return err
	}

	err = qtx.CreateOrUpdateEvaluation(ctx, db.CreateOrUpdateEvaluationParams{
		CourseParticipationID:       req.CourseParticipationID,
		CoursePhaseID:               coursePhaseID,
		CompetencyID:                req.CompetencyID,
		ScoreLevel:                  scoreLevelDTO.MapDTOtoDBScoreLevel(req.ScoreLevel),
		AuthorCourseParticipationID: req.AuthorCourseParticipationID,
		Type:                        assessmentType.MapDTOtoDBAssessmentType(req.Type),
	})
	if err != nil {
		log.Error("could not create or update evaluation: ", err)
		return errors.New("could not create or update evaluation")
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error(err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// checkCompetencyInEvaluationSchema rejects a competency that does not belong to the schema the
// course phase uses for this evaluation type.
func checkCompetencyInEvaluationSchema(ctx context.Context, qtx *db.Queries, competencyID, coursePhaseID uuid.UUID, evaluationType assessmentType.AssessmentType) error {
	schemaID, err := qtx.GetAssessmentSchemaIDByCompetency(ctx, competencyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCompetencyNotInEvaluationSchema
	}
	if err != nil {
		log.Error("could not get assessment schema of competency: ", err)
		return errors.New("could not get assessment schema of competency")
	}

	config, err := qtx.GetCoursePhaseConfig(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get course phase config: ", err)
		return errors.New("could not get course phase config")
	}
	expected := map[assessmentType.AssessmentType]uuid.UUID{
		assessmentType.Self:  config.SelfEvaluationSchema,
		assessmentType.Peer:  config.PeerEvaluationSchema,
		assessmentType.Tutor: config.TutorEvaluationSchema,
	}[evaluationType]
	if expected == uuid.Nil || schemaID != expected {
		return ErrCompetencyNotInEvaluationSchema
	}
	return nil
}

func (s *EvaluationService) DeleteEvaluation(ctx context.Context, authHeader string, id, coursePhaseID, authorCourseParticipationID uuid.UUID) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		log.Error("could not begin evaluation deletion transaction: ", err)
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	evaluation, err := qtx.GetEvaluationByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrEvaluationNotFound
		}
		log.Error("could not get evaluation by ID: ", err)
		return errors.New("could not get evaluation by ID")
	}

	if evaluation.CoursePhaseID != coursePhaseID {
		return ErrEvaluationNotFound
	}
	if evaluation.AuthorCourseParticipationID != authorCourseParticipationID {
		return ErrNotEvaluationAuthor
	}

	err = s.evaluationCompletion.CheckEvaluationIsEditable(ctx, qtx, authHeader, evaluation.CourseParticipationID, evaluation.CoursePhaseID, evaluation.AuthorCourseParticipationID, assessmentType.MapDBAssessmentTypeToDTO(evaluation.Type))
	if err != nil {
		return err
	}

	rows, err := qtx.DeleteEvaluation(ctx, db.DeleteEvaluationParams{
		ID:                          id,
		CoursePhaseID:               coursePhaseID,
		AuthorCourseParticipationID: authorCourseParticipationID,
	})
	if err != nil {
		log.Error("could not delete evaluation: ", err)
		return errors.New("could not delete evaluation")
	}
	if rows == 0 {
		return ErrEvaluationNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error(err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (s *EvaluationService) GetEvaluationsByPhase(ctx context.Context, coursePhaseID uuid.UUID) ([]evaluationDTO.Evaluation, error) {
	evaluations, err := s.queries.GetEvaluationsByPhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get evaluations by phase: ", err)
		return nil, errors.New("could not get evaluations by phase")
	}
	return evaluationDTO.MapToEvaluationDTOs(evaluations), nil
}

func (s *EvaluationService) GetEvaluationsForParticipantInPhase(ctx context.Context, courseParticipationID uuid.UUID, coursePhaseID uuid.UUID) ([]evaluationDTO.Evaluation, error) {
	evaluations, err := s.queries.GetEvaluationsForParticipantInPhase(ctx, db.GetEvaluationsForParticipantInPhaseParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not get evaluations for participant in phase: ", err)
		return nil, errors.New("could not get evaluations for participant in phase")
	}
	return evaluationDTO.MapToEvaluationDTOs(evaluations), nil
}

func (s *EvaluationService) GetEvaluationsForParticipantInPhaseByType(ctx context.Context, courseParticipationID uuid.UUID, coursePhaseID uuid.UUID, evalType assessmentType.AssessmentType) ([]evaluationDTO.Evaluation, error) {
	evaluations, err := s.queries.GetEvaluationsForParticipantInPhaseByType(ctx, db.GetEvaluationsForParticipantInPhaseByTypeParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
		Type:                  assessmentType.MapDTOtoDBAssessmentType(evalType),
	})
	if err != nil {
		log.Error("could not get evaluations for participant in phase by type: ", err)
		return nil, errors.New("could not get evaluations for participant in phase by type")
	}
	return evaluationDTO.MapToEvaluationDTOs(evaluations), nil
}

func (s *EvaluationService) GetEvaluationsForTutorInPhase(ctx context.Context, courseParticipationID uuid.UUID, coursePhaseID uuid.UUID) ([]evaluationDTO.Evaluation, error) {
	evaluations, err := s.queries.GetEvaluationsForTutorInPhase(ctx, db.GetEvaluationsForTutorInPhaseParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not get evaluations for tutor in phase: ", err)
		return nil, errors.New("could not get evaluations for tutor in phase")
	}
	return evaluationDTO.MapToEvaluationDTOs(evaluations), nil
}

func (s *EvaluationService) GetEvaluationsForAuthorInPhase(ctx context.Context, courseParticipationID uuid.UUID, coursePhaseID uuid.UUID) ([]evaluationDTO.Evaluation, error) {
	evaluations, err := s.queries.GetEvaluationsForAuthorInPhase(ctx, db.GetEvaluationsForAuthorInPhaseParams{
		AuthorCourseParticipationID: courseParticipationID,
		CoursePhaseID:               coursePhaseID,
	})
	if err != nil {
		log.Error("could not get evaluations for author in phase: ", err)
		return nil, errors.New("could not get evaluations for author in phase")
	}
	return evaluationDTO.MapToEvaluationDTOs(evaluations), nil
}

func (s *EvaluationService) GetEvaluationByID(ctx context.Context, id uuid.UUID) (evaluationDTO.Evaluation, error) {
	evaluation, err := s.queries.GetEvaluationByID(ctx, id)
	if err != nil {
		log.Error("could not get evaluation by ID: ", err)
		return evaluationDTO.Evaluation{}, errors.New("could not get evaluation by ID")
	}
	return evaluationDTO.MapDBToEvaluationDTO(evaluation), nil
}
