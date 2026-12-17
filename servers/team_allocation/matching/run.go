package matching

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	log "github.com/sirupsen/logrus"
)

// The engine reports progress about every second; editors do not need it more often than this.
const runEventInterval = 500 * time.Millisecond

// matchingRun is one run of the engine. Its status is guarded by the registry's mutex.
type matchingRun struct {
	status  matchingDTO.RunStatus
	problem engine.Problem
	cancel  context.CancelFunc
	// constraintsChangedAt is the workspace's value when the run started. Comparing against it
	// instead of the start time keeps staleness independent of the clocks of app and database.
	constraintsChangedAt pgtype.Timestamptz
}

// runRegistry keeps the latest run of each phase in memory. A restart loses it, which only costs a
// lecturer one more click on "Distribute teams".
type runRegistry struct {
	mu   sync.Mutex
	runs map[uuid.UUID]*matchingRun
}

func newRunRegistry() *runRegistry {
	return &runRegistry{runs: make(map[uuid.UUID]*matchingRun)}
}

func (s *MatchingService) StartRun(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, actor matchingDTO.Actor) (matchingDTO.RunStatus, error) {
	if s.runRunning(coursePhaseID) {
		return matchingDTO.RunStatus{}, ErrRunActive
	}
	problem, workspace, err := s.buildProblem(ctx, authHeader, coursePhaseID)
	if err != nil {
		return matchingDTO.RunStatus{}, err
	}

	runCtx, cancel := context.WithTimeout(context.Background(), problem.TimeLimit+time.Minute)
	run := &matchingRun{
		status: matchingDTO.RunStatus{
			ID:           uuid.New(),
			State:        matchingDTO.RunRunning,
			StartedBy:    actor,
			StartedAt:    time.Now(),
			StartVersion: workspace.Version,
			Diagnosis:    matchingDTO.Diagnosis{Feasible: true, Issues: []matchingDTO.DiagnosisIssue{}},
			Violations:   []matchingDTO.Violation{},
		},
		problem:              problem,
		cancel:               cancel,
		constraintsChangedAt: workspace.ConstraintsChangedAt,
	}

	s.runs.mu.Lock()
	if current := s.runs.runs[coursePhaseID]; current != nil && current.status.State == matchingDTO.RunRunning {
		s.runs.mu.Unlock()
		cancel()
		return matchingDTO.RunStatus{}, ErrRunActive
	}
	s.runs.runs[coursePhaseID] = run
	status := run.status
	s.runs.mu.Unlock()

	s.hub.publish(coursePhaseID, "run", status)
	go s.solve(runCtx, coursePhaseID, run)
	return status, nil
}

func (s *MatchingService) runRunning(coursePhaseID uuid.UUID) bool {
	s.runs.mu.Lock()
	defer s.runs.mu.Unlock()
	current := s.runs.runs[coursePhaseID]
	return current != nil && current.status.State == matchingDTO.RunRunning
}

func (s *MatchingService) solve(ctx context.Context, coursePhaseID uuid.UUID, run *matchingRun) {
	defer run.cancel()
	var lastEvent time.Time
	progress := func(fraction float64) {
		s.runs.mu.Lock()
		run.status.Progress = fraction
		status := run.status
		s.runs.mu.Unlock()
		if time.Since(lastEvent) >= runEventInterval {
			lastEvent = time.Now()
			s.hub.publish(coursePhaseID, "run", status)
		}
	}

	result, err := runEngine(ctx, run.problem, progress)

	s.runs.mu.Lock()
	finishedAt := time.Now()
	run.status.FinishedAt = &finishedAt
	switch {
	// The engine can return a result after a discard, so the state set by DiscardRun wins.
	case run.status.State == matchingDTO.RunCancelled || errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		run.status.State = matchingDTO.RunCancelled
	case err != nil && !errors.Is(err, context.DeadlineExceeded):
		message := err.Error()
		run.status.State = matchingDTO.RunFailed
		run.status.Error = &message
	default:
		run.status.State = matchingDTO.RunDone
		run.status.Progress = 1
		run.status.Proposal = proposalFromResult(run.problem, result)
		stats := runStats(result.Stats)
		run.status.Stats = &stats
		run.status.Violations = violationsFromEngine(result.Violations)
		run.status.Diagnosis = diagnosisFromEngine(result.Diagnosis)
	}
	// Only a done run can still be applied, so the others let go of the students' attributes now.
	if run.status.State != matchingDTO.RunDone {
		run.problem = engine.Problem{}
	}
	status := run.status
	s.runs.mu.Unlock()

	if status.State == matchingDTO.RunDone {
		err := s.queries.SetMatchingWorkspaceLastRunAt(context.Background(), db.SetMatchingWorkspaceLastRunAtParams{
			CoursePhaseID: coursePhaseID,
			LastRunAt:     pgtype.Timestamptz{Time: status.StartedAt, Valid: true},
		})
		if err != nil {
			log.WithError(err).WithField("coursePhaseID", coursePhaseID).Warn("could not store the time of the last matching run")
		}
		status.Stale = s.stale(context.Background(), coursePhaseID, run)
	}
	s.hub.publish(coursePhaseID, "run", status)
}

