package actionItem

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/actionItem/actionItemDTO"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig/coursePhaseConfigDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/teamScope"
	log "github.com/sirupsen/logrus"
)

var ErrActionItemNotFound = errors.New("action item not found")

type assessmentCompletionProvider interface {
	CheckAssessmentIsEditable(ctx context.Context, qtx *db.Queries, courseParticipationID, coursePhaseID uuid.UUID) error
	CheckAssessmentCompletionExists(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (bool, error)
	GetAssessmentCompletion(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (db.AssessmentCompletion, error)
}

type coursePhaseConfigProvider interface {
	GetCoursePhaseConfig(ctx context.Context, coursePhaseID uuid.UUID) (coursePhaseConfigDTO.CoursePhaseConfig, error)
}

type ActionItemService struct {
	queries              db.Queries
	assessmentCompletion assessmentCompletionProvider
	coursePhaseConfig    coursePhaseConfigProvider
	checkParticipant     coursePhaseConfig.ParticipantChecker
}

func NewActionItemService(queries db.Queries, assessmentCompletion assessmentCompletionProvider, coursePhaseConfig coursePhaseConfigProvider, checkParticipant coursePhaseConfig.ParticipantChecker) *ActionItemService {
	return &ActionItemService{
		queries:              queries,
		assessmentCompletion: assessmentCompletion,
		coursePhaseConfig:    coursePhaseConfig,
		checkParticipant:     checkParticipant,
	}
}

func (s *ActionItemService) GetActionItem(ctx context.Context, coursePhaseID, actionItemID uuid.UUID) (*actionItemDTO.ActionItem, error) {
	actionItem, err := s.queries.GetActionItem(ctx, db.GetActionItemParams{ID: actionItemID, CoursePhaseID: coursePhaseID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrActionItemNotFound
	}
	if err != nil {
		log.Error("could not get action item: ", err)
		return nil, errors.New("could not get action item")
	}
	dto := actionItemDTO.MapDBActionItemToActionItemDTO(actionItem)
	return &dto, nil
}

func (s *ActionItemService) ListActionItemsForCoursePhase(ctx context.Context, coursePhaseID uuid.UUID) ([]actionItemDTO.ActionItem, error) {
	actionItems, err := s.queries.ListActionItemsForCoursePhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not list action items for course phase: ", err)
		return nil, errors.New("could not list action items for course phase")
	}
	return actionItemDTO.GetActionItemDTOsFromDBModels(actionItems), nil
}

func (s *ActionItemService) GetAllActionItemsForCoursePhaseCommunication(ctx context.Context, coursePhaseID uuid.UUID) ([]actionItemDTO.ActionItemWithParticipation, error) {
	actionItems, err := s.queries.GetAllActionItemsForCoursePhaseCommunication(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not list action items for course phase: ", err)
		return nil, errors.New("could not list action items for course phase")
	}
	return actionItemDTO.GetActionItemsFromDBActionItemsWithParticipation(actionItems), nil
}

func (s *ActionItemService) GetStudentActionItemsForCoursePhaseCommunication(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) ([]string, error) {
	actionItems, err := s.queries.GetStudentActionItemsForCoursePhaseCommunication(ctx, db.GetStudentActionItemsForCoursePhaseCommunicationParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not list action items for student in phase: ", err)
		return nil, errors.New("could not list action items for student in phase")
	}
	return actionItems, nil
}

func (s *ActionItemService) CreateActionItem(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, req actionItemDTO.CreateActionItemRequest) error {
	err := s.checkParticipant(ctx, authHeader, coursePhaseID, req.CourseParticipationID)
	if err != nil {
		return err
	}
	err = s.assessmentCompletion.CheckAssessmentIsEditable(ctx, &s.queries, req.CourseParticipationID, coursePhaseID)
	if err != nil {
		return err
	}
	err = s.queries.CreateActionItem(ctx, req.GetDBModel(coursePhaseID))
	if err != nil {
		log.Error("could not create action item: ", err)
		return errors.New("could not create action item")
	}
	return nil
}

func (s *ActionItemService) UpdateActionItem(ctx context.Context, coursePhaseID uuid.UUID, req actionItemDTO.UpdateActionItemRequest) error {
	err := s.assessmentCompletion.CheckAssessmentIsEditable(ctx, &s.queries, req.CourseParticipationID, coursePhaseID)
	if err != nil {
		return err
	}
	rows, err := s.queries.UpdateActionItem(ctx, req.GetDBModel(coursePhaseID))
	if err != nil {
		log.Error("could not update action item: ", err)
		return errors.New("could not update action item")
	}
	if rows == 0 {
		return ErrActionItemNotFound
	}
	return nil
}

func (s *ActionItemService) DeleteActionItem(ctx context.Context, coursePhaseID, actionItemID uuid.UUID, scope teamScope.Scope) error {
	actionItem, err := s.GetActionItem(ctx, coursePhaseID, actionItemID)
	if err != nil {
		return err
	}
	if !scope.Allows(actionItem.CourseParticipationID) {
		return teamScope.ErrOutsideScope
	}

	err = s.assessmentCompletion.CheckAssessmentIsEditable(ctx, &s.queries, actionItem.CourseParticipationID, coursePhaseID)
	if err != nil {
		return err
	}

	err = s.queries.DeleteActionItem(ctx, db.DeleteActionItemParams{ID: actionItemID, CoursePhaseID: coursePhaseID})
	if err != nil {
		log.Error("could not delete action item: ", err)
		return errors.New("could not delete action item")
	}
	return nil
}

func (s *ActionItemService) ListActionItemsForStudentInPhase(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) ([]actionItemDTO.ActionItem, error) {
	actionItems, err := s.queries.ListActionItemsForStudentInPhase(ctx, db.ListActionItemsForStudentInPhaseParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not list action items for student in phase: ", err)
		return nil, errors.New("could not list action items for student in phase")
	}
	return actionItemDTO.GetActionItemDTOsFromDBModels(actionItems), nil
}

func (s *ActionItemService) CountActionItemsForStudentInPhase(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (int64, error) {
	count, err := s.queries.CountActionItemsForStudentInPhase(ctx, db.CountActionItemsForStudentInPhaseParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not count action items for student in phase: ", err)
		return 0, errors.New("could not count action items for student in phase")
	}
	return count, nil
}

func (s *ActionItemService) GetPreviousAssessment(ctx context.Context, authHeader string, courseParticipationID, coursePhaseID uuid.UUID) (actionItemDTO.PreviousAssessment, bool, error) {
	earlierPhases, err := fetchEarlierPhaseIDs(authHeader, coursePhaseID)
	if err != nil {
		log.Error("could not fetch the course phase order: ", err)
		return actionItemDTO.PreviousAssessment{}, false, ErrPhaseOrderLookup
	}
	if len(earlierPhases) == 0 {
		return actionItemDTO.PreviousAssessment{}, false, nil
	}

	completions, err := s.queries.ListCompletedAssessmentPhasesForParticipant(ctx, db.ListCompletedAssessmentPhasesForParticipantParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseIds:        earlierPhases,
	})
	if err != nil {
		log.Error("could not list completed assessments for student: ", err)
		return actionItemDTO.PreviousAssessment{}, false, errors.New("could not list completed assessments for student")
	}
	completedAt := make(map[uuid.UUID]pgtype.Timestamptz, len(completions))
	for _, completion := range completions {
		completedAt[completion.CoursePhaseID] = completion.CompletedAt
	}

	for _, phaseID := range earlierPhases {
		at, completed := completedAt[phaseID]
		if !completed {
			continue
		}
		actionItems, err := s.ListActionItemsForStudentInPhase(ctx, courseParticipationID, phaseID)
		if err != nil {
			return actionItemDTO.PreviousAssessment{}, false, err
		}
		return actionItemDTO.PreviousAssessment{CoursePhaseID: phaseID, CompletedAt: at, ActionItems: actionItems}, true, nil
	}
	return actionItemDTO.PreviousAssessment{}, false, nil
}
