package allocation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/team_allocation/allocation/allocationDTO"
	"github.com/prompt-edu/prompt/servers/team_allocation/coreRequests"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	log "github.com/sirupsen/logrus"
)

// foreignKeyViolationCode is the PostgreSQL SQLSTATE raised when the target team
// disappears between the phase check and the write.
const foreignKeyViolationCode = "23503"

var (
	ErrAllocationNotFound    = errors.New("allocation not found")
	ErrParticipantNotInPhase = errors.New("course participation is not part of this course phase")
	ErrInvalidTeamForPhase   = errors.New("team does not belong to this course phase")
	ErrParticipantLookup     = errors.New("could not verify course participation")
)

// participantResolver returns the participants of a course phase keyed by course
// participation ID. It is a field on the service so tests can stub the core call.
type participantResolver func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, error)

// DefaultParticipantResolver resolves participants against the core service.
func DefaultParticipantResolver() participantResolver {
	return func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, error) {
		return coreRequests.GetCoursePhaseParticipants(ctx, sdkUtils.GetCoreUrl(), authHeader, coursePhaseID)
	}
}

type AllocationService struct {
	queries             db.Queries
	conn                *pgxpool.Pool
	resolveParticipants participantResolver
}

func NewAllocationService(queries db.Queries, conn *pgxpool.Pool) *AllocationService {
	return &AllocationService{
		queries:             queries,
		conn:                conn,
		resolveParticipants: DefaultParticipantResolver(),
	}
}

func (s *AllocationService) GetAllAllocations(ctx context.Context, coursePhaseID uuid.UUID) ([]allocationDTO.AllocationWithParticipation, error) {
	dbAllocations, err := s.queries.GetAllocationsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("Error fetching allocations from database: ", err)
		return []allocationDTO.AllocationWithParticipation{}, err
	}
	allocations := allocationDTO.GetAllocationsFromDBModels(dbAllocations)

	return allocations, nil
}

func (s *AllocationService) GetAllocationByCourseParticipationID(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (uuid.UUID, error) {
	allocation, err := s.queries.GetAllocationForStudent(ctx, db.GetAllocationForStudentParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		// A participant without an allocation is an expected answer, not a failure.
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Error("Error fetching allocation from database: ", err)
		}
		return uuid.Nil, err
	}

	return allocation.TeamID, nil
}

// UpsertAllocation assigns a participant to a team.
func (s *AllocationService) UpsertAllocation(ctx context.Context, authHeader string, coursePhaseID, courseParticipationID, teamID uuid.UUID) error {
	participants, err := s.resolveParticipants(ctx, authHeader, coursePhaseID)
	if err != nil {
		log.Error("could not fetch course phase participants from core: ", err)
		return ErrParticipantLookup
	}

	participant, isParticipant := participants[courseParticipationID]
	if !isParticipant {
		return ErrParticipantNotInPhase
	}

	if _, err := s.queries.GetTeamByCoursePhaseAndTeamID(ctx, db.GetTeamByCoursePhaseAndTeamIDParams{
		ID:            teamID,
		CoursePhaseID: coursePhaseID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidTeamForPhase
		}
		log.Error("could not verify the team of the course phase: ", err)
		return fmt.Errorf("could not verify the team of the course phase: %w", err)
	}

	err = s.queries.UpsertAllocationForParticipant(ctx, db.UpsertAllocationForParticipantParams{
		ID:                    uuid.New(),
		CourseParticipationID: courseParticipationID,
		TeamID:                teamID,
		CoursePhaseID:         coursePhaseID,
		StudentFirstName:      participant.FirstName,
		StudentLastName:       participant.LastName,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolationCode {
			return ErrInvalidTeamForPhase
		}
		log.Error("could not store the allocation: ", err)
		return fmt.Errorf("could not store the allocation: %w", err)
	}
	return nil
}

// DeleteAllocation removes a participant's allocation.
func (s *AllocationService) DeleteAllocation(ctx context.Context, coursePhaseID, courseParticipationID uuid.UUID) error {
	rows, err := s.queries.DeleteAllocationForParticipant(ctx, db.DeleteAllocationForParticipantParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not delete the allocation: ", err)
		return fmt.Errorf("could not delete the allocation: %w", err)
	}
	if rows == 0 {
		return ErrAllocationNotFound
	}
	return nil
}