// runEngine turns a panic of the engine into a failed run instead of a crashed service.
func runEngine(ctx context.Context, problem engine.Problem, progress func(float64)) (result engine.Result, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("the matching engine failed: %v", recovered)
		}
	}()
	return engine.Solve(ctx, problem, progress)
}

// GetRun returns the latest run of the phase, or nil when there is none.
func (s *MatchingService) GetRun(ctx context.Context, coursePhaseID uuid.UUID) (*matchingDTO.RunStatus, error) {
	s.runs.mu.Lock()
	run := s.runs.runs[coursePhaseID]
	var status matchingDTO.RunStatus
	if run != nil {
		status = run.status
	}
	s.runs.mu.Unlock()
	if run == nil {
		return nil, nil
	}
	status.Stale = s.stale(ctx, coursePhaseID, run)
	return &status, nil
}

// stale reports whether teams, constraints or the config changed since the run started.
func (s *MatchingService) stale(ctx context.Context, coursePhaseID uuid.UUID, run *matchingRun) bool {
	workspace, err := s.getWorkspaceRow(ctx, coursePhaseID)
	if err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).Warn("could not check whether the matching run is stale")
		return false
	}
	return workspace.ConstraintsChangedAt != run.constraintsChangedAt
}

// DiscardRun cancels a running run, or drops a finished proposal or a failed run for every editor.
func (s *MatchingService) DiscardRun(coursePhaseID uuid.UUID) (matchingDTO.RunStatus, error) {
	s.runs.mu.Lock()
	run := s.runs.runs[coursePhaseID]
	if run == nil {
		s.runs.mu.Unlock()
		return matchingDTO.RunStatus{}, fmt.Errorf("%w: no matching run", ErrNotFound)
	}
	switch run.status.State {
	case matchingDTO.RunRunning:
		run.status.State = matchingDTO.RunCancelled
		run.cancel()
	case matchingDTO.RunDone, matchingDTO.RunFailed:
		run.status.State = matchingDTO.RunDiscarded
		run.status.Proposal = nil
		run.problem = engine.Problem{}
	}
	status := run.status
	s.runs.mu.Unlock()
	s.hub.publish(coursePhaseID, "run", status)
	return status, nil
}

