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
type participantResolver func(authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, error)

// DefaultParticipantResolver resolves participants against the core service.
func DefaultParticipantResolver() participantResolver {
	return func(authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, error) {
		return coreRequests.GetCoursePhaseParticipants(sdkUtils.GetCoreUrl(), authHeader, coursePhaseID)
	}
}

// draftSync keeps the matching draft in step with allocations changed here.
type draftSync interface {
	SetAllocation(ctx context.Context, coursePhaseID, courseParticipationID uuid.UUID, teamID *uuid.UUID, actorName string, write func(qtx *db.Queries) error) error
}

type AllocationService struct {
	queries             db.Queries
	conn                *pgxpool.Pool
	matching            draftSync
	resolveParticipants participantResolver
}

func NewAllocationService(queries db.Queries, conn *pgxpool.Pool, matching draftSync) *AllocationService {
	return &AllocationService{
		queries:             queries,
		conn:                conn,
		matching:            matching,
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

// GetPublishedAllocations returns the team placements of the last publish, which is all a student
// may see.
func (s *AllocationService) GetPublishedAllocations(ctx context.Context, coursePhaseID uuid.UUID) ([]allocationDTO.AllocationWithParticipation, error) {
	placements, err := s.queries.GetPublishedPlacements(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not load the published placements: %w", err)
	}
	allocations := make([]allocationDTO.AllocationWithParticipation, 0, len(placements))
	for _, placement := range placements {
		if placement.TeamID.Valid {
			allocations = append(allocations, allocationDTO.AllocationWithParticipation{
				CourseParticipationID: placement.CourseParticipationID,
				TeamAllocation:        uuid.UUID(placement.TeamID.Bytes),
			})
		}
	}
	return allocations, nil
}

// GetPublishedAllocation returns a participant's published team, or pgx.ErrNoRows without one.
func (s *AllocationService) GetPublishedAllocation(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (uuid.UUID, error) {
	placement, err := s.queries.GetPublishedPlacement(ctx, db.GetPublishedPlacementParams{
		CoursePhaseID:         coursePhaseID,
		CourseParticipationID: courseParticipationID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	if !placement.TeamID.Valid {
		return uuid.Nil, pgx.ErrNoRows
	}
	return uuid.UUID(placement.TeamID.Bytes), nil
}

// UpsertAllocation assigns a participant to a team, in the saved state and the matching draft.
func (s *AllocationService) UpsertAllocation(ctx context.Context, authHeader, actorName string, coursePhaseID, courseParticipationID, teamID uuid.UUID) error {
	participants, err := s.resolveParticipants(authHeader, coursePhaseID)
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

	return s.matching.SetAllocation(ctx, coursePhaseID, courseParticipationID, &teamID, actorName, func(qtx *db.Queries) error {
		err := qtx.UpsertAllocationForParticipant(ctx, db.UpsertAllocationForParticipantParams{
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
	})
}

// DeleteAllocation removes a participant's allocation and moves them to the pool of the draft.
func (s *AllocationService) DeleteAllocation(ctx context.Context, actorName string, coursePhaseID, courseParticipationID uuid.UUID) error {
	return s.matching.SetAllocation(ctx, coursePhaseID, courseParticipationID, nil, actorName, func(qtx *db.Queries) error {
		rows, err := qtx.DeleteAllocationForParticipant(ctx, db.DeleteAllocationForParticipantParams{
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
	})
}
