// Package engine assigns students to teams. It is pure Go without database or HTTP access.
package engine

import (
	"time"

	"github.com/google/uuid"
)

type Student struct {
	ID          uuid.UUID
	Level       int // 0 = unknown, 1..5
	LotRank     int // position in the phase's lot order, 0 = first
	Attributes  map[string][]string
	Preferences map[uuid.UUID]int // team -> rank, 1 = first choice; missing = not ranked
	LockedTeam  *uuid.UUID        // hard: must end up in this team
	Excluded    map[uuid.UUID]bool
}

type Team struct {
	ID      uuid.UUID
	MinSize *int
	MaxSize *int
}

type Operator string

const (
	OpEq  Operator = "eq"
	OpNeq Operator = "neq"
	OpGte Operator = "gte"
	OpLte Operator = "lte"
	// OpIn and OpInList match a student with any value in Values. For OpInList the service resolves
	// the phase's value list into Values before a run.
	OpIn     Operator = "in"
	OpInList Operator = "inList"
)

// TeamSizeKey is the special attribute key that every team member matches.
const TeamSizeKey = "teamSize"

type Constraint struct {
	ID           uuid.UUID
	TeamIDs      []uuid.UUID // empty = every team
	AttributeKey string
	Operator     Operator
	Value        string
	Values       []string // in and inList
	Min, Max     *int
	// Every means every member must match, and a member without a value does not. Min and Max are
	// unused then.
	Every  bool
	Hard   bool
	Weight int // 1..100
	// Label names the rule in diagnosis messages, like "Swift at least Good". Empty falls back to the key.
	Label string
}

type SeatPriority string

const (
	SeatPriorityLevel SeatPriority = "level"
	SeatPriorityLot   SeatPriority = "lot"
)

type Problem struct {
	Students         []Student
	Teams            []Team
	Constraints      []Constraint // active only
	WaitlistAllowed  bool
	SeatPriority     SeatPriority
	PreferenceWeight int // 0..100
	ConstraintWeight int // 0..100
	Seed             int64
	TimeLimit        time.Duration
}

type Violation struct {
	ConstraintID *uuid.UUID // nil = team size
	TeamID       uuid.UUID
	Hard         bool
	Count        int
	Min, Max     *int
}

type Stats struct {
	Assigned, Unassigned, Waitlisted int
	RankHistogram                    []int // index 0 = first choice, last = not ranked
	HardViolations                   int
	SoftPenalty                      float64
	Objective                        float64
}

const (
	IssueCapacity   = "capacity"
	IssueMinSizes   = "min_sizes"
	IssueConstraint = "constraint"
	IssueLock       = "lock"
	IssueExclusion  = "exclusion"
)

type DiagnosisIssue struct {
	Kind         string // "capacity" | "min_sizes" | "constraint" | "lock" | "exclusion"
	Message      string // English, user facing
	ConstraintID *uuid.UUID
	TeamID       *uuid.UUID
}

type Diagnosis struct {
	Feasible bool
	Issues   []DiagnosisIssue
}

type Result struct {
	Assignment map[uuid.UUID]uuid.UUID // student -> team; students not in it are not placed
	Waitlist   []uuid.UUID             // ordered, only when WaitlistAllowed
	Unplaced   []uuid.UUID             // not placed and no waitlist
	Violations []Violation
	Stats      Stats
	Diagnosis  Diagnosis
}
