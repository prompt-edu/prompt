package matching

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

// ApplyOps changes the draft in one transaction under one new version. Every student an op names
// counts as changed by hand from this version on, so a later run proposal leaves them where they are.
func (s *MatchingService) ApplyOps(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, actor matchingDTO.Actor, ops []matchingDTO.Op) (matchingDTO.OpsResponse, error) {
	if err := validateOps(ops); err != nil {
		return matchingDTO.OpsResponse{}, err
	}
	isParticipant, participantIDs, err := s.participantsForCounts(authHeader, coursePhaseID)
	if err != nil {
		return matchingDTO.OpsResponse{}, err
	}
	if unknownStudent(ops, isParticipant) != uuid.Nil {
		// The cache can be a minute old, so a student who just joined gets one fresh look first.
		if _, isParticipant, participantIDs, err = s.participantIDs(authHeader, coursePhaseID); err != nil {
			return matchingDTO.OpsResponse{}, err
		}
		if id := unknownStudent(ops, isParticipant); id != uuid.Nil {
			return matchingDTO.OpsResponse{}, invalid("student %s is not a participant of this course phase", id)
		}
	}

	var response matchingDTO.OpsResponse
	reset := false
	err = s.inTx(ctx, coursePhaseID, func(qtx *db.Queries, _ db.MatchingWorkspace) error {
		// Under the workspace lock, so a config change that pools the waitlist cannot interleave.
		config, err := loadConfig(ctx, qtx, coursePhaseID)
		if err != nil {
			return err
		}
		teams, _, err := s.phaseTeams(ctx, qtx, coursePhaseID)
		if err != nil {
			return err
		}
		rows, err := qtx.GetMatchingDraft(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the draft: %w", err)
		}
		exclusionRows, err := qtx.GetMatchingExclusions(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the exclusions: %w", err)
		}
		excluded := make(map[[2]uuid.UUID]bool, len(exclusionRows))
		for _, row := range exclusionRows {
			excluded[[2]uuid.UUID{row.CourseParticipationID, row.TeamID}] = true
		}

		version, err := qtx.BumpMatchingWorkspaceVersion(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not bump the workspace version: %w", err)
		}

		state := newDraftState(coursePhaseID, rows)
		manual := make(map[uuid.UUID]bool)
		apply := opApplier{ctx: ctx, qtx: qtx, coursePhaseID: coursePhaseID, config: config, teams: teams,
			excluded: excluded, state: state, manual: manual}
		for i, op := range ops {
			if err := apply.apply(op); err != nil {
				return fmt.Errorf("op %d (%s): %w", i+1, op.Type, err)
			}
			reset = reset || op.Type == "reset"
		}

		written, err := state.persist(ctx, qtx, version, manual, actor.Name)
		if err != nil {
			return err
		}
		response.Version = version
		response.Placements = make([]matchingDTO.Placement, 0, len(written))
		ids := make([]uuid.UUID, 0, len(written))
		for _, row := range written {
			response.Placements = append(response.Placements, matchingDTO.PlacementFromDB(row))
			ids = append(ids, row.CourseParticipationID)
		}
		touchedExclusions, err := qtx.GetMatchingExclusionsForStudents(ctx, db.GetMatchingExclusionsForStudentsParams{
			CoursePhaseID:          coursePhaseID,
			CourseParticipationIds: ids,
		})
		if err != nil {
			return fmt.Errorf("could not load the exclusions: %w", err)
		}
		response.Exclusions = matchingDTO.ExclusionsFromDB(touchedExclusions)

		rows, err = qtx.GetMatchingDraft(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the draft: %w", err)
		}
		response.UnsavedChanges, response.UnpublishedChanges, err = changeCounts(ctx, qtx, coursePhaseID, rows, isParticipant, participantIDs)
		return err
	})
	if err != nil {
		return matchingDTO.OpsResponse{}, err
	}

	if reset {
		s.hub.publish(coursePhaseID, "workspace", map[string]any{"version": response.Version, "reason": "reset"})
	} else {
		s.hub.publish(coursePhaseID, "ops", map[string]any{
			"version":            response.Version,
			"actor":              actor,
			"placements":         response.Placements,
			"exclusions":         response.Exclusions,
			"unsavedChanges":     response.UnsavedChanges,
			"unpublishedChanges": response.UnpublishedChanges,
		})
	}
	return response, nil
}

type opApplier struct {
	ctx           context.Context
	qtx           *db.Queries
	coursePhaseID uuid.UUID
	config        db.MatchingConfig
	teams         map[uuid.UUID]db.Team
	excluded      map[[2]uuid.UUID]bool
	state         *draftState
	manual        map[uuid.UUID]bool
}

