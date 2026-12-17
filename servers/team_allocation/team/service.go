package teams

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	"github.com/prompt-edu/prompt-sdk/tutorscope"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	"github.com/prompt-edu/prompt/servers/team_allocation/team/teamDTO"
	log "github.com/sirupsen/logrus"
)

var (
	ErrMissingLogin        = errors.New("every tutor needs a university login")
	ErrMissingTutorID      = errors.New("every tutor needs a courseParticipationID")
	ErrDuplicateLogin      = errors.New("university login is listed more than once")
	ErrDuplicateTutorID    = errors.New("courseParticipationID is listed for more than one login")
	ErrNoTeams             = errors.New("tutor needs at least one team")
	ErrInvalidTeamForPhase = errors.New("team does not belong to this course phase")
	ErrTutorNotFound       = errors.New("tutor not found")
	ErrInvalidTeamSize     = errors.New("team sizes need 0 <= minSize <= maxSize and maxSize >= 1")
	ErrDescriptionTooLong  = fmt.Errorf("a project description has at most %d characters", MaxDescriptionLength)
	ErrTeamHasMembers      = errors.New("team has saved or published members")
	ErrInvalidTeamName     = fmt.Errorf("a project name needs between 1 and %d characters", MaxTeamNameLength)
	ErrTooManyTeams        = fmt.Errorf("a course phase has at most %d projects", matching.MaxTeamsPerPhase)
	ErrTutorIDOnTeam       = errors.New("courseParticipationID already leads this team under another login")
)

