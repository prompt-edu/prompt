package matching

import (
	"context"
	"sort"
	"sync"

	"github.com/google/uuid"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	log "github.com/sirupsen/logrus"
)

type event struct {
	name string
	data any
}

type subscriber struct {
	actor matchingDTO.Actor
	ch    chan event
}

// eventHub fans workspace events out to the editors connected to a phase. It lives in the process:
// the service runs as a single instance. Several instances would need Postgres LISTEN/NOTIFY.
type eventHub struct {
	mu          sync.RWMutex
	subscribers map[uuid.UUID]map[uuid.UUID]*subscriber
}

func newEventHub() *eventHub {
	return &eventHub{subscribers: make(map[uuid.UUID]map[uuid.UUID]*subscriber)}
}

func (h *eventHub) subscribe(coursePhaseID uuid.UUID, actor matchingDTO.Actor) (uuid.UUID, <-chan event, func()) {
	connectionID := uuid.New()
	sub := &subscriber{actor: actor, ch: make(chan event, 64)}

	h.mu.Lock()
	if h.subscribers[coursePhaseID] == nil {
		h.subscribers[coursePhaseID] = make(map[uuid.UUID]*subscriber)
	}
	h.subscribers[coursePhaseID][connectionID] = sub
	h.mu.Unlock()
	h.publishPresence(coursePhaseID)

	return connectionID, sub.ch, func() {
		h.mu.Lock()
		if subs := h.subscribers[coursePhaseID]; subs != nil {
			delete(subs, connectionID)
			if len(subs) == 0 {
				delete(h.subscribers, coursePhaseID)
			}
		}
		h.mu.Unlock()
		h.publishPresence(coursePhaseID)
	}
}

// publish never blocks: a subscriber whose buffer is full misses the event and catches up through
// the version gap on the next ops event.
func (h *eventHub) publish(coursePhaseID uuid.UUID, name string, data any) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, sub := range h.subscribers[coursePhaseID] {
		select {
		case sub.ch <- event{name: name, data: data}:
		default:
			log.WithField("coursePhaseID", coursePhaseID).Warn("matching event dropped for a slow subscriber")
		}
	}
}

// presence lists the distinct users connected to a phase.
func (h *eventHub) presence(coursePhaseID uuid.UUID) []matchingDTO.Actor {
	h.mu.RLock()
	defer h.mu.RUnlock()
	seen := make(map[string]bool)
	actors := make([]matchingDTO.Actor, 0)
	for _, sub := range h.subscribers[coursePhaseID] {
		if seen[sub.actor.UserID] {
			continue
		}
		seen[sub.actor.UserID] = true
		actors = append(actors, sub.actor)
	}
	sort.Slice(actors, func(i, j int) bool {
		if actors[i].Name != actors[j].Name {
			return actors[i].Name < actors[j].Name
		}
		return actors[i].UserID < actors[j].UserID
	})
	return actors
}

func (h *eventHub) publishPresence(coursePhaseID uuid.UUID) {
	h.publish(coursePhaseID, "presence", map[string]any{"users": h.presence(coursePhaseID)})
}

// emitWorkspace tells every editor to refetch the workspace.
func (s *MatchingService) emitWorkspace(ctx context.Context, coursePhaseID uuid.UUID, reason string) {
	workspace, err := s.getWorkspaceRow(ctx, coursePhaseID)
	if err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).Warn("could not read the workspace version for an event")
	}
	s.hub.publish(coursePhaseID, "workspace", map[string]any{"version": workspace.Version, "reason": reason})
}

// TeamsChanged lets the team module mark a change of the phase's teams: it makes running and
// finished proposals stale and tells every editor to refetch.
func (s *MatchingService) TeamsChanged(ctx context.Context, coursePhaseID uuid.UUID, affectsMatching bool) error {
	if affectsMatching {
		if err := s.queries.TouchMatchingConstraintsChanged(ctx, coursePhaseID); err != nil {
			return err
		}
	}
	s.emitWorkspace(ctx, coursePhaseID, "teams")
	return nil
}