func (a *opApplier) apply(op matchingDTO.Op) error {
	switch op.Type {
	case "move":
		return a.move(op)
	case "waitlist":
		return a.waitlist(op)
	case "lock":
		return a.lock(op)
	case "exclude":
		return a.exclude(op)
	case "reset":
		return a.reset(op)
	}
	return invalid("unknown op type %q", op.Type)
}

// unknownStudent returns the first student an op names who is not a participant of the phase. The
// empty id is left to the op's own checks.
func unknownStudent(ops []matchingDTO.Op, isParticipant map[uuid.UUID]bool) uuid.UUID {
	for _, op := range ops {
		for _, id := range append([]uuid.UUID{op.CourseParticipationID}, op.CourseParticipationIDs...) {
			if id != uuid.Nil && !isParticipant[id] {
				return id
			}
		}
	}
	return uuid.Nil
}

func (a *opApplier) students(ids []uuid.UUID) error {
	if len(ids) == 0 {
		return invalid("courseParticipationIds is required")
	}
	for _, id := range ids {
		if id == uuid.Nil {
			return invalid("courseParticipationIds must not contain an empty id")
		}
	}
	return nil
}

func (a *opApplier) team(teamID uuid.UUID) error {
	if _, ok := a.teams[teamID]; !ok {
		return invalid("team %s does not belong to this course phase", teamID)
	}
	return nil
}

// move puts students into a team or, with no team, into the pool. A lock survives a move between
// teams but not a move to the pool.
func (a *opApplier) move(op matchingDTO.Op) error {
	if err := a.students(op.CourseParticipationIDs); err != nil {
		return err
	}
	if op.TeamID != nil {
		if err := a.team(*op.TeamID); err != nil {
			return err
		}
	}
	for _, id := range op.CourseParticipationIDs {
		a.manual[id] = true
		if op.TeamID == nil {
			a.state.toPool(id)
			continue
		}
		if a.excluded[[2]uuid.UUID{id, *op.TeamID}] {
			return invalid("student %s is excluded from team %s", id, *op.TeamID)
		}
		a.state.removeFromWaitlist(id)
		entry := a.state.entry(id)
		entry.team = *op.TeamID
		entry.waitlistManual = false
	}
	return nil
}

// waitlist appends students to the waitlist, or inserts them at a 1-based position, which marks
// them as placed by hand.
func (a *opApplier) waitlist(op matchingDTO.Op) error {
	if !a.config.WaitlistAllowed {
		return invalid("this phase does not allow a waitlist")
	}
	if err := a.students(op.CourseParticipationIDs); err != nil {
		return err
	}
	if op.Position != nil && *op.Position < 1 {
		return invalid("position must be at least 1")
	}
	for _, id := range op.CourseParticipationIDs {
		a.manual[id] = true
		entry := a.state.entry(id)
		entry.team = uuid.Nil
		entry.locked = false
		entry.waitlistManual = op.Position != nil
	}
	if op.Position == nil {
		a.state.removeFromWaitlist(op.CourseParticipationIDs...)
		a.state.insertWaitlist(len(a.state.waitlist), op.CourseParticipationIDs...)
		return nil
	}
	a.state.insertWaitlist(*op.Position-1, op.CourseParticipationIDs...)
	return nil
}

func (a *opApplier) lock(op matchingDTO.Op) error {
	if err := a.students(op.CourseParticipationIDs); err != nil {
		return err
	}
	for _, id := range op.CourseParticipationIDs {
		entry := a.state.entry(id)
		if op.Locked && entry.team == uuid.Nil {
			return invalid("only students in a team can be locked")
		}
		a.manual[id] = true
		entry.locked = op.Locked
	}
	return nil
}

// exclude keeps a student out of a team. Excluding the team the student is in moves them to the pool.
func (a *opApplier) exclude(op matchingDTO.Op) error {
	if op.CourseParticipationID == uuid.Nil {
		return invalid("courseParticipationId is required")
	}
	if op.TeamID == nil {
		return invalid("teamId is required")
	}
	if err := a.team(*op.TeamID); err != nil {
		return err
	}
	id, teamID := op.CourseParticipationID, *op.TeamID
	a.manual[id] = true
	a.state.entry(id)
	key := [2]uuid.UUID{id, teamID}
	if !op.Excluded {
		delete(a.excluded, key)
		return a.qtx.DeleteMatchingExclusion(a.ctx, db.DeleteMatchingExclusionParams{
			CoursePhaseID: a.coursePhaseID, CourseParticipationID: id, TeamID: teamID,
		})
	}
	a.excluded[key] = true
	if a.state.entry(id).team == teamID {
		a.state.toPool(id)
	}
	return a.qtx.InsertMatchingExclusion(a.ctx, db.InsertMatchingExclusionParams{
		CoursePhaseID: a.coursePhaseID, CourseParticipationID: id, TeamID: teamID,
	})
}

