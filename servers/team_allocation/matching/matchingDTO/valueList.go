package matchingDTO

import (
	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

// ValueListInput is a named list of values, like countries, that inList constraints refer to.
type ValueListInput struct {
	Name         string   `json:"name"`
	AttributeKey string   `json:"attributeKey" enums:"nationality"`
	Values       []string `json:"values"`
}

type ValueList struct {
	ValueListInput
	ID uuid.UUID `json:"id"`
}

func ValueListFromDB(row db.MatchingValueList) ValueList {
	values := row.Values
	if values == nil {
		values = []string{}
	}
	return ValueList{
		ValueListInput: ValueListInput{Name: row.Name, AttributeKey: row.AttributeKey, Values: values},
		ID:             row.ID,
	}
}

func ValueListsFromDB(rows []db.MatchingValueList) []ValueList {
	lists := make([]ValueList, 0, len(rows))
	for _, row := range rows {
		lists = append(lists, ValueListFromDB(row))
	}
	return lists
}
