package matching

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

const (
	PreferenceNone = "none"
	PreferenceTopK = "top_k"
	PreferenceAll  = "all"

	levelSourceAssessment  = "assessment"
	levelSourceApplication = "application"
	levelSourceNone        = "none"
)

// GetConfig returns the phase's matching config. A phase without one gets the default row on first
// read, so its lot seed stays the same from then on.
func (s *MatchingService) GetConfig(ctx context.Context, coursePhaseID uuid.UUID) (db.MatchingConfig, error) {
	return loadConfig(ctx, &s.queries, coursePhaseID)
}

// loadConfig is GetConfig on any queries, so writers can read the config under the workspace lock.
func loadConfig(ctx context.Context, q *db.Queries, coursePhaseID uuid.UUID) (db.MatchingConfig, error) {
	config, err := q.GetMatchingConfig(ctx, coursePhaseID)
	if err == nil {
		return config, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.MatchingConfig{}, fmt.Errorf("could not load the matching config: %w", err)
	}
	if err := q.InsertDefaultMatchingConfig(ctx, coursePhaseID); err != nil {
		return db.MatchingConfig{}, fmt.Errorf("could not create the matching config: %w", err)
	}
	config, err = q.GetMatchingConfig(ctx, coursePhaseID)
	if err != nil {
		return db.MatchingConfig{}, fmt.Errorf("could not load the matching config: %w", err)
	}
	return config, nil
}

func (s *MatchingService) UpdateConfig(ctx context.Context, coursePhaseID uuid.UUID, actor matchingDTO.Actor, input matchingDTO.MatchingConfigInput) (matchingDTO.MatchingConfig, error) {
	if err := validateConfig(input); err != nil {
		return matchingDTO.MatchingConfig{}, err
	}
	if input.CardAttributes == nil {
		input.CardAttributes = []string{}
	}
	previous, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.MatchingConfig{}, err
	}

	var updated db.MatchingConfig
	err = s.inTx(ctx, coursePhaseID, func(qtx *db.Queries, _ db.MatchingWorkspace) error {
		var err error
		updated, err = qtx.UpdateMatchingConfig(ctx, db.UpdateMatchingConfigParams{
			CoursePhaseID:        coursePhaseID,
			SurveyEnabled:        input.SurveyEnabled,
			PreferenceMode:       input.PreferenceMode,
			TopK:                 int32(input.TopK),
			SkillsEnabled:        input.SkillsEnabled,
			PreferenceWeight:     int32(input.PreferenceWeight),
			ConstraintWeight:     int32(input.ConstraintWeight),
			WaitlistAllowed:      input.WaitlistAllowed,
			SeatPriority:         input.SeatPriority,
			ShowWaitlistPosition: input.ShowWaitlistPosition,
			LevelSource:          input.LevelSource,
			CardAttributes:       input.CardAttributes,
			TimeLimitSeconds:     int32(input.TimeLimitSeconds),
			PublishMailSubject:   input.PublishMail.Subject,
			PublishMailContent:   input.PublishMail.Content,
			ChangeMailSubject:    input.ChangeMail.Subject,
			ChangeMailContent:    input.ChangeMail.Content,
		})
		if err != nil {
			return fmt.Errorf("could not update the matching config: %w", err)
		}
		if affectsMatching(previous, updated) {
			if err := qtx.TouchMatchingConstraintsChanged(ctx, coursePhaseID); err != nil {
				return fmt.Errorf("could not mark the constraints as changed: %w", err)
			}
		}
		if updated.WaitlistAllowed {
			return nil
		}
		return poolDraftWaitlist(ctx, qtx, coursePhaseID, actor.Name)
	})
	if err != nil {
		return matchingDTO.MatchingConfig{}, err
	}
	s.emitWorkspace(ctx, coursePhaseID, "config")
	return matchingDTO.MatchingConfigFromDB(updated), nil
}

// poolDraftWaitlist moves everyone waiting in the draft to the pool, because a phase without a
// waitlist cannot save one. The saved waitlist stays until the next save.
func poolDraftWaitlist(ctx context.Context, qtx *db.Queries, coursePhaseID uuid.UUID, actorName string) error {
	rows, err := qtx.GetMatchingDraft(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("could not load the draft: %w", err)
	}
	state := newDraftState(coursePhaseID, rows)
	if len(state.waitlist) == 0 {
		return nil
	}
	moved := make(map[uuid.UUID]bool, len(state.waitlist))
	for _, id := range slices.Clone(state.waitlist) {
		moved[id] = true
		state.toPool(id)
	}
	version, err := qtx.BumpMatchingWorkspaceVersion(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("could not bump the workspace version: %w", err)
	}
	_, err = state.persist(ctx, qtx, version, moved, actorName)
	return err
}

// affectsMatching reports whether a config change can change what a run proposes, which makes a
// running or finished proposal stale.
func affectsMatching(a, b db.MatchingConfig) bool {
	return a.SurveyEnabled != b.SurveyEnabled ||
		a.PreferenceMode != b.PreferenceMode ||
		a.TopK != b.TopK ||
		a.SkillsEnabled != b.SkillsEnabled ||
		a.PreferenceWeight != b.PreferenceWeight ||
		a.ConstraintWeight != b.ConstraintWeight ||
		a.WaitlistAllowed != b.WaitlistAllowed ||
		a.SeatPriority != b.SeatPriority ||
		a.LevelSource != b.LevelSource
}

func validateConfig(input matchingDTO.MatchingConfigInput) error {
	switch {
	case !slices.Contains([]string{PreferenceNone, PreferenceTopK, PreferenceAll}, input.PreferenceMode):
		return invalid("preferenceMode must be none, top_k or all")
	case input.TopK < 1:
		return invalid("topK must be at least 1")
	case input.PreferenceWeight < 0 || input.PreferenceWeight > 100:
		return invalid("preferenceWeight must be between 0 and 100")
	case input.ConstraintWeight < 0 || input.ConstraintWeight > 100:
		return invalid("constraintWeight must be between 0 and 100")
	case input.SeatPriority != "level" && input.SeatPriority != "lot":
		return invalid("seatPriority must be level or lot")
	case !slices.Contains([]string{levelSourceAssessment, levelSourceApplication, levelSourceNone}, input.LevelSource):
		return invalid("levelSource must be assessment, application or none")
	case len(input.CardAttributes) > 2:
		return invalid("at most 2 card attributes are allowed")
	case input.TimeLimitSeconds < 1 || input.TimeLimitSeconds > 300:
		return invalid("timeLimitSeconds must be between 1 and 300")
	case strings.TrimSpace(input.PublishMail.Subject) == "" || strings.TrimSpace(input.PublishMail.Content) == "":
		return invalid("the publish mail needs a subject and a content")
	case strings.TrimSpace(input.ChangeMail.Subject) == "" || strings.TrimSpace(input.ChangeMail.Content) == "":
		return invalid("the change mail needs a subject and a content")
	}
	for _, key := range input.CardAttributes {
		if strings.TrimSpace(key) == "" {
			return invalid("card attributes must not be empty")
		}
	}
	return nil
}