// reset either sends everyone who is not locked back to the pool, or turns the draft back into
// the saved state. Locks stay where the student stays in the same team.
func (a *opApplier) reset(op matchingDTO.Op) error {
	switch op.Scope {
	case "unlocked":
		for id, entry := range a.state.entries {
			if entry.locked || (entry.team == uuid.Nil && !a.state.waitlisted(id)) {
				continue
			}
			a.manual[id] = true
			a.state.toPool(id)
		}
		return nil
	case "saved":
		allocations, err := a.qtx.GetAllocationsByCoursePhase(a.ctx, a.coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the saved allocations: %w", err)
		}
		waitlist, err := a.qtx.GetWaitlist(a.ctx, a.coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the saved waitlist: %w", err)
		}
		saved := savedPlaces(allocations, waitlist)
		for id := range a.state.entries {
			if _, ok := saved[id]; !ok {
				saved[id] = place{}
			}
		}
		a.state.waitlist = nil
		for _, entry := range waitlist {
			a.state.waitlist = append(a.state.waitlist, entry.CourseParticipationID)
		}
		manuallyMoved := make(map[uuid.UUID]bool, len(waitlist))
		for _, entry := range waitlist {
			manuallyMoved[entry.CourseParticipationID] = entry.ManuallyMoved
		}
		for id, target := range saved {
			entry := a.state.entry(id)
			if entry.team != target.team {
				entry.locked = false
			}
			entry.team = target.team
			entry.waitlistManual = manuallyMoved[id]
			if !sameDraftRow(a.state.row(id), a.state.original[id]) {
				a.manual[id] = true
			}
		}
		return nil
	}
	return invalid("scope must be unlocked or saved")
}

// SetAllocation is the draft side of the allocation routes, which change the saved team of one
// student directly: write changes the allocations in the same transaction, the student's draft row
// follows (teamID nil is the pool) and they leave both waitlists. The saved version moves along only
// when nothing was unsaved before, so the save state stays what it was.
func (s *MatchingService) SetAllocation(ctx context.Context, coursePhaseID, courseParticipationID uuid.UUID, teamID *uuid.UUID, actorName string, write func(qtx *db.Queries) error) error {
	var version int64
	err := s.inTx(ctx, coursePhaseID, func(qtx *db.Queries, workspace db.MatchingWorkspace) error {
		if err := write(qtx); err != nil {
			return err
		}
		rows, err := qtx.GetMatchingDraft(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the draft: %w", err)
		}
		state := newDraftState(coursePhaseID, rows)
		if teamID == nil {
			state.toPool(courseParticipationID)
		} else {
			entry := state.entry(courseParticipationID)
			entry.team = *teamID
			entry.waitlistManual = false
			state.removeFromWaitlist(courseParticipationID)
		}
		if version, err = qtx.BumpMatchingWorkspaceVersion(ctx, coursePhaseID); err != nil {
			return fmt.Errorf("could not bump the workspace version: %w", err)
		}
		if _, err := state.persist(ctx, qtx, version, map[uuid.UUID]bool{courseParticipationID: true}, actorName); err != nil {
			return err
		}
		if err := removeFromSavedWaitlist(ctx, qtx, coursePhaseID, courseParticipationID); err != nil {
			return err
		}
		if workspace.SavedVersion.Valid && workspace.SavedVersion.Int64 == workspace.Version {
			if _, err := qtx.MarkMatchingWorkspaceSaved(ctx, coursePhaseID); err != nil {
				return fmt.Errorf("could not mark the workspace as saved: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.hub.publish(coursePhaseID, "workspace", map[string]any{"version": version, "reason": "allocation"})
	return nil
}

// removeFromSavedWaitlist takes a student off the saved waitlist and closes the gap, the way saving
// numbers it.
func removeFromSavedWaitlist(ctx context.Context, qtx *db.Queries, coursePhaseID, courseParticipationID uuid.UUID) error {
	waitlist, err := qtx.GetWaitlist(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("could not load the saved waitlist: %w", err)
	}
	if !slices.ContainsFunc(waitlist, func(entry db.Waitlist) bool { return entry.CourseParticipationID == courseParticipationID }) {
		return nil
	}
	if err := qtx.DeleteWaitlistByPhase(ctx, coursePhaseID); err != nil {
		return fmt.Errorf("could not rewrite the saved waitlist: %w", err)
	}
	position := int32(0)
	for _, entry := range waitlist {
		if entry.CourseParticipationID == courseParticipationID {
			continue
		}
		position++
		if err := qtx.InsertWaitlistEntry(ctx, db.InsertWaitlistEntryParams{
			CoursePhaseID: coursePhaseID, CourseParticipationID: entry.CourseParticipationID, Position: position, ManuallyMoved: entry.ManuallyMoved,
		}); err != nil {
			return fmt.Errorf("could not rewrite the saved waitlist: %w", err)
		}
	}
	return nil
}
