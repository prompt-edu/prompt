package matchingDTO

import (
	"time"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

const (
	OriginProject  = "project"
	OriginMatching = "matching"

	SourceManual = "manual"
	SourceImport = "import"
)

type ConstraintInput struct {
	TeamIDs      []uuid.UUID `json:"teamIds"`
	AttributeKey string      `json:"attributeKey"`
	Operator     string      `json:"operator" enums:"eq,neq,gte,lte,in,inList"`
	// Value is the compared value, or the value list id for inList. Empty for in.
	Value string `json:"value"`
	// Values are the accepted values of in, empty for every other operator.
	Values []string `json:"values"`
	Min    *int     `json:"min"`
	Max    *int     `json:"max"`
	// Every means every member must match. Min and Max are null then.
	Every  bool `json:"every"`
	Hard   bool `json:"hard"`
	Weight int  `json:"weight"`
	// Origin is read on create only and never changes afterwards.
	Origin string `json:"origin" enums:"project,matching"`
	// Source is read on create only, like Origin. Empty means manual.
	Source string `json:"source" enums:"manual,import"`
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
	values := c.AttributeValues
	if values == nil {
		values = []string{}
	}
	return Constraint{
		ConstraintInput: ConstraintInput{
			TeamIDs:      teamIDs,
			AttributeKey: c.AttributeKey,
			Operator:     c.Operator,
			Value:        c.AttributeValue,
			Values:       values,
			Min:          IntPtr(c.MinCount.Int32, c.MinCount.Valid),
			Max:          IntPtr(c.MaxCount.Int32, c.MaxCount.Valid),
			Every:        c.Every,
			Hard:         c.Hard,
			Weight:       int(c.Weight),
			Origin:       c.Origin,
			Source:       c.Source,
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
