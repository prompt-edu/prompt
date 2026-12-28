package actionItem

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
)

var ErrPhaseOrderLookup = errors.New("could not look up the course phase order")

type sequencedCoursePhase struct {
	ID            uuid.UUID `json:"id"`
	SequenceOrder int       `json:"sequenceOrder"`
}

func fetchEarlierPhaseIDs(authHeader string, coursePhaseID uuid.UUID) ([]uuid.UUID, error) {
	var coursePhase struct {
		CourseID uuid.UUID `json:"courseID"`
	}
	if err := fetchFromCore(authHeader, &coursePhase, "api/course_phases", coursePhaseID.String()); err != nil {
		return nil, err
	}

	var course struct {
		CoursePhases []sequencedCoursePhase `json:"coursePhases"`
	}
	if err := fetchFromCore(authHeader, &course, "api/courses", coursePhase.CourseID.String()); err != nil {
		return nil, err
	}
	return earlierPhaseIDs(course.CoursePhases, coursePhaseID), nil
}

func fetchFromCore(authHeader string, target any, path ...string) error {
	requestURL, err := url.JoinPath(sdkUtils.GetCoreUrl(), path...)
	if err != nil {
		return err
	}
	data, err := promptSDK.FetchJSON(requestURL, authHeader)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

// Core numbers the phases on the course phase graph from 1 and gives every other phase -1.
func earlierPhaseIDs(phases []sequencedCoursePhase, coursePhaseID uuid.UUID) []uuid.UUID {
	currentOrder := -1
	for _, phase := range phases {
		if phase.ID == coursePhaseID {
			currentOrder = phase.SequenceOrder
			break
		}
	}

	earlier := make([]sequencedCoursePhase, 0, len(phases))
	for _, phase := range phases {
		if phase.SequenceOrder > 0 && phase.SequenceOrder < currentOrder {
			earlier = append(earlier, phase)
		}
	}
	slices.SortStableFunc(earlier, func(a, b sequencedCoursePhase) int {
		return b.SequenceOrder - a.SequenceOrder
	})

	ids := make([]uuid.UUID, 0, len(earlier))
	for _, phase := range earlier {
		ids = append(ids, phase.ID)
	}
	return ids
}