// ApplyRun takes the run's proposal into the draft. Students someone changed by hand after the run
// started keep their place; everyone else takes the proposal. Applying is not a change by hand, so
// the rows keep their change version.
func (s *MatchingService) ApplyRun(ctx context.Context, coursePhaseID uuid.UUID, actor matchingDTO.Actor, request matchingDTO.ApplyRunRequest) (matchingDTO.ApplyResult, error) {
	s.runs.mu.Lock()
	run := s.runs.runs[coursePhaseID]
	if run == nil || run.status.ID != request.RunID {
		s.runs.mu.Unlock()
		return matchingDTO.ApplyResult{}, fmt.Errorf("%w: matching run %s", ErrNotFound, request.RunID)
	}
	if run.status.State != matchingDTO.RunDone {
		s.runs.mu.Unlock()
		return matchingDTO.ApplyResult{}, ErrRunNotDone
	}
	status := run.status
	s.runs.mu.Unlock()

	result := matchingDTO.ApplyResult{Kept: []uuid.UUID{}}
	claimed := false
	err := s.inTx(ctx, coursePhaseID, func(qtx *db.Queries, workspace db.MatchingWorkspace) error {
		if !request.Force && workspace.ConstraintsChangedAt != run.constraintsChangedAt {
			return ErrStale
		}
		// Claimed under the workspace lock, so a discard or a second apply in the meantime wins or loses
		// as a whole.
		s.runs.mu.Lock()
		if s.runs.runs[coursePhaseID] != run || run.status.State != matchingDTO.RunDone {
			s.runs.mu.Unlock()
			return ErrRunNotDone
		}
		run.status.State = matchingDTO.RunApplied
		claimed = true
		s.runs.mu.Unlock()

		config, err := loadConfig(ctx, qtx, coursePhaseID)
		if err != nil {
			return err
		}
		rows, err := qtx.GetMatchingDraft(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the draft: %w", err)
		}
		version, err := qtx.BumpMatchingWorkspaceVersion(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not bump the workspace version: %w", err)
		}
		state := newDraftState(coursePhaseID, rows)
		result.Kept = applyProposal(state, status.Proposal, status.StartVersion)
		if !config.WaitlistAllowed {
			for _, id := range slices.Clone(state.waitlist) {
				state.toPool(id)
			}
		}
		if _, err := state.persist(ctx, qtx, version, nil, ""); err != nil {
			return err
		}
		result.Version = version

		assignment := make(map[uuid.UUID]uuid.UUID)
		waitlisted := 0
		for _, student := range run.problem.Students {
			entry := state.entry(student.ID)
			if entry.team != uuid.Nil {
				assignment[student.ID] = entry.team
			} else if state.waitlisted(student.ID) {
				waitlisted++
			}
		}
		_, stats := engine.Evaluate(run.problem, assignment)
		result.Stats = runStats(stats)
		result.Stats.Waitlisted = waitlisted
		result.Stats.Unassigned = len(run.problem.Students) - stats.Assigned - waitlisted
		return nil
	})
	if err != nil {
		if claimed {
			s.runs.mu.Lock()
			if run.status.State == matchingDTO.RunApplied {
				run.status.State = matchingDTO.RunDone
			}
			s.runs.mu.Unlock()
		}
		return matchingDTO.ApplyResult{}, err
	}

	s.runs.mu.Lock()
	// The transaction above was the last reader of the problem.
	run.problem = engine.Problem{}
	status = run.status
	s.runs.mu.Unlock()

	s.hub.publish(coursePhaseID, "run", status)
	s.hub.publish(coursePhaseID, "workspace", map[string]any{"version": result.Version, "reason": "applied", "actor": actor})
	return result, nil
}

// ForgetPhase drops the phase's run after the phase was deleted.
func (s *MatchingService) ForgetPhase(coursePhaseID uuid.UUID) {
	s.runs.mu.Lock()
	defer s.runs.mu.Unlock()
	s.runs.drop(coursePhaseID)
}

// ForgetStudents drops every run that holds one of the students, after a privacy deletion.
func (s *MatchingService) ForgetStudents(ids []uuid.UUID) {
	forget := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		forget[id] = true
	}
	s.runs.mu.Lock()
	defer s.runs.mu.Unlock()
	for coursePhaseID, run := range s.runs.runs {
		if slices.ContainsFunc(run.problem.Students, func(student engine.Student) bool { return forget[student.ID] }) ||
			slices.ContainsFunc(run.status.Proposal, func(placement matchingDTO.Placement) bool { return forget[placement.CourseParticipationID] }) {
			s.runs.drop(coursePhaseID)
		}
	}
}

// drop removes the phase's run; the caller holds the mutex. A running run is marked cancelled first,
// so an engine that still returns a result cannot turn it into a proposal, and solve clears its problem.
func (r *runRegistry) drop(coursePhaseID uuid.UUID) {
	run := r.runs[coursePhaseID]
	if run == nil {
		return
	}
	if run.status.State == matchingDTO.RunRunning {
		run.status.State = matchingDTO.RunCancelled
		run.cancel()
	}
	delete(r.runs, coursePhaseID)
}

