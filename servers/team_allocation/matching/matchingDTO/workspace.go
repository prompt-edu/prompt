package matchingDTO

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

type AttributeValue struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type AttributeDef struct {
	Key    string           `json:"key"`
	Label  string           `json:"label"`
	Type   string           `json:"type" enums:"category,multi,level,number,language"`
	Source string           `json:"source" enums:"profile,application,phase,survey"`
	Values []AttributeValue `json:"values"`
}

type MatchingTeam struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	MinSize *int      `json:"minSize"`
	MaxSize *int      `json:"maxSize"`
}

func MatchingTeamsFromDB(teams []db.Team) []MatchingTeam {
	result := make([]MatchingTeam, 0, len(teams))
	for _, t := range teams {
		result = append(result, MatchingTeam{
			ID:      t.ID,
			Name:    t.Name,
			MinSize: IntPtr(t.MinSize.Int32, t.MinSize.Valid),
			MaxSize: IntPtr(t.MaxSize.Int32, t.MaxSize.Valid),
		})
	}
	return result
}

type TeamPreference struct {
	TeamID uuid.UUID `json:"teamId"`
	Rank   int       `json:"rank"`
}

type MatchingStudent struct {
	CourseParticipationID uuid.UUID           `json:"courseParticipationId"`
	StudentID             uuid.UUID           `json:"studentId"`
	FirstName             string              `json:"firstName"`
	LastName              string              `json:"lastName"`
	Email                 string              `json:"email"`
	Gender                *string             `json:"gender"`
	Nationality           *string             `json:"nationality"`
	StudyProgram          *string             `json:"studyProgram"`
	StudyDegree           *string             `json:"studyDegree"`
	Semester              *int                `json:"semester"`
	Level                 int                 `json:"level"`
	SurveySubmitted       bool                `json:"surveySubmitted"`
	Preferences           []TeamPreference    `json:"preferences"`
	Attributes            map[string][]string `json:"attributes"`
}

type Placement struct {
	CourseParticipationID uuid.UUID  `json:"courseParticipationId"`
	TeamID                *uuid.UUID `json:"teamId"`
	WaitlistPosition      *int       `json:"waitlistPosition"`
	WaitlistManual        bool       `json:"waitlistManual"`
	Locked                bool       `json:"locked"`
	ChangeSource          *string    `json:"changeSource" enums:"manual,run,migration"`
	// ChangedBy is the name of whoever made the last change by hand, null for runs and the migration.
	ChangedBy *string `json:"changedBy"`
}

func PlacementFromDB(row db.MatchingDraft) Placement {
	return Placement{
		CourseParticipationID: row.CourseParticipationID,
		TeamID:                UUIDPtr(row.TeamID),
		WaitlistPosition:      IntPtr(row.WaitlistPosition.Int32, row.WaitlistPosition.Valid),
		WaitlistManual:        row.WaitlistManual,
		Locked:                row.Locked,
		ChangeSource:          textPtr(row.ChangeSource),
		ChangedBy:             textPtr(row.ChangedBy),
	}
}

func textPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

type Exclusion struct {
	CourseParticipationID uuid.UUID `json:"courseParticipationId"`
	TeamID                uuid.UUID `json:"teamId"`
}

func ExclusionsFromDB(rows []db.MatchingExclusion) []Exclusion {
	exclusions := make([]Exclusion, 0, len(rows))
	for _, row := range rows {
		exclusions = append(exclusions, Exclusion{CourseParticipationID: row.CourseParticipationID, TeamID: row.TeamID})
	}
	return exclusions
}

type Actor struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
}

type Workspace struct {
	Version              int64             `json:"version"`
	SavedVersion         *int64            `json:"savedVersion"`
	Published            bool              `json:"published"`
	LastSavedAt          *time.Time        `json:"lastSavedAt"`
	LastPublishedAt      *time.Time        `json:"lastPublishedAt"`
	LastRunAt            *time.Time        `json:"lastRunAt"`
	ConstraintsChangedAt *time.Time        `json:"constraintsChangedAt"`
	UnsavedChanges       int               `json:"unsavedChanges"`
	UnpublishedChanges   int               `json:"unpublishedChanges"`
	Config               MatchingConfig    `json:"config"`
	Teams                []MatchingTeam    `json:"teams"`
	Constraints          []Constraint      `json:"constraints"`
	ValueLists           []ValueList       `json:"valueLists"`
	Attributes           []AttributeDef    `json:"attributes"`
	Students             []MatchingStudent `json:"students"`
	Placements           []Placement       `json:"placements"`
	Exclusions           []Exclusion       `json:"exclusions"`
	Run                  *RunStatus        `json:"run"`
	Presence             []Actor           `json:"presence"`
}

// Op is one workspace change. Which fields apply depends on Type:
// move (courseParticipationIds, teamId: null = pool), waitlist (courseParticipationIds, optional
// 1-based position), lock (courseParticipationIds, locked), exclude (courseParticipationId, teamId,
// excluded) and reset (scope: unlocked or saved).
type Op struct {
	Type                   string      `json:"type" enums:"move,waitlist,lock,exclude,reset"`
	CourseParticipationIDs []uuid.UUID `json:"courseParticipationIds,omitempty"`
	CourseParticipationID  uuid.UUID   `json:"courseParticipationId,omitempty"`
	TeamID                 *uuid.UUID  `json:"teamId,omitempty"`
	Position               *int        `json:"position,omitempty"`
	Locked                 bool        `json:"locked,omitempty"`
	Excluded               bool        `json:"excluded,omitempty"`
	Scope                  string      `json:"scope,omitempty" enums:"unlocked,saved"`
}

type OpsRequest struct {
	Ops []Op `json:"ops"`
}

// OpsResponse holds the full rows of every student the request touched and all their exclusions,
// so a client replaces those students' placement and exclusions with these.
type OpsResponse struct {
	Version            int64       `json:"version"`
	Placements         []Placement `json:"placements"`
	Exclusions         []Exclusion `json:"exclusions"`
	UnsavedChanges     int         `json:"unsavedChanges"`
	UnpublishedChanges int         `json:"unpublishedChanges"`
}

func UUIDPtr(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	value := uuid.UUID(id.Bytes)
	return &value
}
