package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/google/uuid"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
)

// phaseParticipations caches the course participations of each course phase.
type phaseParticipations struct {
	coreURL string
	known   sync.Map
}

// containsAll asks core again when a subject is unknown, because students join a phase after its first call.
func (p *phaseParticipations) containsAll(ctx context.Context, coursePhaseID uuid.UUID, authHeader string, subjects []uuid.UUID) (bool, error) {
	if cached, ok := p.known.Load(coursePhaseID); ok && allIn(cached.(map[uuid.UUID]bool), subjects) {
		return true, nil
	}
	participations, err := p.fetch(ctx, coursePhaseID, authHeader)
	if err != nil {
		return false, fmt.Errorf("resolve participations from core: %w", err)
	}
	p.known.Store(coursePhaseID, participations)
	return allIn(participations, subjects), nil
}

func (p *phaseParticipations) fetch(ctx context.Context, coursePhaseID uuid.UUID, authHeader string) (map[uuid.UUID]bool, error) {
	participationsURL, err := url.JoinPath(p.coreURL, "api/course_phases", coursePhaseID.String(), "participations")
	if err != nil {
		return nil, err
	}
	response, err := sdkUtils.SendCoreRequest(ctx, http.MethodGet, authHeader, nil, participationsURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("core answered %d for the participations of %s", response.StatusCode, coursePhaseID)
	}
	var listing struct {
		Participations []struct {
			CourseParticipationID uuid.UUID `json:"courseParticipationID"`
		} `json:"participations"`
	}
	if err := json.NewDecoder(response.Body).Decode(&listing); err != nil {
		return nil, err
	}
	participations := make(map[uuid.UUID]bool, len(listing.Participations))
	for _, participation := range listing.Participations {
		participations[participation.CourseParticipationID] = true
	}
	return participations, nil
}

func allIn(participations map[uuid.UUID]bool, subjects []uuid.UUID) bool {
	for _, subject := range subjects {
		if !participations[subject] {
			return false
		}
	}
	return true
}