// applyProposal moves every student of the proposal to their proposed place unless their draft row
// changed after the run started. Kept waitlist entries stay at their position and the proposed
// waitlist fills the gaps in its own order. It returns the kept students.
func applyProposal(state *draftState, proposal []matchingDTO.Placement, startVersion int64) []uuid.UUID {
	kept := []uuid.UUID{}
	keptSet := make(map[uuid.UUID]bool)
	proposedWaitlist := make([]matchingDTO.Placement, 0)
	for _, placement := range proposal {
		id := placement.CourseParticipationID
		if original, ok := state.original[id]; ok && original.ChangedVersion > startVersion {
			kept = append(kept, id)
			keptSet[id] = true
			continue
		}
		entry := state.entry(id)
		target := uuid.Nil
		if placement.TeamID != nil {
			target = *placement.TeamID
		}
		if entry.team != target {
			entry.locked = false
		}
		entry.team = target
		entry.waitlistManual = false
		// Only rows that end up different are written, so an unchanged row keeps its author.
		entry.changeSource = pgtype.Text{String: changeSourceRun, Valid: true}
		entry.changedBy = pgtype.Text{}
		if placement.WaitlistPosition != nil {
			proposedWaitlist = append(proposedWaitlist, placement)
		}
	}
	slices.SortStableFunc(proposedWaitlist, func(a, b matchingDTO.Placement) int { return *a.WaitlistPosition - *b.WaitlistPosition })

	keptWaitlist := make([]uuid.UUID, 0)
	for _, id := range state.waitlist {
		if keptSet[id] {
			keptWaitlist = append(keptWaitlist, id)
		}
	}
	positions := make(map[uuid.UUID]int, len(keptWaitlist))
	for index, id := range state.waitlist {
		positions[id] = index
	}
	waitlist := make([]uuid.UUID, 0, len(proposedWaitlist)+len(keptWaitlist))
	for _, placement := range proposedWaitlist {
		waitlist = append(waitlist, placement.CourseParticipationID)
	}
	for _, id := range keptWaitlist {
		waitlist = slices.Insert(waitlist, min(positions[id], len(waitlist)), id)
	}
	// Draft rows of students outside the proposal (no longer participants) keep their entry.
	for _, id := range state.waitlist {
		if !slices.Contains(waitlist, id) && !inProposal(proposal, id) {
			waitlist = append(waitlist, id)
		}
	}
	state.waitlist = waitlist
	return kept
}

func inProposal(proposal []matchingDTO.Placement, id uuid.UUID) bool {
	return slices.ContainsFunc(proposal, func(p matchingDTO.Placement) bool { return p.CourseParticipationID == id })
}

// buildProblem collects everything the engine needs from the current draft, config and constraints.
func (s *MatchingService) buildProblem(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (engine.Problem, db.MatchingWorkspace, error) {
	// The workspace is read first: a change to the config, constraints or draft while the rest loads
	// then shows up as stale or as a later version, never as part of the baseline.
	workspace, err := s.getWorkspaceRow(ctx, coursePhaseID)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, fmt.Errorf("could not load the workspace: %w", err)
	}
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, err
	}
	students, attributes, err := s.loadStudents(ctx, authHeader, coursePhaseID, config)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, err
	}
	_, teams, err := s.phaseTeams(ctx, &s.queries, coursePhaseID)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, err
	}
	if len(teams) > MaxTeamsPerPhase {
		return engine.Problem{}, db.MatchingWorkspace{}, invalid("a matching run takes at most %d teams, this course phase has %d", MaxTeamsPerPhase, len(teams))
	}
	constraints, err := s.queries.ListMatchingConstraints(ctx, coursePhaseID)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, fmt.Errorf("could not load the constraints: %w", err)
	}
	valueLists, err := s.queries.ListMatchingValueLists(ctx, coursePhaseID)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, fmt.Errorf("could not load the value lists: %w", err)
	}
	draft, err := s.queries.GetMatchingDraft(ctx, coursePhaseID)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, fmt.Errorf("could not load the draft: %w", err)
	}
	exclusions, err := s.queries.GetMatchingExclusions(ctx, coursePhaseID)
	if err != nil {
		return engine.Problem{}, db.MatchingWorkspace{}, fmt.Errorf("could not load the exclusions: %w", err)
	}
	return newProblem(config, students, attributes, teams, constraints, valueLists, draft, exclusions), workspace, nil
}