// matchingHooks is what teams need from the matching: a team change makes proposals stale and
// editors refetch, the CSV import resolves its columns against the catalog and the value lists,
// and students see a team only once it is published.
type matchingHooks interface {
	TeamsChanged(ctx context.Context, coursePhaseID uuid.UUID, affectsMatching bool) error
	ImportCatalog(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (matching.ImportCatalog, error)
	ListValueLists(ctx context.Context, coursePhaseID uuid.UUID) ([]matchingDTO.ValueList, error)
	IsPublished(ctx context.Context, coursePhaseID uuid.UUID) (bool, error)
}

type TeamsService struct {
	queries  db.Queries
	conn     *pgxpool.Pool
	matching matchingHooks
}

func NewTeamsService(queries db.Queries, conn *pgxpool.Pool, matching matchingHooks) *TeamsService {
	return &TeamsService{
		queries:  queries,
		conn:     conn,
		matching: matching,
	}
}

// GetAllTeams returns the teams with their saved members, or with the published members for
// students, who must not see a team before it is published.
func (s *TeamsService) GetAllTeams(ctx context.Context, coursePhaseID uuid.UUID, published bool) ([]teamDTO.Team, error) {
	var dbTeams []db.GetTeamsWithMembersRow
	var err error
	if published {
		var rows []db.GetTeamsWithPublishedMembersRow
		rows, err = s.queries.GetTeamsWithPublishedMembers(ctx, coursePhaseID)
		for _, row := range rows {
			dbTeams = append(dbTeams, db.GetTeamsWithMembersRow(row))
		}
	} else {
		dbTeams, err = s.queries.GetTeamsWithMembers(ctx, coursePhaseID)
	}
	if err != nil {
		log.Error("could not get the teams from the database: ", err)
		return nil, errors.New("could not get the teams from the database")
	}
	dtos, err := teamDTO.GetTeamsWithMembersDTOFromDBModel(dbTeams)
	if err != nil {
		log.Error("could not get the teams from the database: ", err)
		return nil, errors.New("could not get the teams from the database")
	}
	return dtos, nil
}

func (s *TeamsService) GetTeamByID(ctx context.Context, coursePhaseID uuid.UUID, teamID uuid.UUID) (teamDTO.Team, error) {
	dbTeam, err := s.queries.GetTeamByCoursePhaseAndTeamID(ctx, db.GetTeamByCoursePhaseAndTeamIDParams{
		ID:            teamID,
		CoursePhaseID: coursePhaseID,
	})
	if err != nil {
		log.Error("could not get the teams from the database: ", err)
		return teamDTO.Team{}, fmt.Errorf("could not get the teams from the database: %w", err)
	}
	return teamDTO.GetTeamDTOFromDBModel(dbTeam), nil
}

// MaxDescriptionLength bounds a project description, counted in characters.
const MaxDescriptionLength = 10000

func validateDescription(description string) error {
	if utf8.RuneCountInString(description) > MaxDescriptionLength {
		return ErrDescriptionTooLong
	}
	return nil
}

// MaxTeamNameLength bounds a project name, counted in characters.
const MaxTeamNameLength = 200

func validateTeamName(name string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > MaxTeamNameLength {
		return ErrInvalidTeamName
	}
	return nil
}

func validateTeamSize(minSize, maxSize *int) error {
	if (minSize != nil && *minSize < 0) || (maxSize != nil && *maxSize < 1) ||
		(minSize != nil && maxSize != nil && *minSize > *maxSize) ||
		// The sizes are stored as INT
		(minSize != nil && *minSize > math.MaxInt32) || (maxSize != nil && *maxSize > math.MaxInt32) {
		return ErrInvalidTeamSize
	}
	return nil
}

func (s *TeamsService) CreateNewTeams(ctx context.Context, teamNames []string, coursePhaseID uuid.UUID, minSize, maxSize *int, description string) error {
	if err := validateTeamSize(minSize, maxSize); err != nil {
		return err
	}
	if err := validateDescription(description); err != nil {
		return err
	}
	for _, teamName := range teamNames {
		if err := validateTeamName(teamName); err != nil {
			return err
		}
	}
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	existing, err := qtx.GetTeamsByCoursePhaseForUpdate(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("could not load the teams: %w", err)
	}
	if len(existing)+len(teamNames) > matching.MaxTeamsPerPhase {
		return ErrTooManyTeams
	}

	for _, teamName := range teamNames {
		err := qtx.CreateTeam(ctx, db.CreateTeamParams{
			ID:            uuid.New(),
			Name:          teamName,
			CoursePhaseID: coursePhaseID,
			MinSize:       matching.Int4(minSize),
			MaxSize:       matching.Int4(maxSize),
			Description:   description,
		})
		if err != nil {
			log.Error("error creating the teams ", err)
			return errors.New("error creating the teams")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error(err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return s.matching.TeamsChanged(ctx, coursePhaseID, len(teamNames) > 0)
}

// UpdateTeam replaces the name and the sizes of a team, and its description unless that is nil.
// Updating a team that does not exist in the phase changes nothing.
func (s *TeamsService) UpdateTeam(ctx context.Context, coursePhaseID, teamID uuid.UUID, newTeamName string, minSize, maxSize *int, description *string) error {
	if err := validateTeamName(newTeamName); err != nil {
		return err
	}
	if err := validateTeamSize(minSize, maxSize); err != nil {
		return err
	}
	if description != nil {
		if err := validateDescription(*description); err != nil {
			return err
		}
	}
	previous, err := s.queries.GetTeamByCoursePhaseAndTeamID(ctx, db.GetTeamByCoursePhaseAndTeamIDParams{ID: teamID, CoursePhaseID: coursePhaseID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("could not load the team: %w", err)
	}
	err = s.queries.UpdateTeam(ctx, db.UpdateTeamParams{
		ID:            teamID,
		CoursePhaseID: coursePhaseID,
		Name:          newTeamName,
		MinSize:       matching.Int4(minSize),
		MaxSize:       matching.Int4(maxSize),
		Description:   pgtype.Text{String: ptrValue(description), Valid: description != nil},
	})
	if err != nil {
		log.Error("could not update the team: ", err)
		return errors.New("could not update the team")
	}
	sizesChanged := previous.MinSize != matching.Int4(minSize) || previous.MaxSize != matching.Int4(maxSize)
	return s.matching.TeamsChanged(ctx, coursePhaseID, sizesChanged)
}

// DeleteTeam removes a team together with everything in the matching that only made sense with
// it: locks in the team and constraints that applied to it alone. Multi-team constraints lose it.
// A team with saved or published members cannot be deleted.
func (s *TeamsService) DeleteTeam(ctx context.Context, coursePhaseID, teamID uuid.UUID) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	// Deleting would silently drop saved allocations and change what students see; draft placements
	// only fall back to the pool.
	hasMembers, err := qtx.TeamHasSavedOrPublishedMembers(ctx, db.TeamHasSavedOrPublishedMembersParams{TeamID: teamID, CoursePhaseID: coursePhaseID})
	if err != nil {
		return fmt.Errorf("could not check the team's members: %w", err)
	}
	if hasMembers {
		return ErrTeamHasMembers
	}
	if err := qtx.UnlockMatchingDraftForTeam(ctx, db.UnlockMatchingDraftForTeamParams{CoursePhaseID: coursePhaseID, TeamID: pgtype.UUID{Bytes: teamID, Valid: true}}); err != nil {
		return fmt.Errorf("could not unlock the team's students: %w", err)
	}
	if err := qtx.DeleteConstraintsOnlyForTeam(ctx, db.DeleteConstraintsOnlyForTeamParams{CoursePhaseID: coursePhaseID, TeamID: teamID}); err != nil {
		return fmt.Errorf("could not delete the team's constraints: %w", err)
	}
	if err := qtx.RemoveTeamFromConstraints(ctx, db.RemoveTeamFromConstraintsParams{CoursePhaseID: coursePhaseID, TeamID: teamID}); err != nil {
		return fmt.Errorf("could not remove the team from constraints: %w", err)
	}
	err = qtx.DeleteTeam(ctx, db.DeleteTeamParams{
		ID:            teamID,
		CoursePhaseID: coursePhaseID,
	})
	if err != nil {
		log.Error("could not delete the team: ", err)
		return errors.New("could not delete the team")
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return s.matching.TeamsChanged(ctx, coursePhaseID, true)
}

func (s *TeamsService) AddStudentNamesToAllocations(ctx context.Context, coursePhaseID uuid.UUID, req teamDTO.StudentNameUpdateRequest) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	for participationID, name := range req.StudentNamesPerID {
		err := qtx.UpdateStudentNameForAllocation(ctx, db.UpdateStudentNameForAllocationParams{
			StudentFirstName:      name.FirstName,
			StudentLastName:       name.LastName,
			CourseParticipationID: participationID,
			CoursePhaseID:         coursePhaseID,
		})
		if err != nil {
			return fmt.Errorf("failed to update name for participation ID %s: %w", participationID, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// GetTutorAssignments lists every team each tutor of the phase leads, one entry per tutor and team.
func (s *TeamsService) GetTutorAssignments(ctx context.Context, coursePhaseID uuid.UUID) ([]teamDTO.TutorAssignment, error) {
	rows, err := s.queries.GetTutorAssignmentsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not get the tutors of course phase %s: %w", coursePhaseID, err)
	}
	return teamDTO.GetTutorAssignmentsFromDBModels(rows), nil
}

// ImportTutors sets the teams of every listed tutor. A tutor is identified by their university
// login: their previous assignments in the phase are replaced, and a tutor who already exists keeps
// the id they carry, so evaluations other phases stored against it stay attached.
func (s *TeamsService) ImportTutors(ctx context.Context, coursePhaseID uuid.UUID, tutors []teamDTO.Tutor) error {
	if err := validateTutorImport(tutors); err != nil {
		return err
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer sdkUtils.DeferRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	if err := qtx.LockTutorImport(ctx, coursePhaseID); err != nil {
		return err
	}

	for _, tutor := range tutors {
		login := teamDTO.UniversityLoginParam(tutorscope.NormalizeLogin(tutor.UniversityLogin))

		tutorID, err := qtx.GetTutorIDByLogin(ctx, db.GetTutorIDByLoginParams{
			CoursePhaseID:   coursePhaseID,
			UniversityLogin: login,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			tutorID = tutor.CourseParticipationID
		} else if err != nil {
			return err
		}

		if err := qtx.DeleteTutorAssignments(ctx, db.DeleteTutorAssignmentsParams{
			CoursePhaseID:         coursePhaseID,
			UniversityLogin:       login,
			CourseParticipationID: tutorID,
		}); err != nil {
			return err
		}

		for _, teamID := range uniqueTeamIDs(tutor.TeamIDs) {
			err := qtx.InsertTutor(ctx, db.InsertTutorParams{
				CoursePhaseID:         coursePhaseID,
				CourseParticipationID: tutorID,
				FirstName:             tutor.FirstName,
				LastName:              tutor.LastName,
				TeamID:                teamID,
				UniversityLogin:       login,
			})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return ErrInvalidTeamForPhase
			}
			if err != nil {
				return err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error(err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// AddTutorToTeam adds one team to a tutor, who is identified by their university login: a tutor who
// already exists in the phase keeps the id they carry, as in an import. It returns the tutor as
// stored and whether a row was added, which is false when the tutor already leads the team.
func (s *TeamsService) AddTutorToTeam(ctx context.Context, coursePhaseID, teamID uuid.UUID, tutor teamDTO.TeamTutor) (promptTypes.Person, bool, error) {
	login := tutorscope.NormalizeLogin(tutor.UniversityLogin)
	if login == "" {
		return promptTypes.Person{}, false, ErrMissingLogin
	}
	if tutor.CourseParticipationID == uuid.Nil {
		return promptTypes.Person{}, false, ErrMissingTutorID
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return promptTypes.Person{}, false, err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	// The same lock as an import, so the id lookup and the insert see a stable set of tutors.
	if err := qtx.LockTutorImport(ctx, coursePhaseID); err != nil {
		return promptTypes.Person{}, false, err
	}
	if err := ensureTeamInPhase(ctx, qtx, coursePhaseID, teamID); err != nil {
		return promptTypes.Person{}, false, err
	}

	loginParam := teamDTO.UniversityLoginParam(login)
	tutorID, err := qtx.GetTutorIDByLogin(ctx, db.GetTutorIDByLoginParams{
		CoursePhaseID:   coursePhaseID,
		UniversityLogin: loginParam,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		tutorID = tutor.CourseParticipationID
	} else if err != nil {
		return promptTypes.Person{}, false, err
	}

	added, err := qtx.AddTutorToTeam(ctx, db.AddTutorToTeamParams{
		CoursePhaseID:         coursePhaseID,
		CourseParticipationID: tutorID,
		FirstName:             tutor.FirstName,
		LastName:              tutor.LastName,
		TeamID:                teamID,
		UniversityLogin:       loginParam,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return promptTypes.Person{}, false, ErrTutorIDOnTeam
	}
	if err != nil {
		return promptTypes.Person{}, false, err
	}

	stored := promptTypes.Person{
		ID:              tutorID,
		FirstName:       tutor.FirstName,
		LastName:        tutor.LastName,
		UniversityLogin: login,
	}
	if added == 0 {
		// The login already leads the team: return the assignment as stored, whose names may differ
		// from the request and from the tutor's other teams.
		existing, err := qtx.GetTutorOnTeamByLogin(ctx, db.GetTutorOnTeamByLoginParams{
			CoursePhaseID:   coursePhaseID,
			TeamID:          teamID,
			UniversityLogin: loginParam,
		})
		if err != nil {
			return promptTypes.Person{}, false, fmt.Errorf("failed to get tutor %s on team %s: %w", login, teamID, err)
		}
		stored = promptTypes.Person{
			ID:              existing.CourseParticipationID,
			FirstName:       existing.FirstName,
			LastName:        existing.LastName,
			UniversityLogin: login,
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error(err)
		return promptTypes.Person{}, false, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return stored, added > 0, nil
}

// RemoveTutorFromTeam removes one team from a tutor. A tutor removed from their last team is no
// longer a tutor of the phase, since a tutor is someone who leads at least one team. This also drops
// the id kept for their login: a later add can store them under another id, which no longer matches
// their tutor evaluations in assessment. A client confirms with the user before it removes a tutor's
// last team, and moves a tutor by adding the new team before it removes the old one.
func (s *TeamsService) RemoveTutorFromTeam(ctx context.Context, coursePhaseID, teamID, tutorID uuid.UUID) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	// The same lock as an import, so a removal waits for an import's rows instead of missing them.
	if err := qtx.LockTutorImport(ctx, coursePhaseID); err != nil {
		return err
	}
	if err := ensureTeamInPhase(ctx, qtx, coursePhaseID, teamID); err != nil {
		return err
	}

	removed, err := qtx.RemoveTutorFromTeam(ctx, db.RemoveTutorFromTeamParams{
		CoursePhaseID:         coursePhaseID,
		TeamID:                teamID,
		CourseParticipationID: tutorID,
	})
	if err != nil {
		return fmt.Errorf("failed to remove tutor %s from team %s: %w", tutorID, teamID, err)
	}
	if removed == 0 {
		return ErrTutorNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error(err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

func ensureTeamInPhase(ctx context.Context, queries *db.Queries, coursePhaseID, teamID uuid.UUID) error {
	_, err := queries.GetTeamByCoursePhaseAndTeamID(ctx, db.GetTeamByCoursePhaseAndTeamIDParams{
		ID:            teamID,
		CoursePhaseID: coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidTeamForPhase
	}
	if err != nil {
		return fmt.Errorf("failed to get team %s: %w", teamID, err)
	}
	return nil
}

func validateTutorImport(tutors []teamDTO.Tutor) error {
	seenLogins := make(map[string]bool, len(tutors))
	seenIDs := make(map[uuid.UUID]bool, len(tutors))
	for _, tutor := range tutors {
		login := tutorscope.NormalizeLogin(tutor.UniversityLogin)
		if login == "" {
			return ErrMissingLogin
		}
		if seenLogins[login] {
			return fmt.Errorf("%q: %w", login, ErrDuplicateLogin)
		}
		seenLogins[login] = true

		if tutor.CourseParticipationID == uuid.Nil {
			return ErrMissingTutorID
		}
		if seenIDs[tutor.CourseParticipationID] {
			return fmt.Errorf("%s: %w", tutor.CourseParticipationID, ErrDuplicateTutorID)
		}
		seenIDs[tutor.CourseParticipationID] = true
		if len(tutor.TeamIDs) == 0 {
			return fmt.Errorf("%q: %w", login, ErrNoTeams)
		}
	}
	return nil
}

func uniqueTeamIDs(teamIDs []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(teamIDs))
	unique := make([]uuid.UUID, 0, len(teamIDs))
	for _, teamID := range teamIDs {
		if !seen[teamID] {
			seen[teamID] = true
			unique = append(unique, teamID)
		}
	}
	return unique
}

// GetTutorByUniversityLogin returns the tutor a university login belongs to, so another phase can
// tell which of a team's tutors the caller is.
func (s *TeamsService) GetTutorByUniversityLogin(ctx context.Context, coursePhaseID uuid.UUID, universityLogin string) (promptTypes.Person, error) {
	if universityLogin == "" {
		return promptTypes.Person{}, ErrTutorNotFound
	}

	tutor, err := s.queries.GetTutorByUniversityLogin(ctx, db.GetTutorByUniversityLoginParams{
		CoursePhaseID:   coursePhaseID,
		UniversityLogin: teamDTO.UniversityLoginParam(universityLogin),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return promptTypes.Person{}, ErrTutorNotFound
	}
	if err != nil {
		return promptTypes.Person{}, fmt.Errorf("failed to get tutor by university login: %w", err)
	}

	return promptTypes.Person{
		ID:        tutor.CourseParticipationID,
		FirstName: tutor.FirstName,
		LastName:  tutor.LastName,
	}, nil
}

func ptrValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
