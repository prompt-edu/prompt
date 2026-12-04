package matching

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

// place is where a student is in one of the three states (draft, saved, published). The zero value
// is "not placed".
type place struct {
	team     uuid.UUID
	waitlist int32
}

func (p place) inTeam() bool     { return p.team != uuid.Nil }
func (p place) waitlisted() bool { return p.waitlist > 0 }
func (p place) placed() bool     { return p.inTeam() || p.waitlisted() }

// draftPlaces returns the draft places of the participants with the waitlist numbered among them
// only, the way saving writes it. Otherwise a draft row of a student who left the phase would count
// as an unsaved change of everyone behind them on the waitlist, forever.
func draftPlaces(rows []db.MatchingDraft, participants map[uuid.UUID]bool) map[uuid.UUID]place {
	places := make(map[uuid.UUID]place, len(rows))
	for _, row := range participantWaitlist(rows, participants) {
		places[row.CourseParticipationID] = place{waitlist: row.WaitlistPosition.Int32}
	}
	for _, row := range rows {
		if participants[row.CourseParticipationID] && row.TeamID.Valid {
			places[row.CourseParticipationID] = place{team: uuid.UUID(row.TeamID.Bytes)}
		}
	}
	return places
}

// participantWaitlist returns the waitlisted draft rows of the participants in waitlist order,
// renumbered 1..n.
func participantWaitlist(rows []db.MatchingDraft, participants map[uuid.UUID]bool) []db.MatchingDraft {
	waitlist := make([]db.MatchingDraft, 0)
	for _, row := range rows {
		if participants[row.CourseParticipationID] && row.WaitlistPosition.Valid {
			waitlist = append(waitlist, row)
		}
	}
	slices.SortStableFunc(waitlist, func(a, b db.MatchingDraft) int {
		return int(a.WaitlistPosition.Int32 - b.WaitlistPosition.Int32)
	})
	for i := range waitlist {
		waitlist[i].WaitlistPosition.Int32 = int32(i + 1)
	}
	return waitlist
}

// participantSavedWaitlist returns the saved waitlist entries of the participants, renumbered
// 1..n in saved order, so students who left the phase since the save leave no gaps.
func participantSavedWaitlist(waitlist []db.Waitlist, participants map[uuid.UUID]bool) []db.Waitlist {
	result := make([]db.Waitlist, 0, len(waitlist))
	for _, entry := range waitlist {
		if participants[entry.CourseParticipationID] {
			entry.Position = int32(len(result) + 1)
			result = append(result, entry)
		}
	}
	return result
}

func savedPlaces(allocations []db.Allocation, waitlist []db.Waitlist) map[uuid.UUID]place {
	places := make(map[uuid.UUID]place, len(allocations)+len(waitlist))
	for _, allocation := range allocations {
		places[allocation.CourseParticipationID] = place{team: allocation.TeamID}
	}
	for _, entry := range waitlist {
		places[entry.CourseParticipationID] = place{waitlist: entry.Position}
	}
	return places
}

func publishedPlaces(rows []db.PublishedPlacement) map[uuid.UUID]place {
	places := make(map[uuid.UUID]place, len(rows))
	for _, row := range rows {
		places[row.CourseParticipationID] = place{team: uuid.UUID(row.TeamID.Bytes), waitlist: row.WaitlistPosition.Int32}
	}
	return places
}

// countChanged counts the given students whose place differs between two states. It only looks
// at current participants, so rows of students who left the phase do not count as changes forever.
func countChanged(a, b map[uuid.UUID]place, ids []uuid.UUID) int {
	changed := 0
	for _, id := range ids {
		if a[id] != b[id] {
			changed++
		}
	}
	return changed
}

func loadSaved(ctx context.Context, q *db.Queries, coursePhaseID uuid.UUID, isParticipant map[uuid.UUID]bool) (map[uuid.UUID]place, error) {
	allocations, err := q.GetAllocationsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}
	waitlist, err := q.GetWaitlist(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}
	return savedPlaces(allocations, participantSavedWaitlist(waitlist, isParticipant)), nil
}

// changeCounts counts the participants whose draft differs from the saved state, and whose saved
// state differs from the published one.
func changeCounts(ctx context.Context, q *db.Queries, coursePhaseID uuid.UUID, draft []db.MatchingDraft, isParticipant map[uuid.UUID]bool, ids []uuid.UUID) (int, int, error) {
	saved, err := loadSaved(ctx, q, coursePhaseID, isParticipant)
	if err != nil {
		return 0, 0, fmt.Errorf("could not load the saved state: %w", err)
	}
	published, err := q.GetPublishedPlacements(ctx, coursePhaseID)
	if err != nil {
		return 0, 0, fmt.Errorf("could not load the published state: %w", err)
	}
	return countChanged(draftPlaces(draft, isParticipant), saved, ids), countChanged(saved, publishedPlaces(published), ids), nil
}