func newProblem(config db.MatchingConfig, students []matchingDTO.MatchingStudent, attributes []matchingDTO.AttributeDef, teams []db.Team, constraints []db.MatchingConstraint, valueLists []db.MatchingValueList, draft []db.MatchingDraft, exclusions []db.MatchingExclusion) engine.Problem {
	problem := engine.Problem{
		Students:         make([]engine.Student, 0, len(students)),
		Teams:            make([]engine.Team, 0, len(teams)),
		Constraints:      make([]engine.Constraint, 0, len(constraints)),
		WaitlistAllowed:  config.WaitlistAllowed,
		SeatPriority:     engine.SeatPriority(config.SeatPriority),
		PreferenceWeight: int(config.PreferenceWeight),
		ConstraintWeight: int(config.ConstraintWeight),
		Seed:             config.LotSeed,
		TimeLimit:        time.Duration(config.TimeLimitSeconds) * time.Second,
	}
	phaseTeams := make(map[uuid.UUID]bool, len(teams))
	for _, team := range teams {
		phaseTeams[team.ID] = true
		problem.Teams = append(problem.Teams, engine.Team{
			ID:      team.ID,
			MinSize: matchingDTO.IntPtr(team.MinSize.Int32, team.MinSize.Valid),
			MaxSize: matchingDTO.IntPtr(team.MaxSize.Int32, team.MaxSize.Valid),
		})
	}
	listsByID := make(map[string]db.MatchingValueList, len(valueLists))
	for _, list := range valueLists {
		listsByID[list.ID.String()] = list
	}
	for _, constraint := range constraints {
		if !constraint.Active {
			continue
		}
		values, label := constraint.AttributeValues, ""
		switch engine.Operator(constraint.Operator) {
		case engine.OpIn:
			label = ruleLabel(attributes, constraint.AttributeKey, constraint.Operator, values...)
		case engine.OpInList:
			// The list's values right now. A list deleted under the constraint matches nobody.
			list := listsByID[constraint.AttributeValue]
			values, label = list.Values, ruleLabel(attributes, constraint.AttributeKey, constraint.Operator, list.Name)
		default:
			label = ruleLabel(attributes, constraint.AttributeKey, constraint.Operator, constraint.AttributeValue)
		}
		problem.Constraints = append(problem.Constraints, engine.Constraint{
			ID:           constraint.ID,
			TeamIDs:      constraint.TeamIds,
			AttributeKey: constraint.AttributeKey,
			Operator:     engine.Operator(constraint.Operator),
			Value:        constraint.AttributeValue,
			Values:       values,
			Min:          matchingDTO.IntPtr(constraint.MinCount.Int32, constraint.MinCount.Valid),
			Max:          matchingDTO.IntPtr(constraint.MaxCount.Int32, constraint.MaxCount.Valid),
			Every:        constraint.Every,
			Hard:         constraint.Hard,
			Weight:       int(constraint.Weight),
			Label:        label,
		})
	}

	locks := make(map[uuid.UUID]uuid.UUID)
	for _, row := range draft {
		team := uuid.UUID(row.TeamID.Bytes)
		if row.Locked && row.TeamID.Valid && phaseTeams[team] {
			locks[row.CourseParticipationID] = team
		}
	}
	excluded := make(map[uuid.UUID]map[uuid.UUID]bool)
	for _, row := range exclusions {
		if excluded[row.CourseParticipationID] == nil {
			excluded[row.CourseParticipationID] = make(map[uuid.UUID]bool)
		}
		excluded[row.CourseParticipationID][row.TeamID] = true
	}

	ids := make([]uuid.UUID, 0, len(students))
	for _, student := range students {
		ids = append(ids, student.CourseParticipationID)
	}
	lotOrder := engine.LotOrder(config.LotSeed, ids)
	for _, student := range students {
		id := student.CourseParticipationID
		preferences := make(map[uuid.UUID]int, len(student.Preferences))
		for _, preference := range student.Preferences {
			if phaseTeams[preference.TeamID] {
				preferences[preference.TeamID] = preference.Rank
			}
		}
		engineStudent := engine.Student{
			ID:          id,
			Level:       student.Level,
			LotRank:     lotOrder[id],
			Attributes:  student.Attributes,
			Preferences: preferences,
			Excluded:    excluded[id],
		}
		if team, ok := locks[id]; ok {
			engineStudent.LockedTeam = &team
		}
		problem.Students = append(problem.Students, engineStudent)
	}
	return problem
}

