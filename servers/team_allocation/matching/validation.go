package matching

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

const maxOpsPerRequest = 500

// A run's memory grows with the square of the team count, and the engine's construction has no
// deadline, so both counts are bounded per course phase.
const (
	MaxTeamsPerPhase       = 500
	MaxConstraintsPerPhase = 1000
)

const (
	maxInValues            = 200
	maxInValueLength       = 200
	maxValueListNameLength = 100
	maxValueListValues     = 300
)

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

func validateConfig(input matchingDTO.MatchingConfigInput) error {
	switch {
	case !slices.Contains([]string{PreferenceNone, PreferenceTopK, PreferenceAll}, input.PreferenceMode):
		return invalid("preferenceMode must be none, top_k or all")
	case input.TopK < 1:
		return invalid("topK must be at least 1")
	case input.TopK > math.MaxInt32:
		// Stored as INT, a larger value would wrap
		return invalid("topK is too large")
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

// ValidateConstraintInput checks a constraint against the phase's teams and attribute keys and
// returns it with its team list and values deduplicated. The origin and source are not checked: they
// only matter on create. Whether an inList constraint names a list of the phase is up to
// ValidateValueListRef.
func ValidateConstraintInput(input matchingDTO.ConstraintInput, phaseTeams map[uuid.UUID]bool, checkKey func(string) error) (matchingDTO.ConstraintInput, error) {
	input.AttributeKey = strings.TrimSpace(input.AttributeKey)
	if input.AttributeKey == "" {
		return input, invalid("attributeKey is required")
	}
	if err := checkKey(input.AttributeKey); err != nil {
		return input, err
	}
	switch engine.Operator(input.Operator) {
	case engine.OpEq, engine.OpNeq:
		if input.AttributeKey != keyTeamSize && input.Value == "" {
			return input, invalid("value is required")
		}
	case engine.OpGte, engine.OpLte:
		if _, err := strconv.ParseFloat(input.Value, 64); err != nil && input.AttributeKey != keyTeamSize {
			return input, invalid("value must be a number for %s", input.Operator)
		}
	case engine.OpIn:
		if input.Value != "" {
			return input, invalid("value must be empty for in, the accepted values go into values")
		}
		values, err := inValues(input.Values)
		if err != nil {
			return input, err
		}
		input.Values = values
	case engine.OpInList:
		id, err := uuid.Parse(input.Value)
		if err != nil {
			return input, invalid("value must be the id of a value list for inList")
		}
		input.Value = id.String()
	default:
		return input, invalid("operator must be eq, neq, gte, lte, in or inList")
	}
	if engine.Operator(input.Operator) != engine.OpIn {
		if len(input.Values) > 0 {
			return input, invalid("values are only allowed for in")
		}
		input.Values = []string{}
	}
	if input.Every && (input.Min != nil || input.Max != nil) {
		return input, invalid("a constraint for every member has no min or max")
	}
	if !input.Every && input.Min == nil && input.Max == nil {
		return input, invalid("a constraint needs a min, a max or both")
	}
	if (input.Min != nil && *input.Min < 0) || (input.Max != nil && *input.Max < 0) {
		return input, invalid("min and max must not be negative")
	}
	// The counts are stored as INT
	if (input.Min != nil && *input.Min > math.MaxInt32) || (input.Max != nil && *input.Max > math.MaxInt32) {
		return input, invalid("min and max are too large")
	}
	if input.Min != nil && input.Max != nil && *input.Min > *input.Max {
		return input, invalid("min must not be larger than max")
	}
	if input.Weight < 1 || input.Weight > 100 {
		return input, invalid("weight must be between 1 and 100")
	}
	teamIDs := make([]uuid.UUID, 0, len(input.TeamIDs))
	seen := make(map[uuid.UUID]bool, len(input.TeamIDs))
	for _, teamID := range input.TeamIDs {
		if !phaseTeams[teamID] {
			return input, invalid("team %s does not belong to this course phase", teamID)
		}
		if !seen[teamID] {
			seen[teamID] = true
			teamIDs = append(teamIDs, teamID)
		}
	}
	input.TeamIDs = teamIDs
	return input, nil
}

// inValues trims and deduplicates the values of an in constraint.
func inValues(raw []string) ([]string, error) {
	values := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, value := range raw {
		value = strings.TrimSpace(value)
		switch {
		case value == "":
			return nil, invalid("values must not be empty")
		case utf8.RuneCountInString(value) > maxInValueLength:
			return nil, invalid("a value has at most %d characters", maxInValueLength)
		case !seen[value]:
			seen[value] = true
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return nil, invalid("in needs at least one value")
	}
	if len(values) > maxInValues {
		return nil, invalid("in allows at most %d values", maxInValues)
	}
	return values, nil
}

// ValidateValueListRef checks that an inList constraint names a value list of the phase that holds
// values of the constraint's attribute. Other operators pass.
func ValidateValueListRef(input matchingDTO.ConstraintInput, lists []matchingDTO.ValueList) error {
	if engine.Operator(input.Operator) != engine.OpInList {
		return nil
	}
	for _, list := range lists {
		if list.ID.String() != input.Value {
			continue
		}
		if list.AttributeKey != input.AttributeKey {
			return invalid("the list %q holds %s values, not %s", list.Name, list.AttributeKey, input.AttributeKey)
		}
		return nil
	}
	return invalid("value list %s does not belong to this course phase", input.Value)
}

// validateValueList trims the name and turns the values into deduplicated upper case country codes.
func validateValueList(input matchingDTO.ValueListInput) (matchingDTO.ValueListInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	if length := utf8.RuneCountInString(input.Name); length == 0 || length > maxValueListNameLength {
		return input, invalid("name must have between 1 and %d characters", maxValueListNameLength)
	}
	if input.AttributeKey != keyNationality {
		return input, invalid("attributeKey must be nationality")
	}
	values := make([]string, 0, len(input.Values))
	seen := make(map[string]bool, len(input.Values))
	for _, value := range input.Values {
		code := strings.ToUpper(strings.TrimSpace(value))
		if !countryCode.MatchString(code) {
			return input, invalid("%q is not a two-letter ISO 3166 country code", value)
		}
		if !seen[code] {
			seen[code] = true
			values = append(values, code)
		}
	}
	if len(values) > maxValueListValues {
		return input, invalid("a list holds at most %d values", maxValueListValues)
	}
	input.Values = values
	return input, nil
}

func validateOps(ops []matchingDTO.Op) error {
	if len(ops) == 0 || len(ops) > maxOpsPerRequest {
		return invalid("a request needs between 1 and %d ops", maxOpsPerRequest)
	}
	for i, op := range ops {
		seen := make(map[uuid.UUID]bool, len(op.CourseParticipationIDs))
		for _, id := range op.CourseParticipationIDs {
			if seen[id] {
				return invalid("op %d lists student %s more than once", i+1, id)
			}
			seen[id] = true
		}
	}
	return nil
}
