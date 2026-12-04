package matching

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

const maxOpsPerRequest = 500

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
// returns it with its team list deduplicated. The origin is not checked: it only matters on create.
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
	default:
		return input, invalid("operator must be eq, neq, gte or lte")
	}
	if input.Min == nil && input.Max == nil {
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

func validateOps(ops []matchingDTO.Op) error {
	if len(ops) == 0 || len(ops) > maxOpsPerRequest {
		return invalid("a request needs between 1 and %d ops", maxOpsPerRequest)
	}
	return nil
}
