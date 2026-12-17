package matching

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	"github.com/prompt-edu/prompt/servers/team_allocation/coreRequests"
)

// Mailing a large group runs synchronously in core, so it gets far more time than a plain read.
const coreMailTimeout = 2 * time.Minute

// errCoreRejected means core answered with an error status, so it did not act on the request.
var errCoreRejected = errors.New("core rejected the request")

// coreClient talks to core with the caller's token, so core decides what the caller may see and do.
type coreClient struct {
	baseURL string
}

func (c coreClient) participants(authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, error) {
	return coreRequests.GetCoursePhaseParticipants(c.baseURL, authHeader, coursePhaseID)
}

func (c coreClient) participationsWithResolutions(authHeader string, coursePhaseID uuid.UUID) ([]promptTypes.CoursePhaseParticipationWithStudent, error) {
	return promptSDK.FetchAndMergeParticipationsWithResolutions(c.baseURL, authHeader, coursePhaseID)
}

func (c coreClient) phaseName(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (string, error) {
	coursePhase, err := promptSDK.FetchCoursePhase(ctx, c.baseURL, authHeader, coursePhaseID)
	if err != nil {
		return "", err
	}
	return coursePhase.Name, nil
}

type studyProgram struct {
	Name      string `json:"name"`
	ShortName string `json:"shortName"`
}

// studyPrograms reads core's central list of study programs, which is public.
func (c coreClient) studyPrograms(authHeader string) ([]studyProgram, error) {
	endpoint, err := url.JoinPath(c.baseURL, "api/study-programs")
	if err != nil {
		return nil, err
	}
	data, err := promptSDK.FetchJSON(endpoint, authHeader)
	if err != nil {
		return nil, err
	}
	var programs []studyProgram
	return programs, json.Unmarshal(data, &programs)
}

type exportedQuestion struct {
	QuestionID uuid.UUID `json:"questionID"`
	Title      string    `json:"title"`
	Type       string    `json:"type"`
	OrderNum   int32     `json:"orderNum"`
	Options    []string  `json:"options"`
}

// exportedQuestions reads the application questions whose answers reach the phase, with the
// answer options of the multi-select ones.
func (c coreClient) exportedQuestions(authHeader string, coursePhaseID uuid.UUID) ([]exportedQuestion, error) {
	endpoint, err := url.JoinPath(c.baseURL, "api/course_phases", coursePhaseID.String(), "exported_application_questions")
	if err != nil {
		return nil, err
	}
	data, err := promptSDK.FetchJSON(endpoint, authHeader)
	if err != nil {
		return nil, err
	}
	var exported struct {
		Questions []exportedQuestion `json:"questions"`
	}
	return exported.Questions, json.Unmarshal(data, &exported)
}

type manualMailRequest struct {
	Subject                         string      `json:"subject"`
	Content                         string      `json:"content"`
	RecipientCourseParticipationIDs []uuid.UUID `json:"recipientCourseParticipationIDs"`
}

type manualMailReport struct {
	SuccessfulEmails []string `json:"successfulEmails"`
	FailedEmails     []string `json:"failedEmails"`
}

func (c coreClient) sendManualMail(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, request manualMailRequest) (manualMailReport, error) {
	endpoint, err := url.JoinPath(c.baseURL, "api/mailing", coursePhaseID.String(), "manual")
	if err != nil {
		return manualMailReport{}, err
	}
	var report manualMailReport
	if err := c.send(ctx, http.MethodPost, endpoint, authHeader, request, &report, coreMailTimeout); err != nil {
		return manualMailReport{}, err
	}
	return report, nil
}

type passStatusUpdate struct {
	CoursePhaseID         uuid.UUID      `json:"coursePhaseID"`
	CourseParticipationID uuid.UUID      `json:"courseParticipationID"`
	PassStatus            string         `json:"passStatus"`
	RestrictedData        map[string]any `json:"restrictedData"`
	StudentReadableData   map[string]any `json:"studentReadableData"`
}

// setPassStatus uses core's batch route, which merges the (empty) data objects and only changes the
// pass status.
func (c coreClient) setPassStatus(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, courseParticipationIDs []uuid.UUID, passStatus string) error {
	if len(courseParticipationIDs) == 0 {
		return nil
	}
	endpoint, err := url.JoinPath(c.baseURL, "api/course_phases", coursePhaseID.String(), "participations")
	if err != nil {
		return err
	}
	updates := make([]passStatusUpdate, 0, len(courseParticipationIDs))
	for _, id := range courseParticipationIDs {
		updates = append(updates, passStatusUpdate{
			CoursePhaseID:         coursePhaseID,
			CourseParticipationID: id,
			PassStatus:            passStatus,
			RestrictedData:        map[string]any{},
			StudentReadableData:   map[string]any{},
		})
	}
	return c.send(ctx, http.MethodPut, endpoint, authHeader, updates, nil, 30*time.Second)
}

func (c coreClient) send(ctx context.Context, method, endpoint, authHeader string, body, target any, timeout time.Duration) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", authHeader)

	response, err := (&http.Client{Timeout: timeout}).Do(request)
	if err != nil {
		return fmt.Errorf("core request %s %s failed: %w", method, endpoint, err)
	}
	defer func() { _ = response.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s %s answered %d: %s", errCoreRejected, method, endpoint, response.StatusCode, bytes.TrimSpace(data))
	}
	if target == nil {
		return nil
	}
	return json.Unmarshal(data, target)
}
