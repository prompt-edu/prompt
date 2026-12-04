package matching

import (
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

const participantCacheTTL = time.Minute

// participantCache keeps the phase's participant ids for the change counts of every ops request,
// so a drag does not wait for core. shortcut: a student who joins or leaves shows up in the counts
// with up to a minute delay, the next workspace load corrects them.
type participantCache struct {
	mu      sync.Mutex
	entries map[uuid.UUID]cachedParticipants
}

type cachedParticipants struct {
	set       map[uuid.UUID]bool
	ids       []uuid.UUID
	fetchedAt time.Time
}

func (s *MatchingService) rememberParticipants(coursePhaseID uuid.UUID, set map[uuid.UUID]bool, ids []uuid.UUID) {
	s.participants.mu.Lock()
	defer s.participants.mu.Unlock()
	s.participants.entries[coursePhaseID] = cachedParticipants{set: set, ids: ids, fetchedAt: time.Now()}
}

func (s *MatchingService) participantsForCounts(authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]bool, []uuid.UUID, error) {
	s.participants.mu.Lock()
	cached, ok := s.participants.entries[coursePhaseID]
	s.participants.mu.Unlock()
	if ok && time.Since(cached.fetchedAt) < participantCacheTTL {
		return cached.set, cached.ids, nil
	}
	_, set, ids, err := s.participantIDs(authHeader, coursePhaseID)
	return set, ids, err
}

func sortedIDs(set map[uuid.UUID]bool) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return ids
}
