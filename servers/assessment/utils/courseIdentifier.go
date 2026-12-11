package utils

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
)

// GetCourseIdentifierFromPhase retrieves the course identifier (name + semester_tag) from a course phase
func GetCourseIdentifierFromPhase(ctx context.Context, coursePhaseID uuid.UUID) (string, error) {
	coreURL := sdkUtils.GetCoreUrl()
	url := fmt.Sprintf("%s/api/course_phases/%s", coreURL, coursePhaseID.String())

	// Extract auth token from gin context, use empty string for test contexts
	var authToken string
	if ginCtx, ok := ctx.(*gin.Context); ok {
		authToken = ginCtx.GetHeader("Authorization")
	}
	// Allow empty auth token for testing scenarios (mock core service doesn't require auth)

	data, err := promptSDK.FetchJSON(ctx, url, authToken)
	if err != nil {
		return "", fmt.Errorf("failed to fetch course phase from core %s: %w", url, err)
	}

	var coursePhase struct {
		CourseID uuid.UUID `json:"courseID"`
	}
	if err := json.Unmarshal(data, &coursePhase); err != nil {
		return "", fmt.Errorf("failed to unmarshal course phase: %w", err)
	}

	// Now fetch the course information
	courseURL := fmt.Sprintf("%s/api/courses/%s", coreURL, coursePhase.CourseID.String())
	courseData, err := promptSDK.FetchJSON(ctx, courseURL, authToken)
	if err != nil {
		return "", fmt.Errorf("failed to fetch course from core %s: %w", courseURL, err)
	}

	var course struct {
		Name        string `json:"name"`
		SemesterTag string `json:"semesterTag"`
	}
	if err := json.Unmarshal(courseData, &course); err != nil {
		return "", fmt.Errorf("failed to unmarshal course: %w", err)
	}

	return fmt.Sprintf("%s%s", course.Name, course.SemesterTag), nil
}