func proposalFromResult(problem engine.Problem, result engine.Result) []matchingDTO.Placement {
	waitlist := make(map[uuid.UUID]int, len(result.Waitlist))
	for index, id := range result.Waitlist {
		waitlist[id] = index + 1
	}
	proposal := make([]matchingDTO.Placement, 0, len(problem.Students))
	for _, student := range problem.Students {
		placement := matchingDTO.Placement{CourseParticipationID: student.ID}
		if team, ok := result.Assignment[student.ID]; ok {
			placement.TeamID = &team
			placement.Locked = student.LockedTeam != nil && *student.LockedTeam == team
		} else if position, ok := waitlist[student.ID]; ok {
			placement.WaitlistPosition = &position
		}
		proposal = append(proposal, placement)
	}
	return proposal
}

func runStats(stats engine.Stats) matchingDTO.RunStats {
	histogram := stats.RankHistogram
	if histogram == nil {
		histogram = []int{}
	}
	return matchingDTO.RunStats{
		Assigned:       stats.Assigned,
		Unassigned:     stats.Unassigned,
		Waitlisted:     stats.Waitlisted,
		RankHistogram:  histogram,
		HardViolations: stats.HardViolations,
		SoftPenalty:    stats.SoftPenalty,
	}
}

func violationsFromEngine(violations []engine.Violation) []matchingDTO.Violation {
	result := make([]matchingDTO.Violation, 0, len(violations))
	for _, v := range violations {
		result = append(result, matchingDTO.Violation{
			ConstraintID: v.ConstraintID, TeamID: v.TeamID, Hard: v.Hard, Count: v.Count, Min: v.Min, Max: v.Max,
		})
	}
	return result
}

func diagnosisFromEngine(diagnosis engine.Diagnosis) matchingDTO.Diagnosis {
	issues := make([]matchingDTO.DiagnosisIssue, 0, len(diagnosis.Issues))
	for _, issue := range diagnosis.Issues {
		issues = append(issues, matchingDTO.DiagnosisIssue{
			Kind: issue.Kind, Message: issue.Message, ConstraintID: issue.ConstraintID, TeamID: issue.TeamID,
		})
	}
	return matchingDTO.Diagnosis{Feasible: diagnosis.Feasible, Issues: issues}
}

var operatorText = map[engine.Operator]string{
	engine.OpEq: "is", engine.OpNeq: "is not", engine.OpGte: "at least", engine.OpLte: "at most",
	engine.OpIn: "one of", engine.OpInList: "in",
}

// ruleLabel names a constraint the way the client does, like "Swift at least Good", "Study program
// one of CS, IS" or, with the list's name as the value, "Nationality in Embargo". It falls back to
// the raw key and values for an attribute the catalog does not know.
func ruleLabel(attributes []matchingDTO.AttributeDef, key, operator string, values ...string) string {
	attribute, valueLabels := key, slices.Clone(values)
	for _, def := range attributes {
		if def.Key != key {
			continue
		}
		attribute = def.Label
		for i, value := range values {
			for _, v := range def.Values {
				if v.Value == value {
					valueLabels[i] = v.Label
				}
			}
		}
	}
	return fmt.Sprintf("%s %s %s", attribute, operatorText[engine.Operator(operator)], strings.Join(valueLabels, ", "))
}
