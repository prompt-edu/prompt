package matchingDTO

import (
	"time"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

const (
	OriginProject  = "project"
	OriginMatching = "matching"
)

type ConstraintInput struct {
	TeamIDs      []uuid.UUID `json:"teamIds"`
	AttributeKey string      `json:"attributeKey"`
	Operator     string      `json:"operator" enums:"eq,neq,gte,lte"`
	Value        string      `json:"value"`
	Min          *int        `json:"min"`
	Max          *int        `json:"max"`
	Hard         bool        `json:"hard"`
	Weight       int         `json:"weight"`
	// Origin is read on create only and never changes afterwards.
	Origin string `json:"origin" enums:"project,matching"`
	Active bool   `json:"active"`
}

type Constraint struct {
	ConstraintInput
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
}

func ConstraintFromDB(c db.MatchingConstraint) Constraint {
	teamIDs := c.TeamIds
	if teamIDs == nil {
		teamIDs = []uuid.UUID{}
	}
	return Constraint{
		ConstraintInput: ConstraintInput{
			TeamIDs:      teamIDs,
			AttributeKey: c.AttributeKey,
			Operator:     c.Operator,
			Value:        c.AttributeValue,
			Min:          IntPtr(c.MinCount.Int32, c.MinCount.Valid),
			Max:          IntPtr(c.MaxCount.Int32, c.MaxCount.Valid),
			Hard:         c.Hard,
			Weight:       int(c.Weight),
			Origin:       c.Origin,
			Active:       c.Active,
		},
		ID:        c.ID,
		CreatedAt: c.CreatedAt.Time,
	}
}

func ConstraintsFromDB(rows []db.MatchingConstraint) []Constraint {
	constraints := make([]Constraint, 0, len(rows))
	for _, row := range rows {
		constraints = append(constraints, ConstraintFromDB(row))
	}
	return constraints
}

func IntPtr(value int32, valid bool) *int {
	if !valid {
		return nil
	}
	v := int(value)
	return &v
}
